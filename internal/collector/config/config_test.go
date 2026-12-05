package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfigFile(t *testing.T, yaml string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(yaml), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
func TestAcquisitionDefaultsAndEnvironment(t *testing.T) {
	path := writeConfigFile(t, "general: {}")
	cfg, err := ReadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.General.BufferSizes.CTLog != 1000 || cfg.General.DisableDefaultLogs || !*cfg.General.DropOldLogs || cfg.General.Recovery.Enabled || cfg.General.Recovery.CTIndexFile != "./ct_index.json" {
		t.Fatalf("defaults: %+v", cfg)
	}
	t.Setenv("CERTSTREAM_GENERAL_BUFFER_SIZES_CTLOG", "2048")
	cfg, err = ReadConfig(path)
	if err != nil || cfg.General.BufferSizes.CTLog != 2048 || AppConfig.General.BufferSizes.CTLog != 2048 {
		t.Fatal("environment/global configuration lost", err)
	}
}
func TestAcquisitionOptions(t *testing.T) {
	cfg, err := ReadConfig(writeConfigFile(t, `general:
  disable_default_logs: true
  additional_logs:
    - url: https://ct.example/classic
      operator: Example
    - url: not-a-url
  additional_tiled_logs:
    - url: https://ct.example/tiled
      operator: Example
  excluded_logs:
    - operator: " Example "
    - url: https://ct.example/blocked
    - url: invalid
  buffer_sizes:
    ctlog: 2000
  drop_old_logs: false
  recovery:
    enabled: true
    ct_index_file: /tmp/fixture-index.json
`))
	if err != nil {
		t.Fatal(err)
	}
	g := cfg.General
	if !g.DisableDefaultLogs || len(g.AdditionalLogs) != 1 || len(g.AdditionalTiledLogs) != 1 || len(g.ExcludedLogs) != 2 || g.ExcludedLogs[0].Operator != "Example" || g.BufferSizes.CTLog != 2000 || *g.DropOldLogs || !g.Recovery.Enabled || g.Recovery.CTIndexFile != "/tmp/fixture-index.json" {
		t.Fatalf("options changed: %+v", g)
	}
}
func TestObsoleteOptions(t *testing.T) {
	cases := []string{"webserver: null", "webserver: {}", "webserver:\n  listen_port: 8080", "prometheus:\n  enabled: false", "stream_processing: []", "general:\n  buffer_sizes:\n    websocket: 300", "general:\n  buffer_sizes:\n    dispatcher: 10000", "general:\n  buffer_sizes:\n    broadcastmanager: 10000"}
	for _, yaml := range cases {
		t.Run(yaml, func(t *testing.T) {
			_, err := ReadConfig(writeConfigFile(t, yaml))
			if err == nil || !strings.Contains(err.Error(), "obsolete") {
				t.Fatalf("obsolete input accepted: %q err=%v", yaml, err)
			}
		})
	}
	for _, key := range []string{"CERTSTREAM_WEBSERVER_LISTEN_PORT", "CERTSTREAM_PROMETHEUS_ENABLED", "CERTSTREAM_STREAM_PROCESSING", "CERTSTREAM_GENERAL_BUFFER_SIZES_DISPATCHER", "CERTSTREAM_GENERAL_BUFFER_SIZES_WEBSOCKET", "CERTSTREAM_GENERAL_BUFFER_SIZES_BROADCASTMANAGER"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, "false")
			_, err := ReadConfig(writeConfigFile(t, "general: {}"))
			if err == nil || !strings.Contains(err.Error(), key) {
				t.Fatal("obsolete environment accepted", err)
			}
		})
	}
}
func TestUnknownKeysAndInvalidYAML(t *testing.T) {
	if _, err := ReadConfig(writeConfigFile(t, "unrelated_future_key: true")); err != nil {
		t.Fatal("new unknown-key policy", err)
	}
	if _, err := ReadConfig(writeConfigFile(t, "general: [")); err == nil {
		t.Fatal("invalid YAML accepted")
	}
}
func TestExampleConfiguration(t *testing.T) {
	if _, err := ReadConfig("../../../config/config.sample.yaml"); err != nil {
		t.Fatal(err)
	}
}
