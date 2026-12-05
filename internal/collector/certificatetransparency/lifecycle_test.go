package certificatetransparency

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/carlosbenavides23/CertPhish/internal/collector/config"
	"github.com/carlosbenavides23/CertPhish/internal/collector/metrics"
	"github.com/carlosbenavides23/CertPhish/internal/collector/models"
	"github.com/carlosbenavides23/CertPhish/internal/event"
	ct "github.com/google/certificate-transparency-go"
	"github.com/google/certificate-transparency-go/loglist3"
)

type blockingDiscovery struct {
	entered, release chan struct{}
	logs             loglist3.LogList
}

func (f *blockingDiscovery) Fetch(context.Context) (loglist3.LogList, error) {
	close(f.entered)
	<-f.release
	return f.logs, nil
}
func waitFor(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("fixture deadline")
	}
}
func TestLateDiscoveryCannotPublishAfterStop(t *testing.T) {
	old := config.AppConfig
	defer func() { config.AppConfig = old }()
	config.AppConfig = config.Config{}
	config.AppConfig.General.Valid()
	d := event.NewDelivery(context.Background(), 1, func(context.Context, event.Event) error { return nil })
	defer d.Abort(context.Canceled)
	w, err := NewWatcherWithDelivery(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	f := &blockingDiscovery{entered: make(chan struct{}), release: make(chan struct{}), logs: loglist3.LogList{Operators: []*loglist3.Operator{{Name: "fixture", Logs: []*loglist3.Log{{URL: "https://late.example/log"}}}}}}
	w.fetcher = f
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := w.Start(); err != nil {
			t.Error(err)
		}
	}()
	waitFor(t, f.entered)
	w.Stop()
	w.Stop()
	close(f.release)
	waitFor(t, done)
	if w.Status().Workers != 0 {
		t.Fatal("late worker admitted")
	}
	if _, ok := <-w.certChan; ok {
		t.Fatal("acquisition channel not closed")
	}
}
func TestDiscoveryRequestCancellation(t *testing.T) {
	entered := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(entered); <-r.Context().Done() }))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, err := NewHTTPLogListFetcher(server.URL).Fetch(ctx)
		if err == nil {
			t.Error("canceled fetch succeeded")
		}
	}()
	waitFor(t, entered)
	cancel()
	waitFor(t, done)
}
func TestGenerationBarrierOrdersResume(t *testing.T) {
	metrics.Metrics.Reset()
	entries := make(chan models.Entry, 5)
	w := &worker{ctURL: "https://ct.example/log", entryChan: entries}
	entries <- models.Entry{Data: models.Data{Source: models.Source{Operator: "fixture", NormalizedURL: "ct.example/log"}, CertIndex: 110}}
	flushed := make(chan struct{})
	go func() {
		defer close(flushed)
		if err := w.flush(); err != nil {
			t.Error(err)
		}
	}()
	// A barrier cannot complete before the queued generation handoff is consumed.
	select {
	case <-flushed:
		t.Fatal("unsettled generation advanced")
	default:
	}
	first := <-entries
	handleEntry(first, nil)
	barrier := <-entries
	if barrier.Barrier == nil {
		t.Fatal("missing barrier")
	}
	if i, _ := metrics.Metrics.LookupCTIndex("ct.example/log"); i != 110 {
		t.Fatal("old generation not settled")
	}
	close(barrier.Barrier)
	waitFor(t, flushed)
	i, ok := metrics.Metrics.LookupCTIndex("ct.example/log")
	if !ok || i != 110 {
		t.Fatal("resume regressed")
	}
	// The next generation replays 110 inclusively, never the stale pre-barrier value.
	metrics.Metrics.Inc("fixture", "ct.example/log", i)
	if metrics.Metrics.GetCTIndex("ct.example/log") != 110 {
		t.Fatal("replay moved backwards")
	}
}
func TestUnknownZeroAndAheadPositions(t *testing.T) {
	metrics.Metrics.Reset()
	w := &worker{ctURL: "https://ct.example/new"}
	if err := w.position(500); err != nil || w.ctIndex != 500 || !w.resumeSet {
		t.Fatal("unknown log did not tail", err)
	}
	if err := w.position(700); err != nil || w.ctIndex != 500 {
		t.Fatal("internal restart skipped forward", err)
	}
	zero := &worker{ctURL: "https://ct.example/zero", resumeSet: true}
	if err := zero.position(500); err != nil || zero.ctIndex != 0 {
		t.Fatal("known zero lost")
	}
	ahead := &worker{ctURL: "https://ct.example/ahead", resumeSet: true, ctIndex: 501}
	if err := ahead.position(500); !errors.Is(err, ErrPositionAhead) || ahead.ctIndex != 501 {
		t.Fatal("incompatible position reset", err)
	}
}
func TestInitializedWorkerCancellationAndNoAdmission(t *testing.T) {
	old := config.AppConfig
	defer func() { config.AppConfig = old }()
	config.AppConfig = config.Config{}
	config.AppConfig.General.Valid()
	w := NewWatcher()
	w.Stop()
	w.workersMu.Lock()
	if w.addLogIfNew("fixture", "log", "https://never.example", false) {
		t.Fatal("admitted after stop")
	}
	w.workersMu.Unlock()
	ctx, cancel := context.WithCancel(context.Background())
	worker := &worker{cancel: cancel}
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() { defer wg.Done(); worker.stop() }()
	}
	wg.Wait()
	waitFor(t, ctx.Done())
}

func TestParserRejectionsAreAggregated(t *testing.T) {
	der, tbs := certificateFixture(t, true)
	cert := ConvertTileLeafToRawLogEntry(TileLeaf{X509Entry: der}, 0)
	precert := ConvertTileLeafToRawLogEntry(TileLeaf{EntryType: 1, PrecertEntry: tbs}, 1)
	cert.Chain = []ct.ASN1Cert{{Data: []byte("bad chain")}}
	precert.Chain = []ct.ASN1Cert{{Data: []byte("bad chain")}}
	before := atomic.LoadInt64(&metrics.ParserRejected)
	w := &worker{ctURL: "https://ct.example/rejection", entryChan: make(chan models.Entry, 1)}
	w.foundCertCallback(cert)
	w.foundPrecertCallback(precert)
	if atomic.LoadInt64(&metrics.ParserRejected) != before+2 || len(w.entryChan) != 0 {
		t.Fatal("parser rejection semantics/count changed")
	}
}
