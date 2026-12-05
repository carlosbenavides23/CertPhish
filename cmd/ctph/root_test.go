package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/carlosbenavides23/CertPhish/internal/collector"
	"github.com/carlosbenavides23/CertPhish/internal/collector/config"
	"github.com/carlosbenavides23/CertPhish/internal/collector/metrics"
	"github.com/carlosbenavides23/CertPhish/internal/event"
)

func TestAggregateReport(t *testing.T) {
	var output bytes.Buffer
	report(&output, collector.Snapshot{CT: metrics.Snapshot{Certificates: 2, Precertificates: 3}, Delivery: event.Stats{Accepted: 4, Delivered: 1, Saturated: 8, Canceled: 2, ConsumerErrors: 1}})
	for _, field := range []string{"ct_certificates=2", "ct_precertificates=3", "ct_processed=5", "events_accepted=4", "events_delivered=1", "rejected_saturation=8", "canceled=2", "consumer_errors=1"} {
		if !strings.Contains(output.String(), field) {
			t.Fatal("missing aggregate", field)
		}
	}
	if strings.Count(output.String(), "\n") != 1 {
		t.Fatal("report must be aggregated")
	}
}
func TestDevelopmentRunnerOfflineCancellation(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	fixture := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { cancel(); <-r.Context().Done() }))
	defer fixture.Close()
	cfg := config.Config{}
	cfg.General.DisableDefaultLogs = true
	cfg.General.AdditionalLogs = []config.LogConfig{{URL: fixture.URL, Operator: "fixture"}}
	var stderr bytes.Buffer
	if err := runDevelopment(ctx, cfg, &stderr); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr.String(), "events_delivered=") || !strings.Contains(stderr.String(), "rejected_saturation=") {
		t.Fatal("missing final report", stderr.String())
	}
}
