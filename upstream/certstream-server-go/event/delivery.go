package event

import (
	"context"
	"errors"
	"sync"
)

// DefaultCapacity bounds waiting events, not bytes. It matches the original
// per-log scanner capacity; it is an initial policy, not a measured optimum.
const DefaultCapacity = 1000

var ErrSaturated = errors.New("internal event queue saturated")

type Stats struct {
	Accepted, Delivered, Saturated, Canceled, ConsumerErrors uint64
}

// Delivery owns one bounded queue and invokes a single consumer sequentially.
// Consumers must honor context cancellation. There are no retries or panic recovery.
// Done closes after the consumer returns and pending events are accounted for.
type Delivery struct {
	mu               sync.Mutex
	queue            chan Event
	ctx              context.Context
	done             chan struct{}
	err              error
	stats            Stats
	terminalCanceled bool
}

func NewDelivery(ctx context.Context, capacity int, consume func(context.Context, Event) error) *Delivery {
	if ctx == nil || capacity <= 0 || consume == nil {
		panic("invalid delivery configuration")
	}
	d := &Delivery{queue: make(chan Event, capacity), ctx: ctx, done: make(chan struct{})}
	go d.run(consume)
	return d
}

// Submit never waits for the consumer. The caller must not mutate e during this
// call; after return both sides own independent data. Each rejected submission
// is counted exactly once. Stats provides aggregated overload notification.
func (d *Delivery) Submit(e Event) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.err != nil {
		d.countTerminal()
		return d.err
	}
	if err := d.ctx.Err(); err != nil {
		d.stats.Canceled++
		return err
	}
	if len(d.queue) == cap(d.queue) {
		d.stats.Saturated++
		return ErrSaturated
	}
	d.queue <- e.Clone()
	d.stats.Accepted++
	return nil
}
func (d *Delivery) Stats() Stats          { d.mu.Lock(); defer d.mu.Unlock(); return d.stats }
func (d *Delivery) Done() <-chan struct{} { return d.done }
func (d *Delivery) Err() error            { d.mu.Lock(); defer d.mu.Unlock(); return d.err }
func (d *Delivery) countTerminal() {
	if d.terminalCanceled {
		d.stats.Canceled++
	} else {
		d.stats.ConsumerErrors++
	}
}
func (d *Delivery) finish(err error, inFlight bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.err = err
	d.terminalCanceled = d.ctx.Err() != nil && errors.Is(err, d.ctx.Err())
	if inFlight {
		d.countTerminal()
	}
	for len(d.queue) > 0 {
		<-d.queue
		d.countTerminal()
	}
}
func (d *Delivery) run(consume func(context.Context, Event) error) {
	defer close(d.done)
	for {
		select {
		case <-d.ctx.Done():
			d.finish(d.ctx.Err(), false)
			return
		case e := <-d.queue:
			if err := d.ctx.Err(); err != nil {
				d.finish(err, true)
				return
			}
			if err := consume(d.ctx, e); err != nil {
				d.finish(err, true)
				return
			}
			d.mu.Lock()
			d.stats.Delivered++
			d.mu.Unlock()
		}
	}
}

// Active rejects nil, zero-value, canceled and failed sessions at composition time.
func (d *Delivery) Active() bool {
	if d == nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.ctx != nil && d.queue != nil && d.done != nil && d.err == nil && d.ctx.Err() == nil
}
