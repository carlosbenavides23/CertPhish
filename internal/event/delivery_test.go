package event

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func await(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(3 * time.Second):
		t.Fatal("delivery did not terminate")
	}
}
func TestDeliveryOwnershipAndSaturation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	got := make(chan Event, 2)
	d := NewDelivery(ctx, 1, func(_ context.Context, e Event) error {
		once.Do(func() { close(started); <-release })
		got <- e
		return nil
	})
	cn := "original"
	now := time.Unix(0, 0)
	e := Event{Domains: []string{"a"}, DNSNames: []string{}, CommonName: &cn, Identity: &Identity{SHA256: "hash"}, NotBefore: &now}
	if err := d.Submit(e); err != nil {
		t.Fatal(err)
	}
	await(t, started)
	if err := d.Submit(e); err != nil {
		t.Fatal(err)
	}
	var submissions sync.WaitGroup
	for range 7 {
		submissions.Add(1)
		go func() {
			defer submissions.Done()
			if !errors.Is(d.Submit(e), ErrSaturated) {
				t.Error("missing overflow")
			}
		}()
	}
	submissions.Wait()
	e.Domains[0] = "mutated"
	*e.CommonName = "mutated"
	e.Identity.SHA256 = "mutated"
	*e.NotBefore = time.Now()
	close(release)
	for range 2 {
		select {
		case received := <-got:
			if received.Domains[0] != "a" || *received.CommonName != "original" || received.Identity.SHA256 != "hash" || !received.NotBefore.Equal(time.Unix(0, 0)) || received.DNSNames == nil {
				t.Fatalf("ownership lost: %+v", received)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("no delivery")
		}
	}
	cancel()
	await(t, d.Done())
	s := d.Stats()
	if s.Saturated != 7 || s.Accepted != 2 || s.Delivered != 2 || s.ConsumerErrors != 0 {
		t.Fatalf("stats %+v", s)
	}
	if !errors.Is(d.Err(), context.Canceled) {
		t.Fatal(d.Err())
	}
}
func TestDeliveryTerminalAccounting(t *testing.T) {
	for _, failure := range []bool{false, true} {
		t.Run(map[bool]string{false: "cancel", true: "consumer error"}[failure], func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			started, release := make(chan struct{}), make(chan struct{})
			sentinel := errors.New("consumer failed")
			d := NewDelivery(ctx, 2, func(ctx context.Context, e Event) error {
				close(started)
				<-release
				if failure {
					return sentinel
				}
				<-ctx.Done()
				return ctx.Err()
			})
			d.Submit(Event{})
			await(t, started)
			d.Submit(Event{})
			d.Submit(Event{})
			if !failure {
				cancel()
			}
			close(release)
			await(t, d.Done())
			err := d.Submit(Event{})
			s := d.Stats()
			if s.Saturated != 0 || s.Delivered != 0 || s.Accepted != 3 {
				t.Fatalf("stats %+v", s)
			}
			if failure {
				cancel()
				if !errors.Is(d.Submit(Event{}), sentinel) || d.Stats().ConsumerErrors != 3 || d.Stats().Canceled != 0 {
					t.Fatal("terminal classification changed after cancellation")
				}
				if !errors.Is(err, sentinel) || s.ConsumerErrors != 3 || s.Canceled != 0 {
					t.Fatalf("error=%v stats=%+v", err, s)
				}
			} else {
				if !errors.Is(err, context.Canceled) || s.Canceled != 2 || s.ConsumerErrors != 1 {
					t.Fatalf("error=%v stats=%+v", err, s)
				}
			}
		})
	}
}

func TestSealDrainAndLateRejections(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	d := NewDelivery(context.Background(), 2, func(context.Context, Event) error { once.Do(func() { close(started); <-release }); return nil })
	d.Submit(Event{})
	await(t, started)
	d.Submit(Event{})
	d.Submit(Event{})
	if !errors.Is(d.Submit(Event{}), ErrSaturated) {
		t.Fatal("overflow during drain preparation lost")
	}
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() { defer wg.Done(); d.Seal() }()
	}
	wg.Wait()
	if !errors.Is(d.Submit(Event{}), ErrSealed) {
		t.Fatal("sealed admission accepted")
	}
	close(release)
	await(t, d.Done())
	s := d.Stats()
	if d.Err() != nil || s.Accepted != 3 || s.Delivered != 3 || s.Saturated != 1 || s.RejectedTerminal != 1 || s.Uncertain != 0 {
		t.Fatalf("drain: %+v err=%v", s, d.Err())
	}
}
func TestDeadlineUncertainAndOriginalError(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	sentinel := errors.New("original callback failure")
	d := NewDelivery(context.Background(), 2, func(context.Context, Event) error { close(started); <-release; return sentinel })
	d.Submit(Event{})
	await(t, started)
	d.Submit(Event{})
	d.Submit(Event{})
	d.Abort(ErrShutdownDeadline)
	d.Abort(context.Canceled)
	d.Submit(Event{})
	s := d.Stats()
	if s.Expired != 2 || s.Uncertain != 1 || s.ConsumerErrors != 0 || s.Canceled != 0 || s.RejectedTerminal != 1 {
		t.Fatalf("uncertain callback counted as lost: %+v", s)
	}
	select {
	case <-d.Done():
		t.Fatal("callback still running")
	default:
	}
	close(release)
	await(t, d.Done())
	s = d.Stats()
	if !errors.Is(d.ConsumerErr(), sentinel) || !errors.Is(d.Err(), sentinel) || s.ConsumerErrors != 1 || s.Expired != 2 || s.Uncertain != 0 || s.Accepted != s.Delivered+s.ConsumerErrors+s.Expired+s.Canceled {
		t.Fatalf("double count or error lost: %+v err=%v", s, d.Err())
	}
}
