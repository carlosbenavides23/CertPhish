package collector

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/carlosbenavides23/CertPhish/internal/collector/config"
	"github.com/carlosbenavides23/CertPhish/internal/event"
)

func waitLifecycle(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("lifecycle fixture deadline")
	}
}
func offlineConfig(t *testing.T) config.Config {
	t.Helper()
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "temporarily unavailable", 503) }))
	t.Cleanup(fixture.Close)
	cfg := config.Config{}
	cfg.General.DisableDefaultLogs = true
	cfg.General.AdditionalLogs = []config.LogConfig{{URL: fixture.URL, Operator: "fixture"}}
	return cfg
}
func TestGracefulDrainAndStableFinalSave(t *testing.T) {
	cfg := offlineConfig(t)
	path := filepath.Join(t.TempDir(), "index.json")
	os.WriteFile(path, []byte("{}"), 0600)
	cfg.General.Recovery.Enabled = true
	cfg.General.Recovery.CTIndexFile = path
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int64
	c, err := NewCollector(context.Background(), cfg, func(context.Context, event.Event) error {
		if calls.Add(1) == 1 {
			close(started)
			<-release
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { c.Close(); <-c.Done() }()
	saved := make(chan struct{}, 1)
	c.save = func(string) error {
		if c.delivery.Stats().Delivered != 2 || c.watcher.Status().Workers != 0 {
			t.Error("final snapshot before drain/source stability")
		}
		saved <- struct{}{}
		return nil
	}
	c.delivery.Submit(event.Event{})
	waitLifecycle(t, started)
	c.delivery.Submit(event.Event{})
	c.Stop()
	at := c.stoppedAt
	c.Stop()
	if c.stoppedAt != at {
		t.Fatal("stop reset budget")
	}
	done := make(chan error, 1)
	go func() { done <- c.Start() }()
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	select {
	case <-saved:
	default:
		t.Fatal("missing final save")
	}
	if s := c.Snapshot().Delivery; s.Delivered != 2 || s.Canceled != 0 || s.Expired != 0 {
		t.Fatalf("not drained: %+v", s)
	}
}
func TestNonCooperativeCallbackBoundsAndOwnership(t *testing.T) {
	cfg := offlineConfig(t)
	started, release := make(chan struct{}), make(chan struct{})
	c, err := NewCollector(context.Background(), cfg, func(context.Context, event.Event) error {
		close(started)
		<-release
		return errors.New("late original error")
	})
	if err != nil {
		t.Fatal(err)
	}
	c.cooperative = 20 * time.Millisecond
	c.total = 60 * time.Millisecond
	c.delivery.Submit(event.Event{})
	waitLifecycle(t, started)
	c.delivery.Submit(event.Event{})
	c.Stop()
	begin := time.Now()
	err = c.Start()
	if !errors.Is(err, ErrIncomplete) || time.Since(begin) > time.Second {
		t.Fatalf("unbounded or successful incomplete stop: %v", err)
	}
	s := c.Snapshot().Delivery
	if s.Uncertain != 1 || s.Expired != 1 {
		t.Fatalf("unknown result miscounted: %+v", s)
	}
	if other, err := NewCollector(context.Background(), cfg, func(context.Context, event.Event) error { return nil }); err == nil {
		other.Close()
		t.Fatal("global state reused with unfinished callback")
	}
	close(release)
	waitLifecycle(t, c.Done())
	if c.ConsumerError() == nil {
		t.Fatal("late consumer error lost")
	}
}
func TestBlockedPeriodicSaveDoesNotPublishFinal(t *testing.T) {
	cfg := offlineConfig(t)
	path := filepath.Join(t.TempDir(), "index.json")
	os.WriteFile(path, []byte("{}"), 0600)
	cfg.General.Recovery.Enabled = true
	cfg.General.Recovery.CTIndexFile = path
	c, err := NewCollector(context.Background(), cfg, func(context.Context, event.Event) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	var writes atomic.Int64
	c.cooperative = 20 * time.Millisecond
	c.total = 60 * time.Millisecond
	c.saveInterval = time.Nanosecond
	c.save = func(string) error { writes.Add(1); close(entered); <-release; return nil }
	done := make(chan error, 1)
	go func() { done <- c.Start() }()
	waitLifecycle(t, entered)
	c.Stop()
	if err := <-done; !errors.Is(err, ErrIncomplete) {
		t.Fatal("blocked persistence hidden", err)
	}
	close(release)
	waitLifecycle(t, c.Done())
	if writes.Load() != 1 {
		t.Fatal("published arbitrary final checkpoint after timeout")
	}
}
func TestCriticalSaveErrorAndConsumerErrorSurviveStop(t *testing.T) {
	cfg := offlineConfig(t)
	path := filepath.Join(t.TempDir(), "index.json")
	os.WriteFile(path, []byte("{}"), 0600)
	cfg.General.Recovery.Enabled = true
	cfg.General.Recovery.CTIndexFile = path
	c, err := NewCollector(context.Background(), cfg, func(context.Context, event.Event) error { return context.Canceled })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { c.Close(); <-c.Done() }()
	sentinel := errors.New("required save failed")
	c.save = func(string) error { return sentinel }
	c.delivery.Submit(event.Event{})
	waitLifecycle(t, c.delivery.Done())
	c.Stop()
	err = c.Start()
	if !errors.Is(err, context.Canceled) || c.ConsumerError() != context.Canceled {
		t.Fatal("consumer cancellation-shaped failure hidden", err)
	}
	// A source start rejected by an already failed session is not a stable final-save state.
	if err == nil {
		t.Fatal("terminal error hidden")
	}
}
func TestFailedRecoveryPrecedesAcquisition(t *testing.T) {
	cfg := offlineConfig(t)
	cfg.General.Recovery.Enabled = true
	cfg.General.Recovery.CTIndexFile = filepath.Join(t.TempDir(), "absent")
	if c, err := NewCollector(context.Background(), cfg, func(context.Context, event.Event) error { return nil }); err == nil {
		c.Close()
		t.Fatal("missing checkpoint allowed startup")
	}
	// Constructor failure releases process ownership; valid empty recovery can be opened safely.
	os.WriteFile(cfg.General.Recovery.CTIndexFile, []byte("{}"), 0600)
	c, err := NewCollector(context.Background(), cfg, func(context.Context, event.Event) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	waitLifecycle(t, c.Done())
}

func TestRequiredFinalSaveFailureIsTerminal(t *testing.T) {
	cfg := offlineConfig(t)
	path := filepath.Join(t.TempDir(), "index.json")
	os.WriteFile(path, []byte("{}"), 0600)
	cfg.General.Recovery.Enabled = true
	cfg.General.Recovery.CTIndexFile = path
	c, err := NewCollector(context.Background(), cfg, func(context.Context, event.Event) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { c.Close(); <-c.Done() }()
	sentinel := errors.New("final checkpoint failed")
	c.save = func(string) error { return sentinel }
	c.Stop()
	if err := c.Start(); !errors.Is(err, sentinel) {
		t.Fatalf("required save failure hidden: %v", err)
	}
}

func TestStableFinalizationUsesRemainingBudget(t *testing.T) {
	cfg := offlineConfig(t)
	path := filepath.Join(t.TempDir(), "index.json")
	os.WriteFile(path, []byte("{}"), 0600)
	cfg.General.Recovery.Enabled = true
	cfg.General.Recovery.CTIndexFile = path
	c, err := NewCollector(context.Background(), cfg, func(context.Context, event.Event) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { c.Close(); <-c.Done() }()
	c.cooperative = 100 * time.Millisecond
	c.total = time.Second
	entered, release := make(chan struct{}), make(chan struct{})
	c.save = func(string) error { close(entered); <-release; return nil }
	c.Stop()
	done := make(chan error, 1)
	go func() { done <- c.Start() }()
	waitLifecycle(t, entered)
	timer := time.NewTimer(time.Until(c.stoppedAt.Add(c.cooperative + 10*time.Millisecond)))
	defer timer.Stop()
	<-timer.C
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("stable finalization lost its remaining global budget: %v", err)
	}
}
