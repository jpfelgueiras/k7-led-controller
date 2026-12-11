// Package config loads and validates the process configuration shared by the
// controller runtime and its deployment health check.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"
)

const (
	DefaultTimezone        = "Europe/Lisbon"
	DefaultLampHost        = "192.168.4.1"
	DefaultLampPort        = 8266
	DefaultHTTPPort        = 8080
	DefaultDataDir         = "/data"
	DefaultLogLevel        = "info"
	DefaultConnectTimeout  = 500 * time.Millisecond
	DefaultResponseTimeout = 5 * time.Second
	MaxNetworkTimeout      = time.Minute
)

// Config contains validated process settings. HTTPHost is required to avoid
// unintentionally binding the web service to every host interface.
type Config struct {
	Timezone                 string
	LampHost                 string
	LampPort                 uint16
	LampBindIP               net.IP
	ConnectTimeout           time.Duration
	ResponseTimeout          time.Duration
	HTTPHost                 net.IP
	HTTPPort                 uint16
	DataDir                  string
	DataDirAllowForeignOwner bool
	LogLevel                 slog.Level
}

// Load reads the supported environment variables and applies documented defaults.
func Load() (Config, error) {
	return Parse(os.LookupEnv)
}

// Parse is split from Load to make environment validation deterministic in tests.
func Parse(lookup func(string) (string, bool)) (Config, error) {
	var cfg Config
	var err error

	cfg.Timezone = value(lookup, "TZ", DefaultTimezone)
	if _, err = time.LoadLocation(cfg.Timezone); err != nil {
		return Config{}, fmt.Errorf("TZ must be a valid IANA timezone: %w", err)
	}

	cfg.LampHost = value(lookup, "K7_HOST", DefaultLampHost)
	lampIP := net.ParseIP(cfg.LampHost)
	if lampIP == nil || lampIP.IsUnspecified() || lampIP.IsMulticast() || lampIP.Equal(net.IPv4bcast) {
		return Config{}, fmt.Errorf("K7_HOST must be a specific unicast IP address, got %q", cfg.LampHost)
	}
	cfg.LampPort, err = port(lookup, "K7_PORT", DefaultLampPort)
	if err != nil {
		return Config{}, err
	}
	if bind := strings.TrimSpace(get(lookup, "K7_BIND_IP")); bind != "" {
		cfg.LampBindIP = net.ParseIP(bind)
		if cfg.LampBindIP == nil || cfg.LampBindIP.IsUnspecified() || cfg.LampBindIP.IsMulticast() || cfg.LampBindIP.Equal(net.IPv4bcast) {
			return Config{}, fmt.Errorf("K7_BIND_IP must be a unicast IP address, got %q", bind)
		}
	}
	cfg.ConnectTimeout, err = duration(lookup, "K7_CONNECT_TIMEOUT", DefaultConnectTimeout)
	if err != nil {
		return Config{}, err
	}
	cfg.ResponseTimeout, err = duration(lookup, "K7_RESPONSE_TIMEOUT", DefaultResponseTimeout)
	if err != nil {
		return Config{}, err
	}

	httpHost := strings.TrimSpace(get(lookup, "HTTP_HOST"))
	if httpHost == "" {
		return Config{}, fmt.Errorf("HTTP_HOST is required; set it to the host LAN address to expose the web UI")
	}
	cfg.HTTPHost = net.ParseIP(httpHost)
	if cfg.HTTPHost == nil || cfg.HTTPHost.IsUnspecified() || cfg.HTTPHost.IsMulticast() || cfg.HTTPHost.Equal(net.IPv4bcast) {
		return Config{}, fmt.Errorf("HTTP_HOST must be a specific unicast IP address, got %q", httpHost)
	}
	cfg.HTTPPort, err = port(lookup, "HTTP_PORT", DefaultHTTPPort)
	if err != nil {
		return Config{}, err
	}
	cfg.DataDir = value(lookup, "DATA_DIR", DefaultDataDir)
	if !filepath.IsAbs(cfg.DataDir) {
		return Config{}, fmt.Errorf("DATA_DIR must be an absolute path, got %q", cfg.DataDir)
	}
	if raw := strings.TrimSpace(get(lookup, "DATA_DIR_ALLOW_FOREIGN_OWNER")); raw != "" {
		switch strings.ToLower(raw) {
		case "true":
			cfg.DataDirAllowForeignOwner = true
		case "false":
			cfg.DataDirAllowForeignOwner = false
		default:
			return Config{}, fmt.Errorf("DATA_DIR_ALLOW_FOREIGN_OWNER must be true or false")
		}
	}
	cfg.LogLevel, err = parseLogLevel(lookup)
	if err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func parseLogLevel(lookup func(string) (string, bool)) (slog.Level, error) {
	level := strings.ToLower(value(lookup, "LOG_LEVEL", DefaultLogLevel))
	switch level {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("LOG_LEVEL must be debug, info, warn, or error; got %q", level)
	}
}

func value(lookup func(string) (string, bool), name, fallback string) string {
	if raw := strings.TrimSpace(get(lookup, name)); raw != "" {
		return raw
	}
	return fallback
}

func get(lookup func(string) (string, bool), name string) string {
	value, _ := lookup(name)
	return value
}

func port(lookup func(string) (string, bool), name string, fallback int) (uint16, error) {
	raw := get(lookup, name)
	if strings.TrimSpace(raw) == "" {
		return uint16(fallback), nil
	}
	parsed, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || parsed < 1 || parsed > 65535 {
		return 0, fmt.Errorf("%s must be an integer from 1 to 65535", name)
	}
	return uint16(parsed), nil
}

func duration(lookup func(string) (string, bool), name string, fallback time.Duration) (time.Duration, error) {
	raw := get(lookup, name)
	if strings.TrimSpace(raw) == "" {
		return fallback, nil
	}
	parsed, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil || parsed <= 0 || parsed > MaxNetworkTimeout {
		return 0, fmt.Errorf("%s must be a duration greater than 0 and no more than %s", name, MaxNetworkTimeout)
	}
	return parsed, nil
}

// PrepareDataDir creates the persistent directory with restrictive defaults
// and validates its owner, path and durability without changing existing data.
func (c Config) PrepareDataDir() error {
	if !filepath.IsAbs(c.DataDir) || filepath.Clean(c.DataDir) != c.DataDir {
		return fmt.Errorf("DATA_DIR must be an absolute, clean path")
	}
	if err := rejectDataDirSymlink(c.DataDir); err != nil {
		return err
	}
	if err := os.MkdirAll(c.DataDir, 0o750); err != nil {
		return fmt.Errorf("create DATA_DIR %q: %w", c.DataDir, err)
	}
	if err := rejectDataDirSymlink(c.DataDir); err != nil {
		return err
	}
	info, err := os.Lstat(c.DataDir)
	if err != nil {
		return fmt.Errorf("inspect DATA_DIR %q: %w", c.DataDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("DATA_DIR %q is not a directory", c.DataDir)
	}
	if info.Mode().Perm()&0o022 != 0 {
		return fmt.Errorf("DATA_DIR %q must not be group- or other-writable (mode %04o)", c.DataDir, info.Mode().Perm())
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("cannot verify DATA_DIR owner on this platform")
	}
	if uint32(stat.Uid) != uint32(os.Geteuid()) && !c.DataDirAllowForeignOwner {
		return fmt.Errorf("DATA_DIR %q is owned by uid %d; expected effective uid %d (set DATA_DIR_ALLOW_FOREIGN_OWNER=true to override owner mismatch only)", c.DataDir, stat.Uid, os.Geteuid())
	}
	probe, err := os.CreateTemp(c.DataDir, ".k7-write-check-*")
	if err != nil {
		return fmt.Errorf("DATA_DIR %q must be writable by the controller user: %w", c.DataDir, err)
	}
	name := probe.Name()
	if _, err := probe.Write([]byte{0}); err != nil {
		_ = probe.Close()
		_ = os.Remove(name)
		return fmt.Errorf("write DATA_DIR %q probe: %w", c.DataDir, err)
	}
	if err := probe.Sync(); err != nil {
		_ = probe.Close()
		_ = os.Remove(name)
		return fmt.Errorf("sync DATA_DIR %q probe: %w", c.DataDir, err)
	}
	if err := probe.Close(); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("close DATA_DIR permission check: %w", err)
	}
	if err := syncDirectory(c.DataDir); err != nil {
		_ = os.Remove(name)
		return fmt.Errorf("DATA_DIR %q does not provide required directory durability: %w", c.DataDir, err)
	}
	if err := os.Remove(name); err != nil {
		return fmt.Errorf("remove DATA_DIR permission check: %w", err)
	}
	if err := syncDirectory(c.DataDir); err != nil {
		return fmt.Errorf("sync DATA_DIR after write check: %w", err)
	}
	return nil
}

func rejectDataDirSymlink(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect DATA_DIR %q: %w", path, err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("DATA_DIR %q must not be a symlink", path)
	}
	return nil
}

func syncDirectory(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// HTTPAddress returns the exact address to which the web server must bind.
func (c Config) HTTPAddress() string {
	return net.JoinHostPort(c.HTTPHost.String(), strconv.Itoa(int(c.HTTPPort)))
}
