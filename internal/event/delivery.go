package event

import (
	"context"
	"errors"
	"sync"
)

const DefaultCapacity = 1000

var (
	ErrSaturated        = errors.New("internal event queue saturated")
	ErrSealed           = errors.New("internal event admission sealed")
	ErrShutdownDeadline = errors.New("shutdown cooperative deadline expired")
)

// Terminal counters partition accepted events only. RejectedTerminal counts
// subsequent rejected submissions separately. Uncertain is a live in-flight gauge.
type Stats struct {
	Accepted, Delivered, Saturated, Canceled, ConsumerErrors uint64
	Expired, Uncertain, RejectedTerminal, Queued             uint64
}

type Delivery struct {
	mu                           sync.Mutex
	queue                        chan Event
	ctx                          context.Context
	cancel                       context.CancelCauseFunc
	done                         chan struct{}
	changed                      chan struct{}
	sealed, terminated, inFlight bool
	err, consumerErr             error
	stats                        Stats
}

func NewDelivery(parent context.Context, capacity int, consume func(context.Context, Event) error) *Delivery {
	if parent == nil || capacity <= 0 || consume == nil {
		panic("invalid delivery configuration")
	}
	ctx, cancel := context.WithCancelCause(parent)
	d := &Delivery{ctx: ctx, cancel: cancel, queue: make(chan Event, capacity), done: make(chan struct{}), changed: make(chan struct{}, 1)}
	go d.run(consume)
	return d
}
func (d *Delivery) wake() {
	select {
	case d.changed <- struct{}{}:
	default:
	}
}
func (d *Delivery) Submit(e Event) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.sealed || d.terminated || d.ctx.Err() != nil {
		d.stats.RejectedTerminal++
		if d.err != nil {
			return d.err
		}
		if d.ctx.Err() != nil {
			return context.Cause(d.ctx)
		}
		return ErrSealed
	}
	if len(d.queue) == cap(d.queue) {
		d.stats.Saturated++
		return ErrSaturated
	}
	d.queue <- e.Clone()
	d.stats.Accepted++
	d.wake()
	return nil
}

// Seal is idempotent and synchronized with Submit; the data channel is never
// closed under producers. Done closes when all accepted callbacks have returned.
func (d *Delivery) Seal() { d.mu.Lock(); d.sealed = true; d.mu.Unlock(); d.wake() }
func (d *Delivery) Abort(cause error) {
	if cause == nil {
		cause = context.Canceled
	}
	d.cancel(cause)
	d.mu.Lock()
	d.terminateLocked(cause)
	d.mu.Unlock()
	d.wake()
}
func (d *Delivery) terminateLocked(cause error) {
	if d.terminated {
		return
	}
	d.terminated = true
	d.sealed = true
	d.err = cause
	n := uint64(len(d.queue))
	for len(d.queue) > 0 {
		<-d.queue
	}
	switch {
	case errors.Is(cause, ErrShutdownDeadline):
		d.stats.Expired += n
	case d.ctx.Err() != nil && errors.Is(cause, context.Cause(d.ctx)):
		d.stats.Canceled += n
	case d.consumerErr != nil:
		d.stats.ConsumerErrors += n
	default:
		d.stats.Canceled += n
	}
}
func (d *Delivery) run(consume func(context.Context, Event) error) {
	defer close(d.done)
	for {
		d.mu.Lock()
		if d.ctx.Err() != nil {
			d.terminateLocked(context.Cause(d.ctx))
		}
		if d.terminated || (d.sealed && len(d.queue) == 0) {
			d.mu.Unlock()
			return
		}
		if len(d.queue) == 0 {
			d.mu.Unlock()
			select {
			case <-d.ctx.Done():
			case <-d.changed:
			}
			continue
		}
		e := <-d.queue
		d.inFlight = true
		d.mu.Unlock()
		err := consume(d.ctx, e)
		d.mu.Lock()
		d.inFlight = false
		// Preserve the original callback error even when an abort happened concurrently.
		if err != nil {
			d.consumerErr = err
			d.stats.ConsumerErrors++
			d.terminateLocked(err)
		} else {
			d.stats.Delivered++
		}
		d.mu.Unlock()
	}
}
func (d *Delivery) Stats() Stats {
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.stats
	s.Queued = uint64(len(d.queue))
	if d.inFlight {
		s.Uncertain = 1
	}
	return s
}
func (d *Delivery) Done() <-chan struct{} { return d.done }
func (d *Delivery) Err() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.consumerErr != nil {
		return d.consumerErr
	}
	return d.err
}
func (d *Delivery) ConsumerErr() error { d.mu.Lock(); defer d.mu.Unlock(); return d.consumerErr }
func (d *Delivery) Active() bool {
	if d == nil {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.ctx != nil && !d.sealed && !d.terminated && d.ctx.Err() == nil
}
