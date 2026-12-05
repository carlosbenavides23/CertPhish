// Package collector owns the local collector lifecycle, not process termination.
package collector

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/carlosbenavides23/CertPhish/internal/collector/certificatetransparency"
	"github.com/carlosbenavides23/CertPhish/internal/collector/config"
	"github.com/carlosbenavides23/CertPhish/internal/collector/metrics"
	"github.com/carlosbenavides23/CertPhish/internal/event"
)

const CooperativeShutdown = 25 * time.Second
const GlobalShutdown = 30 * time.Second

var ErrIncomplete = errors.New("incomplete collector shutdown")
var globalOwner atomic.Bool

type Collector struct {
	parent    context.Context
	delivery  *event.Delivery
	watcher   *certificatetransparency.Watcher
	cfg       config.Config
	state     atomic.Int32 // 0 constructed, 1 started, 2 closed without starting
	stopOnce  sync.Once
	stopCh    chan struct{}
	done      chan struct{}
	shutdown  chan time.Time
	stoppedAt time.Time // published by closing stopCh
	aborted   atomic.Bool
	// Internal durations are injectable by package fixtures, not runtime options.
	cooperative, total, saveInterval time.Duration
	save                             func(string) error
}

func NewCollector(ctx context.Context, cfg config.Config, consume func(context.Context, event.Event) error) (*Collector, error) {
	if ctx == nil || consume == nil {
		return nil, errors.New("context and internal consumer are required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !globalOwner.CompareAndSwap(false, true) {
		return nil, errors.New("a collector or index initializer already owns process-global state")
	}
	success := false
	defer func() {
		if !success {
			globalOwner.Store(false)
		}
	}()
	if !cfg.General.Valid() {
		return nil, config.ErrInvalidConfig
	}
	config.AppConfig = cfg
	metrics.Metrics.Reset()
	if cfg.General.Recovery.Enabled {
		if err := metrics.Metrics.LoadCTIndex(cfg.General.Recovery.CTIndexFile); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	d := event.NewDelivery(context.Background(), event.DefaultCapacity, consume)
	w, err := certificatetransparency.NewWatcherWithDelivery(context.Background(), d)
	if err != nil {
		d.Abort(err)
		return nil, err
	}
	success = true
	return &Collector{parent: ctx, delivery: d, watcher: w, cfg: cfg, stopCh: make(chan struct{}), done: make(chan struct{}), shutdown: make(chan time.Time, 1), cooperative: CooperativeShutdown, total: GlobalShutdown, saveInterval: 30 * time.Second, save: metrics.Metrics.SaveCertIndexes}, nil
}
func (c *Collector) Stop() {
	c.stopOnce.Do(func() { c.stoppedAt = time.Now(); c.shutdown <- c.stoppedAt; close(c.stopCh); c.watcher.Stop() })
}
func (c *Collector) Done() <-chan struct{}             { return c.done }
func (c *Collector) ConsumerError() error              { return c.delivery.ConsumerErr() }
func (c *Collector) ShutdownStarted() <-chan time.Time { return c.shutdown }
func (c *Collector) Close() {
	if c.state.CompareAndSwap(0, 2) {
		c.Stop()
		c.delivery.Abort(context.Canceled)
		go func() { <-c.delivery.Done(); globalOwner.Store(false); close(c.done) }()
		return
	}
	c.Stop()
}
func (c *Collector) Start() error {
	if !c.state.CompareAndSwap(0, 1) {
		return errors.New("collector can only start once")
	}
	sourceDone := make(chan struct{})
	var sourceErr error
	go func() { defer close(sourceDone); sourceErr = c.watcher.Start() }()
	saverCtx, cancelSaver := context.WithCancel(context.Background())
	saverDone := make(chan struct{})
	var saverErr error
	go func() {
		defer close(saverDone)
		if !c.cfg.General.Recovery.Enabled {
			return
		}
		ticker := time.NewTicker(c.saveInterval)
		defer ticker.Stop()
		for {
			select {
			case <-saverCtx.Done():
				return
			case <-ticker.C:
				if saverCtx.Err() != nil {
					return
				}
				if err := c.save(c.cfg.General.Recovery.CTIndexFile); err != nil {
					saverErr = err
					return
				}
			}
		}
	}()
	// A disabled saver has no terminal failure; do not select its closed Done forever.
	saverFailure := saverDone
	if !c.cfg.General.Recovery.Enabled {
		saverFailure = nil
	}
	select {
	case <-c.parent.Done():
	case <-c.stopCh:
	case <-c.delivery.Done():
	case <-sourceDone:
	case <-saverFailure:
	}
	c.Stop()
	cancelSaver()
	cooperative := time.NewTimer(time.Until(c.stoppedAt.Add(c.cooperative)))
	defer cooperative.Stop()
	global := time.NewTimer(time.Until(c.stoppedAt.Add(c.total)))
	defer global.Stop()
	finalized := make(chan struct{})
	cooperativeDone := make(chan struct{})
	var settledAt time.Time
	var finalErr error
	go func() {
		defer close(finalized)
		defer close(c.done)
		defer globalOwner.Store(false)
		<-sourceDone
		c.delivery.Seal()
		<-c.delivery.Done()
		settledAt = time.Now()
		if settledAt.After(c.stoppedAt.Add(c.cooperative)) {
			c.aborted.Store(true)
		}
		close(cooperativeDone)
		<-saverDone
		finalErr = errors.Join(sourceErr, saverErr, c.delivery.ConsumerErr())
		if settledAt.After(c.stoppedAt.Add(c.cooperative)) {
			finalErr = errors.Join(finalErr, ErrIncomplete)
		}
		if !c.aborted.Load() && sourceErr == nil && c.cfg.General.Recovery.Enabled {
			finalErr = errors.Join(finalErr, c.save(c.cfg.General.Recovery.CTIndexFile))
		}
	}()
	// Ownership cannot be reused after timeout while old callbacks/I/O may still run.
	var incomplete error
	for {
		select {
		case <-finalized:
			if !time.Now().Before(c.stoppedAt.Add(c.total)) {
				return errors.Join(finalErr, incomplete, ErrIncomplete)
			}
			return errors.Join(finalErr, incomplete)
		case <-cooperative.C:
			select {
			case <-cooperativeDone:
				if !settledAt.After(c.stoppedAt.Add(c.cooperative)) {
					continue
				}
			default:
			}
			incomplete = fmt.Errorf("%w: cooperative deadline expired", ErrIncomplete)
			c.aborted.Store(true)
			c.watcher.Abort(event.ErrShutdownDeadline)
			c.delivery.Abort(event.ErrShutdownDeadline)
		case <-global.C:
			c.aborted.Store(true)
			c.watcher.Abort(event.ErrShutdownDeadline)
			c.delivery.Abort(event.ErrShutdownDeadline)
			return errors.Join(incomplete, fmt.Errorf("%w: global deadline expired; goroutines or I/O may remain", ErrIncomplete), c.delivery.ConsumerErr())
		}
	}
}

type Snapshot struct {
	CT       metrics.Snapshot
	Delivery event.Stats
	Source   certificatetransparency.Status
}

func (c *Collector) Snapshot() Snapshot {
	return Snapshot{CT: metrics.Metrics.Snapshot(), Delivery: c.delivery.Stats(), Source: c.watcher.Status()}
}

type IndexInitializer struct{ cfg config.Config }

func NewRawCertstream(cfg config.Config) *IndexInitializer { return &IndexInitializer{cfg: cfg} }
func (i *IndexInitializer) CreateIndexFile(ctx context.Context, path string) error {
	if ctx == nil {
		return errors.New("index initialization requires a context")
	}
	if !globalOwner.CompareAndSwap(false, true) {
		return errors.New("a collector or index initializer already owns process-global state")
	}
	defer globalOwner.Store(false)
	if !i.cfg.General.Valid() {
		return config.ErrInvalidConfig
	}
	config.AppConfig = i.cfg
	return certificatetransparency.NewWatcher().CreateIndexFile(ctx, path)
}
