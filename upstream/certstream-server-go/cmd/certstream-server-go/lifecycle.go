package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/d-Rickyy-b/certstream-server-go/internal/certstream"
)

type shutdownNoticeKey struct{}

func notifyShutdown(ctx context.Context, at time.Time) {
	if ch, ok := ctx.Value(shutdownNoticeKey{}).(chan time.Time); ok {
		select {
		case ch <- at:
		default:
		}
	}
}

// supervise is executable policy. The timer remains independent of callbacks,
// file operations and stderr. A forced exit never claims all goroutines stopped.
func supervise(parent context.Context, signals <-chan os.Signal, notice chan time.Time, budget time.Duration, run func(context.Context) error, force func(int)) error {
	ctx, cancel := context.WithCancel(context.WithValue(parent, shutdownNoticeKey{}, notice))
	defer cancel()
	result := make(chan error, 1)
	go func() { result <- run(ctx) }()
	var deadline <-chan time.Time
	var timer *time.Timer
	var end time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	arm := func(at time.Time) {
		target := at.Add(budget)
		if end.IsZero() || target.Before(end) {
			end = target
			if timer != nil {
				timer.Stop()
			}
			timer = time.NewTimer(time.Until(end))
			deadline = timer.C
		}
	}
	stopping := false
	parentDone := parent.Done()
	for {
		select {
		case err := <-result:
			if !end.IsZero() && !time.Now().Before(end) {
				return errors.Join(err, certstream.ErrIncomplete)
			}
			return err
		case <-parentDone:
			parentDone = nil
			arm(time.Now())
			stopping = true
			cancel()
		case <-signals:
			if stopping {
				force(1)
				return certstream.ErrIncomplete
			}
			stopping = true
			arm(time.Now())
			cancel()
		case at := <-notice:
			arm(at)
		case <-deadline:
			force(1)
			return errors.Join(certstream.ErrIncomplete, errors.New("executable shutdown deadline expired"))
		}
	}
}
func executeProcess(run func(context.Context) error) error {
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signals)
	return supervise(context.Background(), signals, make(chan time.Time, 1), certstream.GlobalShutdown, run, func(code int) {
		go func() { fmt.Fprintln(os.Stderr, "collector shutdown incomplete: forced executable exit") }()
		os.Exit(code)
	})
}
