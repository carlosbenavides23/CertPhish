// Package certstream composes the local collector and its internal delivery owner.
package certstream

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"

	"github.com/d-Rickyy-b/certstream-server-go/event"
	"github.com/d-Rickyy-b/certstream-server-go/internal/certificatetransparency"
	"github.com/d-Rickyy-b/certstream-server-go/internal/config"
	"github.com/d-Rickyy-b/certstream-server-go/internal/metrics"
)

// Collector owns session cancellation, consumer lifetime, statistics and result.
// Upstream configuration/state remain process-global: use one collector per process.
type Collector struct {
	ctx      context.Context
	cancel   context.CancelFunc
	delivery *event.Delivery
	watcher  *certificatetransparency.Watcher
	started  atomic.Bool
}

func NewCollector(ctx context.Context, cfg config.Config, consume func(context.Context, event.Event) error) (*Collector, error) {
	if ctx == nil || consume == nil {
		return nil, errors.New("context and internal consumer are required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !cfg.General.Valid() {
		return nil, config.ErrInvalidConfig
	}
	config.AppConfig = cfg
	sessionCtx, cancel := context.WithCancel(ctx)
	d := event.NewDelivery(sessionCtx, event.DefaultCapacity, consume)
	w, err := certificatetransparency.NewWatcherWithDelivery(sessionCtx, d)
	if err != nil {
		cancel()
		<-d.Done()
		return nil, err
	}
	return &Collector{ctx: sessionCtx, cancel: cancel, delivery: d, watcher: w}, nil
}

// Start runs once. Stop requests cancellation; delivery cancellation abandons queued
// events under the approved policy. Full recovery/drain coordination is deferred.
func (c *Collector) Start() error {
	if !c.started.CompareAndSwap(false, true) {
		return errors.New("collector can only start once")
	}
	defer func() { c.cancel(); <-c.delivery.Done() }()
	finished := make(chan error, 1)
	go func() { finished <- c.watcher.Start() }()
	var result error
	select {
	case result = <-finished:
		c.watcher.Stop()
	case <-c.ctx.Done():
		c.watcher.Stop()
		result = <-finished
	case <-c.delivery.Done():
		result = c.delivery.Err()
		c.watcher.Stop()
		<-finished
	}
	// A consumer failure must not be hidden by a concurrent source completion or stop.
	c.cancel()
	<-c.delivery.Done()
	if err := c.delivery.Err(); err != nil && c.delivery.Stats().ConsumerErrors > 0 {
		return fmt.Errorf("internal delivery terminated: %w", err)
	}
	if result != nil {
		return result
	}
	return nil
}

func (c *Collector) Stop() { c.cancel() }

// Close releases an unused session too. The callback must cooperate with context.
func (c *Collector) Close() { c.cancel(); <-c.delivery.Done() }

type Snapshot struct {
	CT       metrics.Snapshot
	Delivery event.Stats
}

func (c *Collector) Snapshot() Snapshot {
	return Snapshot{CT: metrics.Metrics.Snapshot(), Delivery: c.delivery.Stats()}
}

// NewRawCertstream retains the independent current-position index initializer.
type IndexInitializer struct{}

func NewRawCertstream(cfg config.Config) *IndexInitializer {
	config.AppConfig = cfg
	return &IndexInitializer{}
}
func (*IndexInitializer) CreateIndexFile(path string) error {
	return certificatetransparency.NewWatcher().CreateIndexFile(path)
}
