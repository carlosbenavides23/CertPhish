package certificatetransparency

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"

	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/carlosbenavides23/CertPhish/internal/collector/config"
	"github.com/carlosbenavides23/CertPhish/internal/collector/metrics"
	"github.com/carlosbenavides23/CertPhish/internal/collector/models"
	"github.com/carlosbenavides23/CertPhish/internal/event"

	ct "github.com/google/certificate-transparency-go"
	"github.com/google/certificate-transparency-go/client"
	"github.com/google/certificate-transparency-go/jsonclient"
	"github.com/google/certificate-transparency-go/loglist3"
	"github.com/google/certificate-transparency-go/scanner"
)

var UserAgent = fmt.Sprintf("Certstream Server v%s (github.com/d-Rickyy-b/certstream-server-go)", config.Version)

// Watcher is a central component within certstream-server-go. It manages the workers for all the monitored ct logs.
// It keeps track of all the monitored logs and periodically checks for new logs that aren't monitored yet.
type Watcher struct {
	delivery       *event.Delivery
	fetcher        LogListFetcher
	workers        []*worker
	workersMu      sync.RWMutex
	wg             sync.WaitGroup
	context        context.Context
	certChan       chan models.Entry
	cancelFunc     context.CancelFunc
	abortCtx       context.Context
	abortFunc      context.CancelCauseFunc
	started        atomic.Bool
	stopping       atomic.Bool
	failures       map[string]string
	discoveryError string
}

// NewWatcher constructs an index initializer; acquisition requires a live delivery.
func NewWatcher() *Watcher {
	ctx, cancel := context.WithCancel(context.Background())
	abort, abortFunc := context.WithCancelCause(context.Background())
	return &Watcher{certChan: make(chan models.Entry, 5000), context: ctx, cancelFunc: cancel, abortCtx: abort, abortFunc: abortFunc, failures: make(map[string]string), fetcher: googleLogListFetcher}
}
func NewWatcherWithDelivery(ctx context.Context, delivery *event.Delivery) (*Watcher, error) {
	if ctx == nil || delivery == nil || !delivery.Active() {
		return nil, errors.New("active internal delivery session is required")
	}
	w := NewWatcher()
	w.cancelFunc()
	w.context, w.cancelFunc = context.WithCancel(ctx)
	w.delivery = delivery
	return w, nil
}
func (w *Watcher) Start() error {
	if w.context == nil || w.delivery == nil || !w.delivery.Active() {
		return errors.New("active internal delivery session is required")
	}
	if !w.started.CompareAndSwap(false, true) {
		return errors.New("watcher can only start once")
	}
	defer w.cancelFunc()
	handlerDone := make(chan struct{})
	go func() { defer close(handlerDone); w.handle() }()
	// This goroutine owns discovery and registration. It never waits for producers
	// until admission has been fenced; no concurrent refresh can add to a zero wg.
	w.updateLogs()
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for w.context.Err() == nil {
		select {
		case <-w.context.Done():
		case <-ticker.C:
			w.updateLogs()
		}
	}
	w.Stop()
	w.wg.Wait()
	close(w.certChan)
	<-handlerDone
	return nil
}

type Status struct {
	Workers        int
	Degraded       bool
	DiscoveryError string
	Failures       map[string]string
}

func (w *Watcher) Status() Status {
	w.workersMu.RLock()
	defer w.workersMu.RUnlock()
	f := make(map[string]string, len(w.failures))
	for k, v := range w.failures {
		f[k] = v
	}
	return Status{Workers: len(w.workers), Degraded: len(w.workers) == 0 || len(f) > 0 || w.discoveryError != "", DiscoveryError: w.discoveryError, Failures: f}
}
func (w *Watcher) fail(key string, err error) {
	w.workersMu.Lock()
	defer w.workersMu.Unlock()
	if err == nil {
		delete(w.failures, key)
	} else {
		w.failures[key] = err.Error()
	}
}

// updateLogs checks the Google log list for new logs once and adds new workers for those to the watcher.
func (w *Watcher) updateLogs() {
	// Get a list of urls of all CT logs provided by Google
	logList, err := getAllLogs(w.context, w.fetcher)
	w.workersMu.Lock()
	defer w.workersMu.Unlock()
	if w.stopping.Load() || w.context.Err() != nil {
		return
	}
	if err != nil {
		w.discoveryError = err.Error()
		log.Println(err)
		return
	}
	w.discoveryError = ""

	log.Println("Checking for new ct logs...")

	// Track all URLs that should be monitored after reconciliation.
	monitoredURLs := make(map[string]struct{})
	newCTs := 0

	for _, operator := range logList.Operators {
		// Classic logs
		for _, transparencyLog := range operator.Logs {
			url := transparencyLog.URL
			desc := transparencyLog.Description
			normURL := normalizeCtlogURL(url)

			if transparencyLog.State.LogStatus() == loglist3.RetiredLogStatus {
				log.Printf("Skipping retired CT log: %s\n", normURL)
				continue
			}

			monitoredURLs[normURL] = struct{}{}

			if w.addLogIfNew(operator.Name, desc, url, false) {
				newCTs++
			}
		}

		// Tiled logs
		for _, transparencyLog := range operator.TiledLogs {
			url := transparencyLog.MonitoringURL
			desc := transparencyLog.Description
			normURL := normalizeCtlogURL(url)

			if transparencyLog.State.LogStatus() == loglist3.RetiredLogStatus {
				log.Printf("Skipping retired CT log: %s\n", normURL)
				continue
			}

			monitoredURLs[normURL] = struct{}{}

			if w.addLogIfNew(operator.Name, desc, url, true) {
				newCTs++
			}
		}
	}

	log.Printf("New ct logs found: %d\n", newCTs)

	// Optionally stop workers for logs not in the monitoredURLs set
	if *config.AppConfig.General.DropOldLogs {
		removed := 0

		for _, ctWorker := range w.workers {
			normURL := normalizeCtlogURL(ctWorker.ctURL)
			if _, ok := monitoredURLs[normURL]; !ok {
				log.Printf("Stopping worker. CT URL not found in LogList or retired: '%s'\n", ctWorker.ctURL)
				ctWorker.stop()

				removed++
			}
		}

		log.Printf("Removed ct logs: %d\n", removed)
	}

	for key := range w.failures {
		if _, selected := monitoredURLs[key]; !selected {
			delete(w.failures, key)
		}
	}
	log.Printf("Currently monitored ct logs: %d\n", len(w.workers))
}

// addLogIfNew checks if a log is already being watched and adds it if not.
// Returns true if a new log was added, false otherwise.
func (w *Watcher) addLogIfNew(operatorName, description, url string, isTiled bool) bool {
	normURL := normalizeCtlogURL(url)
	if w.stopping.Load() || w.context.Err() != nil {
		return false
	}

	// Check if the log is already being watched
	for _, ctWorker := range w.workers {
		workerURL := normalizeCtlogURL(ctWorker.ctURL)
		if workerURL == normURL {
			return false
		}
	}

	// Log is not being watched yet, so add it
	w.wg.Add(1)

	// Normalize before publishing the worker to discovery and starting its goroutine.
	// The previous worker-side write raced with updateLogs reading ctURL.
	url = strings.TrimRight(url, "/")
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		url = "https://" + url
	}
	lastCTIndex, resumeSet := metrics.Metrics.LookupCTIndex(normURL)
	workerCtx, workerCancel := context.WithCancel(w.context)
	ctWorker := worker{
		name:         description,
		operatorName: operatorName,
		ctURL:        url,
		entryChan:    w.certChan,
		ctIndex:      lastCTIndex,
		resumeSet:    resumeSet,
		cancel:       workerCancel,
		abortCtx:     w.abortCtx,
		onFailure:    func(err error) { w.fail(normURL, err) },
		isTiled:      isTiled,
	}
	w.workers = append(w.workers, &ctWorker)

	metrics.Metrics.Init(operatorName, normURL)

	// Start a goroutine for each worker
	go func() {
		defer w.wg.Done()

		ctWorker.startDownloadingCerts(workerCtx)
		workerCancel()
		w.discardWorker(&ctWorker)
	}()

	return true
}

// discardWorker removes a worker from the watcher's list of workers.
// This needs to be done when a worker stops.
func (w *Watcher) discardWorker(worker *worker) {
	log.Println("Removing worker for CT log:", worker.ctURL)

	w.workersMu.Lock()
	defer w.workersMu.Unlock()

	for i, wo := range w.workers {
		if wo == worker {
			w.workers = append(w.workers[:i], w.workers[i+1:]...)
			return
		}
	}
}

// Stop fences worker publication and cancels only acquisition. The handler and
// consumer stay alive to settle already fetched work.
func (w *Watcher) Stop()             { w.stopping.Store(true); w.cancelFunc() }
func (w *Watcher) Abort(cause error) { w.Stop(); w.abortFunc(cause) }

// CreateIndexFile queries all selected logs into a private map before publishing.
func (w *Watcher) CreateIndexFile(ctx context.Context, path string) error {
	// Explicit initialization permits an absent output, but never discards valid
	// retired/unselected positions when refreshing an existing checkpoint.
	indexes := make(metrics.CTCertIndex)
	var previous metrics.LogMetrics
	if err := previous.LoadCTIndex(path); err == nil {
		indexes = previous.GetAllCTIndexes()
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	selected := make(map[string]struct{})
	logs, err := getAllLogs(ctx, googleLogListFetcher)
	if err != nil {
		return err
	}
	httpClient := newHTTPClient()
	defer httpClient.CloseIdleConnections()
	add := func(url string, tiled bool) error {
		key := normalizeCtlogURL(url)
		if _, ok := selected[key]; ok {
			return fmt.Errorf("conflicting selected log %q", key)
		}
		selected[key] = struct{}{}
		var size uint64
		if tiled {
			cp, err := NewStaticCTClient(url, httpClient, UserAgent, 0).FetchCheckpoint(ctx)
			if err != nil {
				return err
			}
			size = cp.Size
		} else {
			c, err := client.New(url, httpClient, jsonclient.Options{UserAgent: UserAgent})
			if err != nil {
				return err
			}
			sth, err := c.GetSTH(ctx)
			if err != nil {
				return err
			}
			size = sth.TreeSize
		}
		indexes[key] = size
		return nil
	}
	for _, op := range logs.Operators {
		for _, l := range op.Logs {
			if l.State.LogStatus() != loglist3.RetiredLogStatus {
				if err := add(l.URL, false); err != nil {
					return err
				}
			}
		}
		for _, l := range op.TiledLogs {
			if l.State.LogStatus() != loglist3.RetiredLogStatus {
				if err := add(l.MonitoringURL, true); err != nil {
					return err
				}
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return metrics.SaveIndexes(path, indexes)
}

// A worker processes a single CT log.
type worker struct {
	name         string
	operatorName string
	ctURL        string
	entryChan    chan models.Entry
	ctIndex      uint64
	resumeSet    bool
	abortCtx     context.Context
	onFailure    func(error)
	cancel       context.CancelFunc
	isTiled      bool
}

// startDownloadingCerts starts downloading certificates from the CT log. This method is blocking.
func (w *worker) startDownloadingCerts(ctx context.Context) {
	defer w.flush()

	for {
		// reload the CT index from metrics before restarting the worker
		if ctx.Err() != nil {
			return
		}
		if err := w.flush(); err != nil {
			return
		}
		if index, ok := metrics.Metrics.LookupCTIndex(normalizeCtlogURL(w.ctURL)); ok {
			w.ctIndex = index
			w.resumeSet = true
		}

		log.Printf("Starting worker for CT log: %s\n", w.ctURL)

		var workerErr error
		if w.isTiled {
			workerErr = w.runTiledWorker(ctx)
		} else {
			workerErr = w.runStandardWorker(ctx)
		}

		if workerErr != nil {
			if w.onFailure != nil && !errors.Is(workerErr, context.Canceled) {
				w.onFailure(workerErr)
			}
			switch {
			case errors.Is(workerErr, ErrFetchingSTHFailed):
				log.Printf("Worker for '%s' failed - could not fetch STH\n", w.ctURL)
				return
			case errors.Is(workerErr, ErrCreatingClient):
				log.Printf("Worker for '%s' failed - could not create client\n", w.ctURL)
				return
			case strings.Contains(workerErr.Error(), "no such host"):
				log.Printf("Worker for '%s' failed to resolve host: %s\n", w.ctURL, workerErr)
				return
			case errors.Is(workerErr, context.Canceled):
				log.Printf("Worker for '%s' canceled\n", w.ctURL)
				return
			}

			log.Printf("Worker for '%s' failed with unexpected error: %s\n", w.ctURL, workerErr)
		}

		// Check if the context was canceled
		select {
		case <-ctx.Done():
			log.Printf("Context was cancelled; Stopping worker for '%s'\n", w.ctURL)

			return
		default:
			log.Printf("Worker for '%s' sleeping for 5 seconds due to error\n", w.ctURL)
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
			log.Printf("Restarting worker for '%s'\n", w.ctURL)

			continue
		}
	}
}

func (w *worker) stop() { w.cancel() }

// A barrier is an ordered source handoff, not a consumer acknowledgement.
// Scanner/tile callbacks have returned before each restart barrier is enqueued.
func (w *worker) flush() error {
	if w.entryChan == nil {
		return nil
	}
	done := make(chan struct{})
	select {
	case w.entryChan <- models.Entry{Barrier: done}:
	case <-w.abortContext().Done():
		return context.Cause(w.abortContext())
	}
	select {
	case <-done:
		return nil
	case <-w.abortContext().Done():
		return context.Cause(w.abortContext())
	}
}
func (w *worker) abortContext() context.Context {
	if w.abortCtx == nil {
		return context.Background()
	}
	return w.abortCtx
}

var ErrPositionAhead = errors.New("saved position exceeds current CT log size")

func (w *worker) position(size uint64) error {
	if !w.resumeSet {
		w.ctIndex = size
		w.resumeSet = true
		metrics.Metrics.SetCTIndex(normalizeCtlogURL(w.ctURL), size)
		log.Printf("Starting unknown log %s at current position %d; earlier history is not requested", w.ctURL, size)
	}
	if w.ctIndex > size {
		return fmt.Errorf("%w: %s saved=%d size=%d", ErrPositionAhead, w.ctURL, w.ctIndex, size)
	}
	if w.onFailure != nil {
		w.onFailure(nil)
	}
	return nil
}

// runStandardWorker runs the worker for a single standard CT log. This method is blocking.
func (w *worker) runStandardWorker(ctx context.Context) error {
	httpClient := newHTTPClient()
	defer httpClient.CloseIdleConnections()
	jsonClient, e := client.New(w.ctURL, httpClient, jsonclient.Options{UserAgent: UserAgent})
	if e != nil {
		log.Printf("Error creating JSON client: %s\n", e)
		return ErrCreatingClient
	}

	sth, err := jsonClient.GetSTH(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrFetchingSTHFailed, err)
	}
	if err := w.position(sth.TreeSize); err != nil {
		return err
	}

	// Handle gosec G115 warning
	if w.ctIndex > math.MaxInt64 {
		log.Printf("index (%d) exceeds math.MaxInt64, skipping\n", w.ctIndex)
		return nil
	}

	certScanner := scanner.NewScanner(jsonClient, scanner.ScannerOptions{
		FetcherOptions: scanner.FetcherOptions{
			BatchSize:     256,
			ParallelFetch: 1,
			StartIndex:    int64(w.ctIndex),
			Continuous:    true,
		},
		Matcher:     scanner.MatchAll{},
		PrecertOnly: false,
		NumWorkers:  1,
		BufferSize:  config.AppConfig.General.BufferSizes.CTLog,
	})

	scanErr := certScanner.Scan(ctx, w.foundCertCallback, w.foundPrecertCallback)
	if scanErr != nil {
		return fmt.Errorf("error scanning for certificates: %w", scanErr)
	}

	log.Printf("Exiting worker %s without error!\n", w.ctURL)

	return nil
}

// runTiledWorker runs the worker for a single tiled CT log. This method is blocking.
func (w *worker) runTiledWorker(ctx context.Context) error {
	httpClient := newHTTPClient()
	defer httpClient.CloseIdleConnections()
	staticCTClient := NewStaticCTClient(w.ctURL, httpClient, UserAgent, w.ctIndex)
	checkpoint, err := staticCTClient.FetchCheckpoint(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrFetchingSTHFailed, err)
	}
	if err := w.position(checkpoint.Size); err != nil {
		return err
	}
	staticCTClient.ctIndex = w.ctIndex

	err = staticCTClient.Monitor(ctx, w.foundCertCallback, w.foundPrecertCallback)
	if err != nil {
		return fmt.Errorf("error scanning for certificates: %w", err)
	}

	return nil
}

// foundCertCallback is the callback that handles cases where new regular certs are found.
func (w *worker) foundCertCallback(rawEntry *ct.RawLogEntry) {
	if w.abortContext().Err() != nil {
		countAcquisitionAbort(context.Cause(w.abortContext()))
		return
	}
	logType := models.SourceIsRFC6962
	if w.isTiled {
		logType = models.SourceIsTiled
	}

	entry, parseErr := ParseCertstreamEntry(rawEntry, w.operatorName, w.name, w.ctURL, logType)
	if parseErr != nil {
		atomic.AddInt64(&metrics.ParserRejected, 1)
		return
	}

	entry.Data.UpdateType = "X509LogEntry"
	select {
	case w.entryChan <- entry:
	case <-w.abortContext().Done():
		countAcquisitionAbort(context.Cause(w.abortContext()))
		return
	}

	atomic.AddInt64(&metrics.ProcessedCerts, 1)
}

// foundPrecertCallback is the callback that handles cases where new precerts are found.
func (w *worker) foundPrecertCallback(rawEntry *ct.RawLogEntry) {
	if w.abortContext().Err() != nil {
		countAcquisitionAbort(context.Cause(w.abortContext()))
		return
	}
	logType := models.SourceIsRFC6962
	if w.isTiled {
		logType = models.SourceIsTiled
	}

	entry, parseErr := ParseCertstreamEntry(rawEntry, w.operatorName, w.name, w.ctURL, logType)
	if parseErr != nil {
		atomic.AddInt64(&metrics.ParserRejected, 1)
		return
	}

	entry.Data.UpdateType = "PrecertLogEntry"
	select {
	case w.entryChan <- entry:
	case <-w.abortContext().Done():
		countAcquisitionAbort(context.Cause(w.abortContext()))
		return
	}

	atomic.AddInt64(&metrics.ProcessedPrecerts, 1)
}

func countAcquisitionAbort(cause error) {
	if errors.Is(cause, event.ErrShutdownDeadline) {
		atomic.AddInt64(&metrics.AcquisitionExpired, 1)
	} else {
		atomic.AddInt64(&metrics.AcquisitionCanceled, 1)
	}
}
func (w *Watcher) handle() {
	for entry := range w.certChan {
		if entry.Barrier != nil {
			close(entry.Barrier)
			continue
		}
		if w.abortCtx.Err() != nil {
			countAcquisitionAbort(context.Cause(w.abortCtx))
			continue
		}
		handleEntry(entry, w.delivery)
	}
}
func handleEntry(entry models.Entry, delivery *event.Delivery) {
	if entry.Data.InternalEvent != nil {
		_ = delivery.Submit(*entry.Data.InternalEvent)
	}
	metrics.Metrics.Inc(entry.Data.Source.Operator, entry.Data.Source.NormalizedURL, entry.Data.CertIndex)
}
func certHandlerWithDelivery(entries chan models.Entry, delivery *event.Delivery) {
	for entry := range entries {
		if entry.Barrier != nil {
			close(entry.Barrier)
		} else {
			handleEntry(entry, delivery)
		}
	}
}

// newHTTPClient creates a new http.Client with reasonable timeouts and connection settings for interacting with CT logs.
func newHTTPClient() *http.Client {
	httpClient := http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			TLSHandshakeTimeout:   30 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			MaxIdleConnsPerHost:   10,
			DisableKeepAlives:     false,
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
			ExpectContinueTimeout: 1 * time.Second,
		},
	}

	return &httpClient
}
