package config

import (
	"log/slog"
	"path/filepath"
	"testing"
	"time"
)

func lookup(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}

func TestParseDefaultsAndHTTPBind(t *testing.T) {
	values := map[string]string{"HTTP_HOST": "192.168.1.10"}
	cfg, err := Parse(lookup(values))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Timezone != DefaultTimezone || cfg.LampHost != DefaultLampHost || cfg.LampPort != DefaultLampPort {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.HTTPPort != DefaultHTTPPort || cfg.DataDir != DefaultDataDir || cfg.LogLevel != slog.LevelInfo {
		t.Fatalf("unexpected runtime defaults: %+v", cfg)
	}
	if DefaultResponseTimeout != 5*time.Second || cfg.ConnectTimeout != DefaultConnectTimeout || cfg.ResponseTimeout != DefaultResponseTimeout {
		t.Fatalf("unexpected timeouts: %+v", cfg)
	}
	if got, want := cfg.HTTPAddress(), "192.168.1.10:8080"; got != want {
		t.Fatalf("HTTPAddress() = %q, want %q", got, want)
	}
}

func TestParseConfiguredValues(t *testing.T) {
	values := map[string]string{
		"TZ":                  "UTC",
		"K7_HOST":             "192.168.4.20",
		"K7_PORT":             "9000",
		"K7_BIND_IP":          "192.168.4.2",
		"K7_CONNECT_TIMEOUT":  "2s",
		"K7_RESPONSE_TIMEOUT": "750ms",
		"HTTP_HOST":           "192.168.1.20",
		"HTTP_PORT":           "8088",
		"DATA_DIR":            "/var/lib/k7-controller",
		"LOG_LEVEL":           "DEBUG",
	}
	cfg, err := Parse(lookup(values))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Timezone != "UTC" || cfg.LampHost != "192.168.4.20" || cfg.LampPort != 9000 {
		t.Fatalf("configured lamp settings not applied: %+v", cfg)
	}
	if cfg.LampBindIP.String() != "192.168.4.2" || cfg.ConnectTimeout != 2*time.Second || cfg.ResponseTimeout != 750*time.Millisecond {
		t.Fatalf("configured transport settings not applied: %+v", cfg)
	}
	if cfg.HTTPHost.String() != "192.168.1.20" || cfg.HTTPPort != 8088 || cfg.DataDir != values["DATA_DIR"] || cfg.LogLevel != slog.LevelDebug {
		t.Fatalf("configured runtime settings not applied: %+v", cfg)
	}
}

func TestParseRejectsInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name   string
		values map[string]string
	}{
		{name: "missing HTTP host", values: map[string]string{}},
		{name: "bad timezone", values: map[string]string{"HTTP_HOST": "192.168.1.10", "TZ": "Not/AZone"}},
		{name: "bad lamp IP", values: map[string]string{"HTTP_HOST": "192.168.1.10", "K7_HOST": "http://lamp"}},
		{name: "unspecified lamp IP", values: map[string]string{"HTTP_HOST": "192.168.1.10", "K7_HOST": "0.0.0.0"}},
		{name: "multicast lamp IP", values: map[string]string{"HTTP_HOST": "192.168.1.10", "K7_HOST": "224.0.0.1"}},
		{name: "broadcast lamp IP", values: map[string]string{"HTTP_HOST": "192.168.1.10", "K7_HOST": "255.255.255.255"}},
		{name: "bad lamp port", values: map[string]string{"HTTP_HOST": "192.168.1.10", "K7_PORT": "65536"}},
		{name: "bad bind IP", values: map[string]string{"HTTP_HOST": "192.168.1.10", "K7_BIND_IP": "0.0.0.0"}},
		{name: "zero timeout", values: map[string]string{"HTTP_HOST": "192.168.1.10", "K7_CONNECT_TIMEOUT": "0s"}},
		{name: "bad HTTP host", values: map[string]string{"HTTP_HOST": "0.0.0.0"}},
		{name: "broadcast HTTP host", values: map[string]string{"HTTP_HOST": "255.255.255.255"}},
		{name: "bad HTTP port", values: map[string]string{"HTTP_HOST": "192.168.1.10", "HTTP_PORT": "0"}},
		{name: "relative data dir", values: map[string]string{"HTTP_HOST": "192.168.1.10", "DATA_DIR": "data"}},
		{name: "bad log level", values: map[string]string{"HTTP_HOST": "192.168.1.10", "LOG_LEVEL": "trace"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := Parse(lookup(test.values)); err == nil {
				t.Fatal("Parse() succeeded, want validation error")
			}
		})
	}
}

func TestPrepareDataDirCreatesWritableDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	cfg := Config{DataDir: dir}
	if err := cfg.PrepareDataDir(); err != nil {
		t.Fatal(err)
	}
	if err := cfg.PrepareDataDir(); err != nil {
		t.Fatalf("second PrepareDataDir() call failed: %v", err)
	}
}
