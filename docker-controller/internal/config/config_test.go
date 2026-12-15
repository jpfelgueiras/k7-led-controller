package config

import (
	"log/slog"
	"os"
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

func withTestTLSFiles(t *testing.T, values map[string]string) map[string]string {
	t.Helper()
	if values == nil {
		values = make(map[string]string)
	}
	cert := filepath.Join(t.TempDir(), "tls.crt")
	key := filepath.Join(filepath.Dir(cert), "tls.key")
	if err := os.WriteFile(cert, []byte("test certificate"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key, []byte("test private key"), 0o600); err != nil {
		t.Fatal(err)
	}
	values["TLS_CERT_FILE"] = cert
	values["TLS_KEY_FILE"] = key
	return values
}

func TestParseDefaultsAndHTTPBind(t *testing.T) {
	values := withTestTLSFiles(t, map[string]string{"HTTP_HOST": "192.168.1.10"})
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
	values := withTestTLSFiles(t, map[string]string{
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
	})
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
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, "state")
	cfg := Config{DataDir: dir}
	if err := cfg.PrepareDataDir(); err != nil {
		t.Fatal(err)
	}
	if err := cfg.PrepareDataDir(); err != nil {
		t.Fatalf("second PrepareDataDir() call failed: %v", err)
	}
}

func TestPrepareDataDirRejectsUnsafeModeAndSymlink(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []os.FileMode{0o770, 0o757} {
		unsafe := filepath.Join(base, mode.String())
		if err := os.Mkdir(unsafe, mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(unsafe, mode); err != nil {
			t.Fatal(err)
		}
		if err := (Config{DataDir: unsafe}).PrepareDataDir(); err == nil {
			t.Fatalf("DATA_DIR mode %04o was accepted", mode.Perm())
		}
	}
	target := filepath.Join(base, "target")
	if err := os.Mkdir(target, 0o750); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(base, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := (Config{DataDir: link}).PrepareDataDir(); err == nil {
		t.Fatal("symlink DATA_DIR was accepted")
	}
}

func TestPrepareDataDirOwnerAndOverridePolicy(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, "owned")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	cfg := Config{DataDir: dir}
	if err := cfg.PrepareDataDir(); err != nil {
		t.Fatalf("correct owner rejected: %v", err)
	}
	if os.Geteuid() != 0 {
		t.Skip("foreign-owner chown coverage requires root")
	}
	if err := os.Chown(dir, 65534, 65534); err != nil {
		t.Skipf("cannot create foreign-owned test directory: %v", err)
	}
	if err := cfg.PrepareDataDir(); err == nil {
		t.Fatal("foreign owner was accepted without override")
	}
	cfg.DataDirAllowForeignOwner = true
	if err := cfg.PrepareDataDir(); err != nil {
		t.Fatalf("owner override did not permit writable foreign owner: %v", err)
	}
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := cfg.PrepareDataDir(); err == nil {
		t.Fatal("owner override bypassed unsafe mode validation")
	}
}

func TestPrepareDataDirRejectsUnwritableExistingDirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write through mode bits; use an unprivileged Linux filesystem test")
	}
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, "readonly")
	if err := os.Mkdir(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	if err := (Config{DataDir: dir}).PrepareDataDir(); err == nil {
		t.Fatal("read-only directory was accepted")
	}
}

func TestParseDataDirForeignOwnerOverrideIsStrictBoolean(t *testing.T) {
	for _, value := range []string{"yes", "1", "1x"} {
		values := withTestTLSFiles(t, map[string]string{"HTTP_HOST": "192.168.1.10", "DATA_DIR_ALLOW_FOREIGN_OWNER": value})
		if _, err := Parse(lookup(values)); err == nil {
			t.Fatalf("invalid override %q was accepted", value)
		}
	}
	values := withTestTLSFiles(t, map[string]string{"HTTP_HOST": "192.168.1.10", "DATA_DIR_ALLOW_FOREIGN_OWNER": "true"})
	cfg, err := Parse(lookup(values))
	if err != nil || !cfg.DataDirAllowForeignOwner {
		t.Fatalf("valid override parse = %+v, %v", cfg, err)
	}
}
