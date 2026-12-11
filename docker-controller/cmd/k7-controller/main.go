package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/app"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/automation"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/config"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/persistence"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/transport"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	versionFlag := flag.Bool("version", false, "print version and exit")
	flag.Parse()
	if *versionFlag {
		fmt.Println(version)
		return
	}
	if err := run(); err != nil {
		slog.Error("controller stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}
	if err := cfg.PrepareDataDir(); err != nil {
		return fmt.Errorf("prepare persistent data directory: %w", err)
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))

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
	store := persistence.NewFileStore(filepath.Join(cfg.DataDir, "controller.json"))
	application, err := app.New(context.Background(), cfg, app.Options{
		Lamp: lamp, Engine: automation.New(), Store: store, Version: version,
		Assets: assets, Logger: logger,
	})
	if err != nil {
		return fmt.Errorf("initialize application: %w", err)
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
		Addr: cfg.HTTPAddress(), Handler: application.Handler(),
		ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 60 * time.Second,
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- server.Serve(listener) }()
	logger.Info("HTTP server listening", "address", cfg.HTTPAddress(), "version", version)

	signalCtx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stopSignals()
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

func healthcheck() int {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+cfg.HTTPAddress()+"/health/live", nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	response, err := http.DefaultClient.Do(req)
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

func loadAssets() (app.Assets, error) {
	ui, err := directoryFS("/usr/share/k7-controller/shared-ui", filepath.Join("..", "shared-ui"))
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
