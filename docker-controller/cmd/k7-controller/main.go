package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/api"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/app"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/automation"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/config"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/persistence"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/transport"
)

var version = "dev"
var revision = "unknown"

const (
	serverReadHeaderTimeout = 5 * time.Second
	serverReadTimeout       = 15 * time.Second
	serverWriteTimeout      = 15 * time.Second
	serverIdleTimeout       = 60 * time.Second
	serverMaxHeaderBytes    = 1 << 20
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	versionFlag := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *versionFlag {
		fmt.Printf("version=%s revision=%s\n", version, revision)
		return
	}
	if err := run(); err != nil {
		slog.Error("controller stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	signalCtx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	if err := cfg.PrepareDataDir(); err != nil {
		return fmt.Errorf("prepare persistent data directory: %w", err)
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	logDataDirectoryPolicy(logger, cfg)

	bindIP := ""
	if cfg.LampBindIP != nil {
		bindIP = cfg.LampBindIP.String()
	}
	lamp, err := transport.New(transport.Config{
		Host: cfg.LampHost, Port: int(cfg.LampPort), SourceIP: bindIP,
		ConnectTimeout: cfg.ConnectTimeout, ReadTimeout: cfg.ResponseTimeout,
		WriteTimeout: 2 * time.Second, RetryAttempts: 2, RetryBackoff: 100 * time.Millisecond,
	})
	if err != nil {
		return fmt.Errorf("configure lamp transport: %w", err)
	}
	assets, err := loadAssets()
	if err != nil {
		return err
	}
	var tlsConfig *tls.Config
	if cfg.SecurityMode == contracts.SecurityStandalone {
		certificate, err := tls.LoadX509KeyPair(cfg.TLSCertFile, cfg.TLSKeyFile)
		if err != nil {
			return fmt.Errorf("load standalone TLS certificate/key pair: %w", err)
		}
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{certificate}}
	}
	store := persistence.NewFileStore(filepath.Join(cfg.DataDir, "controller.json"))
	authStore := persistence.NewAuthStateStore(filepath.Join(cfg.DataDir, "auth.json"))
	clock := systemClock{}
	application, err := app.New(context.Background(), cfg, app.Options{
		Lamp: lamp, Engine: automation.New(), Store: store, Version: version,
		Assets: assets, Logger: logger, Clock: clock, ClockStatus: clock,
	})
	if err != nil {
		return fmt.Errorf("initialize application: %w", err)
	}
	bootstrapPassword, err := bootstrapPasswordIfMissing(authStore, cfg.AdminPasswordFile)
	if err != nil {
		return fmt.Errorf("load administrator bootstrap secret: %w", err)
	}
	handler, err := application.HandlerWithSecurity(api.SecurityOptions{
		Mode: cfg.SecurityMode, TLSActive: cfg.SecurityMode != contracts.SecurityInsecureDevelopment,
		ListenHost: cfg.HTTPHost, TrustedProxyCIDRs: cfg.TrustedProxyCIDRs,
		BootstrapPassword: bootstrapPassword, AuthStateStore: authStore,
	})
	bootstrapPassword = ""
	if err != nil {
		return fmt.Errorf("initialize API security: %w", err)
	}

	listener, err := net.Listen("tcp", cfg.HTTPAddress())
	if err != nil {
		return fmt.Errorf("bind HTTP server to %s: %w", cfg.HTTPAddress(), err)
	}
	if err := application.Start(); err != nil {
		_ = listener.Close()
		return fmt.Errorf("start application: %w", err)
	}

	server := &http.Server{
		Addr: cfg.HTTPAddress(), Handler: handler,
		ReadHeaderTimeout: serverReadHeaderTimeout,
		ReadTimeout:       serverReadTimeout,
		WriteTimeout:      serverWriteTimeout,
		IdleTimeout:       serverIdleTimeout,
		MaxHeaderBytes:    serverMaxHeaderBytes,
	}
	if tlsConfig != nil {
		server.TLSConfig = tlsConfig
		listener = tls.NewListener(listener, tlsConfig)
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()
	logger.Info("HTTP server listening", "address", cfg.HTTPAddress(), "version", version, "revision", revision, "security_mode", cfg.SecurityMode)
	if cfg.SecurityMode == contracts.SecurityInsecureDevelopment {
		fmt.Fprintln(os.Stderr, "WARNING: INSECURE DEVELOPMENT MODE: loopback-only HTTP is active; application authentication remains enabled")
	}

	select {
	case <-signalCtx.Done():
		logger.Info("shutdown signal received")
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			application.BeginShutdown()
			stopCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			httpErr := server.Shutdown(stopCtx)
			if httpErr != nil {
				_ = server.Close()
			}
			appErr := application.Stop(stopCtx)
			return errors.Join(fmt.Errorf("HTTP server: %w", err), httpErr, appErr)
		}
	}

	application.BeginShutdown()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	httpErr := server.Shutdown(shutdownCtx)
	if httpErr != nil {
		_ = server.Close()
	}
	appErr := application.Stop(shutdownCtx)
	return errors.Join(appErr, httpErr)
}

func logDataDirectoryPolicy(logger *slog.Logger, cfg config.Config) {
	if cfg.DataDirAllowForeignOwner {
		logger.Warn("DATA_DIR foreign-owner override enabled; only ownership mismatch is ignored; path, permission, writability, and durability checks remain enforced")
	}
}

func healthcheck() int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	scheme := "http"
	client := http.DefaultClient
	if cfg.SecurityMode == contracts.SecurityStandalone {
		scheme = "https"
		transport, transportErr := healthcheckTransport(cfg.TLSCertFile, cfg.HTTPHost.String())
		if transportErr != nil {
			fmt.Fprintln(os.Stderr, transportErr)
			return 1
		}
		client = &http.Client{Transport: transport}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, scheme+"://"+cfg.HTTPAddress()+"/health/live", nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if cfg.SecurityMode == contracts.SecurityTrustedProxy {
		req.Header.Set("X-Forwarded-Proto", "https")
	}
	response, err := client.Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return 1
	}
	var payload struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil || payload.Status != "live" {
		return 1
	}
	return 0
}

func healthcheckTransport(certFile, serverName string) (*http.Transport, error) {
	pem, err := os.ReadFile(certFile)
	if err != nil {
		return nil, fmt.Errorf("read TLS certificate for local health check: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, errors.New("TLS_CERT_FILE contains no certificate usable by the local health check")
	}
	return &http.Transport{TLSClientConfig: &tls.Config{
		MinVersion: tls.VersionTLS12,
		RootCAs:    roots,
		ServerName: serverName,
	}}, nil
}

func bootstrapPasswordIfMissing(store *persistence.AuthStateStore, path string) (string, error) {
	_, err := store.LoadAuthState(context.Background())
	if err == nil {
		return "", nil
	}
	if !persistence.IsMissing(err) {
		return "", errors.New("existing administrator authentication state is invalid or unavailable")
	}
	if path == "" {
		return "", nil
	}
	file, err := os.Open(path)
	if err != nil {
		return "", errors.New("ADMIN_PASSWORD_FILE is not readable")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("ADMIN_PASSWORD_FILE must be a regular file")
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", errors.New("ADMIN_PASSWORD_FILE must not grant group or other permissions (use mode 0400 or 0600)")
	}
	contents, err := io.ReadAll(io.LimitReader(file, 1026))
	if err != nil {
		return "", errors.New("read ADMIN_PASSWORD_FILE")
	}
	if len(contents) > 1025 {
		return "", errors.New("ADMIN_PASSWORD_FILE exceeds the 1024-byte administrator secret limit")
	}
	contents = trimOneLineEnding(contents)
	if len(contents) == 0 || len(contents) > 1024 {
		return "", errors.New("ADMIN_PASSWORD_FILE must contain a 1 to 1024-byte administrator secret")
	}
	return string(contents), nil
}

func trimOneLineEnding(contents []byte) []byte {
	if len(contents) > 0 && contents[len(contents)-1] == '\n' {
		contents = contents[:len(contents)-1]
		if len(contents) > 0 && contents[len(contents)-1] == '\r' {
			contents = contents[:len(contents)-1]
		}
	}
	return contents
}

func loadAssets() (app.Assets, error) {
	ui, err := directoryFS("/usr/share/k7-controller/shared-ui", filepath.Join("build", "ui"), filepath.Join("..", "shared-ui"))
	if err != nil {
		return app.Assets{}, fmt.Errorf("load shared UI assets: %w", err)
	}
	presets, err := assetBytes("/usr/share/k7-controller/presets.json", filepath.Join("..", "pc-bridge", "internal", "bridge", "presets.json"))
	if err != nil {
		return app.Assets{}, fmt.Errorf("load built-in presets: %w", err)
	}
	community, err := assetBytes("/usr/share/k7-controller/community-presets/index.json", filepath.Join("..", "community-presets", "index.json"))
	if err != nil {
		return app.Assets{}, fmt.Errorf("load local community presets: %w", err)
	}
	return app.Assets{UI: ui, Presets: presets, Community: community}, nil
}

func directoryFS(candidates ...string) (fs.FS, error) {
	for _, candidate := range candidates {
		if _, err := os.Stat(filepath.Join(candidate, "index.html")); err == nil {
			return os.DirFS(candidate), nil
		}
	}
	return nil, fmt.Errorf("index.html not found in %v", candidates)
}

func assetBytes(candidates ...string) ([]byte, error) {
	for _, candidate := range candidates {
		if b, err := os.ReadFile(candidate); err == nil {
			return b, nil
		}
	}
	return nil, fmt.Errorf("asset not found in %v", candidates)
}
