package collector

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/carlosbenavides23/CertPhish/internal/collector/config"
	"github.com/carlosbenavides23/CertPhish/internal/event"
)

func TestHeadlessComposition(t *testing.T) {
	// The only listener is an offline CT fixture owned by the test, not the collector.
	var requests atomic.Int64
	requested := make(chan struct{}, 1)
	logServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		select {
		case requested <- struct{}{}:
		default:
		}
		http.Error(w, "fixture unavailable", 503)
	}))
	defer logServer.Close()
	cfg := config.Config{}
	cfg.General.DisableDefaultLogs = true
	cfg.General.AdditionalLogs = []config.LogConfig{{URL: logServer.URL, Operator: "fixture"}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c, err := NewCollector(ctx, cfg, func(context.Context, event.Event) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { c.Close(); <-c.Done() }()
	if requests.Load() != 0 {
		t.Fatal("initialization performed network access")
	}
	done := make(chan error, 1)
	go func() { done <- c.Start() }()
	select {
	case <-requested:
	case <-time.After(time.Second):
		t.Fatal("fixture not contacted")
	}
	select {
	case err := <-done:
		t.Fatalf("collector ended instead of staying degraded: %v", err)
	default:
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if requests.Load() == 0 {
		t.Fatal("fixture not consulted")
	}
	if err := c.Start(); err == nil {
		t.Fatal("session restarted")
	}
	s := c.Snapshot()
	s.CT.Indexes["mutation"] = 10
	if _, ok := c.Snapshot().CT.Indexes["mutation"]; ok {
		t.Fatal("snapshot aliases shared state")
	}
}
func TestMissingConsumerAndTerminalFailure(t *testing.T) {
	if _, err := NewCollector(context.Background(), config.Config{}, nil); err == nil {
		t.Fatal("missing consumer accepted")
	}
	sentinel := errors.New("consumer failure fixture")
	c, err := NewCollector(context.Background(), config.Config{}, func(context.Context, event.Event) error { return sentinel })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { c.Close(); <-c.Done() }()
	c.delivery.Submit(event.Event{})
	select {
	case <-c.delivery.Done():
	case <-time.After(time.Second):
		t.Fatal("consumer did not finish")
	}
	if err := c.Start(); !errors.Is(err, sentinel) {
		t.Fatalf("terminal result lost: %v", err)
	}
	if c.Snapshot().Delivery.ConsumerErrors != 1 {
		t.Fatal("failure count lost")
	}
}
func TestCanceledBeforeStart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	c, err := NewCollector(ctx, config.Config{}, func(context.Context, event.Event) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { c.Close(); <-c.Done() }()
	cancel()
	if err := c.Start(); err != nil && !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestCurrentPositionIndexInitialization(t *testing.T) {
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/classic/ct/v1/get-sth":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"tree_size":123,"timestamp":1000,"sha256_root_hash":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=","tree_head_signature":"BAMAAA=="}`))
		case "/tiled/checkpoint":
			w.Write([]byte("fixture\n234\nAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer fixture.Close()
	cfg := config.Config{}
	cfg.General.DisableDefaultLogs = true
	cfg.General.AdditionalLogs = []config.LogConfig{{URL: fixture.URL + "/classic", Operator: "fixture"}}
	cfg.General.AdditionalTiledLogs = []config.LogConfig{{URL: fixture.URL + "/tiled", Operator: "fixture"}}
	if !cfg.General.Valid() {
		t.Fatal("invalid fixture configuration")
	}
	path := filepath.Join(t.TempDir(), "current-index.json")
	if err := os.WriteFile(path, []byte(`{"retired.example/log":9}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := NewRawCertstream(cfg).CreateIndexFile(context.Background(), path); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var indexes map[string]uint64
	if err := json.Unmarshal(data, &indexes); err != nil {
		t.Fatal(err)
	}
	base := strings.TrimPrefix(fixture.URL, "http://")
	if indexes[base+"/classic"] != 123 || indexes[base+"/tiled"] != 234 || indexes["retired.example/log"] != 9 {
		t.Fatalf("current positions lost: %s", data)
	}
}

func TestCreateIndexDoesNotPublishPartialOrCanceledState(t *testing.T) {
	for _, mode := range []string{"classic failure", "tiled failure", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			entered := make(chan struct{})
			fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if mode == "cancel" {
					close(entered)
					<-r.Context().Done()
					return
				}
				if mode == "classic failure" || r.URL.Path == "/tiled/checkpoint" {
					http.Error(w, "fixture failure", 503)
					return
				}
				w.Write([]byte(`{"tree_size":123,"timestamp":1000,"sha256_root_hash":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=","tree_head_signature":"BAMAAA=="}`))
			}))
			defer fixture.Close()
			cfg := config.Config{}
			cfg.General.DisableDefaultLogs = true
			cfg.General.AdditionalLogs = []config.LogConfig{{URL: fixture.URL + "/classic", Operator: "fixture"}}
			cfg.General.AdditionalTiledLogs = []config.LogConfig{{URL: fixture.URL + "/tiled", Operator: "fixture"}}
			path := filepath.Join(t.TempDir(), "index.json")
			original := []byte(`{"old.example/log":9}`)
			os.WriteFile(path, original, 0600)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- NewRawCertstream(cfg).CreateIndexFile(ctx, path) }()
			if mode == "cancel" {
				select {
				case <-entered:
					cancel()
				case <-time.After(time.Second):
					t.Fatal("initializer not started")
				}
			}
			if err := <-done; err == nil {
				t.Fatal("partial initialization succeeded")
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != string(original) {
				t.Fatal("old checkpoint replaced on failure", err)
			}
		})
	}
}
