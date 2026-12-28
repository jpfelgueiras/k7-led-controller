// Package api serves the canonical shared UI and its HTTP contract.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"strings"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
)

var (
	ErrUnavailable = errors.New("dependency unavailable")
	ErrNotFound    = errors.New("resource not found")
	ErrInvalid     = errors.New("invalid request")
)

// Services is the API-owned boundary for use cases. Implementations can be
// supplied by app integration without exposing transport or storage packages.
// Results are JSON-compatible values matching the upstream endpoint schemas.
type Services interface {
	Get(context.Context, string) (any, error)
	Update(context.Context, string, map[string]json.RawMessage) (any, error)
	Command(context.Context, string, map[string]json.RawMessage) (any, error)
	Capabilities(context.Context) (map[string]bool, error)
	Presets(context.Context) (any, error)
}

type Options struct {
	Services Services
	Health   contracts.HealthProvider
	Version  string
	Security *SecurityOptions
	// Assets is the canonical shared-ui directory (index.html, mobile.html,
	// vendor/ and favicon.png). It is supplied by the executable because Go's
	// embed patterns cannot cross the module boundary to ../../shared-ui.
	Assets fs.FS
}

type Server struct {
	services    Services
	health      contracts.HealthProvider
	version     string
	assets      fs.FS
	mux         http.Handler
	security    *securityManager
	securityErr error
	activeAPI   chan struct{}
}

func New(options Options) http.Handler {
	handler, err := NewWithError(options)
	if err == nil {
		return handler
	}
	return newUnavailableServer(options, err)
}

// NewWithError builds a handler only when authentication state and the selected
// transport security mode are valid. New remains available for compatibility,
// but fails closed when this constructor returns an error.
func NewWithError(options Options) (http.Handler, error) {
	if options.Security == nil {
		return nil, errors.New("API security configuration is required")
	}
	security, err := newSecurityManager(*options.Security)
	if err != nil {
		return nil, err
	}
	s := &Server{
		services:  options.Services,
		health:    options.Health,
		version:   options.Version,
		assets:    options.Assets,
		security:  security,
		activeAPI: make(chan struct{}, maxConcurrentAPIHandlers),
	}
	s.mux = s.routesHandler()
	return s, nil
}

func newUnavailableServer(options Options, err error) http.Handler {
	s := &Server{
		services:    options.Services,
		health:      options.Health,
		version:     options.Version,
		assets:      options.Assets,
		securityErr: err,
		activeAPI:   make(chan struct{}, maxConcurrentAPIHandlers),
	}
	s.mux = s.routesHandler()
	return s
}

func (s *Server) routesHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.root)
	mux.HandleFunc("/static/", s.static)
	mux.HandleFunc("/health/live", s.healthLive)
	mux.HandleFunc("/health/ready", s.healthReady)
	mux.HandleFunc("/auth/login", s.login)
	mux.HandleFunc("/auth/csrf", s.csrf)
	mux.HandleFunc("/auth/logout", s.logout)
	mux.HandleFunc("/auth/password", s.security.changePassword)
	mux.HandleFunc("/api/controller/status", s.controllerStatus)
	paths := make(map[string]struct{})
	for _, route := range routes {
		if _, ok := paths[route.path]; ok {
			continue
		}
		paths[route.path] = struct{}{}
		path := route.path
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) { s.dispatchRoute(w, r, path) })
	}
	mux.HandleFunc("/api/profiles/", s.profile)
	return mux
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	s.security.login(w, r)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s.security != nil && s.security.mode == contracts.SecurityStandalone && r.TLS == nil {
		writeError(w, http.StatusForbidden, "Standalone mode requires HTTPS")
		return
	}
	if s.security != nil && s.security.mode == contracts.SecurityInsecureDevelopment {
		peer, err := requestPeerIP(r)
		if err != nil || !peer.IsLoopback() {
			writeError(w, http.StatusForbidden, "Insecure-development mode is loopback-only")
			return
		}
	}
	if s.security != nil && s.security.mode == contracts.SecurityTrustedProxy && isHealthProbe(r.URL.Path) {
		peer, err := requestPeerIP(r)
		if err != nil || (!peer.IsLoopback() && s.security.checkRequestPeer(r) != nil) {
			writeError(w, http.StatusForbidden, "Health probes require the local host or trusted HTTPS proxy")
			return
		}
	}
	if isProtectedPath(r.URL.Path) {
		w.Header().Set("Cache-Control", "no-store")
		select {
		case s.activeAPI <- struct{}{}:
			defer func() { <-s.activeAPI }()
		default:
			w.Header().Set("Retry-After", "1")
			writeError(w, http.StatusServiceUnavailable, "API busy")
			return
		}
		if s.security == nil {
			writeError(w, http.StatusServiceUnavailable, "API security unavailable")
			return
		}
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxRequestBodyBytes)
		}
		if r.ContentLength > maxRequestBodyBytes {
			writeError(w, http.StatusRequestEntityTooLarge, "Request body too large")
			return
		}
		if err := s.security.checkRequestPeer(r); err != nil {
			writeError(w, http.StatusForbidden, "Forbidden")
			return
		}
		if r.URL.Path == "/auth/login" {
			s.mux.ServeHTTP(w, r)
			return
		}
		claims, err := s.security.authenticateRequest(r)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "Authentication required")
			return
		}
		if isMutationMethod(r.Method) {
			if err := s.security.validateOrigin(r); err != nil {
				writeError(w, http.StatusForbidden, "Origin rejected")
				return
			}
			csrfValues := r.Header.Values(csrfHeaderName)
			if len(csrfValues) != 1 || !constantStringEqual(csrfValues[0], claims.CSRF) || claims.CSRF == "" {
				writeError(w, http.StatusForbidden, "CSRF validation failed")
				return
			}
			if requiresJSONContentType(r.URL.Path, r.Method) && !hasJSONContentType(r) {
				writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
				return
			}
		}
	}
	s.mux.ServeHTTP(w, r)
}

func (s *Server) dispatchRoute(w http.ResponseWriter, r *http.Request, path string) {
	var allowed []string
	for _, spec := range routes {
		if spec.path != path {
			continue
		}
		allowed = append(allowed, spec.method)
		if spec.method == r.Method {
			s.route(w, r, spec)
			return
		}
	}
	methodNotAllowed(w, strings.Join(allowed, ", "))
}

type routeSpec struct {
	path, method, operation, resource string
	body                              bodyPolicy
}

type bodyPolicy uint8

const (
	noBody bodyPolicy = iota
	optionalBody
	requiredBody
)

// Route methods and response shapes follow shared-ui and ApiServer.cpp.
var routes = []routeSpec{
	{path: "/api/version", method: http.MethodGet, operation: "version"},
	{path: "/api/capabilities", method: http.MethodGet, operation: "capabilities"},
	{path: "/api/devices", method: http.MethodGet, operation: "devices"},
	{path: "/api/config", method: http.MethodGet, operation: "get", resource: "config"},
	{path: "/api/config", method: http.MethodPost, operation: "update", resource: "config", body: requiredBody},
	{path: "/api/state", method: http.MethodGet, operation: "get", resource: "state"},
	{path: "/api/lamp/schedule", method: http.MethodGet, operation: "command", resource: "lamp.schedule.read"},
	{path: "/api/lamp/schedule", method: http.MethodPost, operation: "command", resource: "lamp.schedule.write", body: requiredBody},
	{path: "/api/lamp/schedule/import", method: http.MethodPost, operation: "command", resource: "lamp.schedule.import", body: requiredBody},
	{path: "/api/lamp/restore-native", method: http.MethodPost, operation: "command", resource: "lamp.restore.native", body: requiredBody},
	{path: "/api/lamp/read", method: http.MethodGet, operation: "command", resource: "lamp.read"},
	{path: "/api/master", method: http.MethodGet, operation: "get", resource: "master"},
	{path: "/api/master", method: http.MethodPost, operation: "update", resource: "master", body: requiredBody},
	{path: "/api/preview", method: http.MethodPost, operation: "command", resource: "preview", body: requiredBody},
	{path: "/api/preview/cancel", method: http.MethodPost, operation: "command", resource: "preview.cancel", body: requiredBody},
	{path: "/api/hand", method: http.MethodPost, operation: "command", resource: "hand", body: requiredBody},
	{path: "/api/push", method: http.MethodPost, operation: "command", resource: "push", body: requiredBody},
	{path: "/api/time", method: http.MethodPost, operation: "command", resource: "time", body: requiredBody},
	{path: "/api/presets", method: http.MethodGet, operation: "presets"},
	{path: "/api/community-presets", method: http.MethodGet, operation: "get", resource: "community-presets"},
	{path: "/api/profiles", method: http.MethodGet, operation: "get", resource: "profiles"},
	{path: "/api/profiles", method: http.MethodPost, operation: "command", resource: "profiles.save", body: requiredBody},
	{path: "/api/backup", method: http.MethodGet, operation: "get", resource: "backup"},
	{path: "/api/backup", method: http.MethodPost, operation: "command", resource: "backup.restore", body: requiredBody},
	{path: "/api/ramp/status", method: http.MethodGet, operation: "get", resource: "ramp"},
	{path: "/api/ramp/start", method: http.MethodPost, operation: "command", resource: "ramp.start", body: optionalBody},
	{path: "/api/ramp/stop", method: http.MethodPost, operation: "command", resource: "ramp.stop"},
	{path: "/api/ramp/tick", method: http.MethodPost, operation: "command", resource: "ramp.tick"},
	{path: "/api/feed/status", method: http.MethodGet, operation: "get", resource: "feed"},
	{path: "/api/feed/start", method: http.MethodPost, operation: "command", resource: "feed.start", body: optionalBody},
	{path: "/api/feed/stop", method: http.MethodPost, operation: "command", resource: "feed.stop"},
	{path: "/api/maintenance/status", method: http.MethodGet, operation: "get", resource: "maintenance"},
	{path: "/api/maintenance/start", method: http.MethodPost, operation: "command", resource: "maintenance.start", body: optionalBody},
	{path: "/api/maintenance/stop", method: http.MethodPost, operation: "command", resource: "maintenance.stop"},
	{path: "/api/siesta/status", method: http.MethodGet, operation: "get", resource: "siesta"},
	{path: "/api/siesta/schedule", method: http.MethodPost, operation: "update", resource: "siesta", body: requiredBody},
	{path: "/api/acclimation/status", method: http.MethodGet, operation: "get", resource: "acclimation"},
	{path: "/api/acclimation/config", method: http.MethodPost, operation: "update", resource: "acclimation", body: requiredBody},
	{path: "/api/schedule/forecast", method: http.MethodGet, operation: "get", resource: "schedule.forecast"},
	{path: "/api/reef/status", method: http.MethodGet, operation: "get", resource: "reef"},
	{path: "/api/reef/forecast", method: http.MethodGet, operation: "get", resource: "reef.forecast"},
	{path: "/api/reef/preview", method: http.MethodPost, operation: "update", resource: "reef.preview", body: requiredBody},
	{path: "/api/reef/config", method: http.MethodPost, operation: "update", resource: "reef", body: requiredBody},
	{path: "/api/seasonal/status", method: http.MethodGet, operation: "get", resource: "seasonal"},
	{path: "/api/seasonal/config", method: http.MethodPost, operation: "update", resource: "seasonal", body: requiredBody},
	{path: "/api/lunar/calendar", method: http.MethodGet, operation: "get", resource: "lunar.calendar"},
	{path: "/api/lunar/status", method: http.MethodGet, operation: "get", resource: "lunar"},
	{path: "/api/lunar/start", method: http.MethodPost, operation: "command", resource: "lunar.start"},
	{path: "/api/lunar/stop", method: http.MethodPost, operation: "command", resource: "lunar.stop"},
	{path: "/api/lunar/schedule", method: http.MethodPost, operation: "update", resource: "lunar", body: requiredBody},
	{path: "/api/warnings/status", method: http.MethodGet, operation: "get", resource: "warnings"},
	{path: "/api/output/status", method: http.MethodGet, operation: "get", resource: "output"},
	{path: "/api/wifi/signal", method: http.MethodGet, operation: "unavailable"},
}

func (s *Server) healthLive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if s.health == nil {
		version := s.version
		if version == "" {
			version = "dev"
		}
		writeJSON(w, http.StatusServiceUnavailable, contracts.LivenessResponse{
			Status: "not_live", Version: version, UptimeSeconds: 0,
		})
		return
	}
	response := s.health.Liveness()
	status := http.StatusServiceUnavailable
	if validLivenessSnapshot(response) {
		status = http.StatusOK
	} else {
		response.Status = "not_live"
		if response.UptimeSeconds < 0 {
			response.UptimeSeconds = 0
		}
	}
	if response.Version == "" {
		response.Version = s.version
		if response.Version == "" {
			response.Version = "dev"
		}
	}
	writeJSON(w, status, response)
}

func (s *Server) healthReady(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if s.health == nil {
		writeJSON(w, http.StatusServiceUnavailable, contracts.ReadinessResponse{
			Status: "not_ready",
			Checks: contracts.ReadinessChecks{Configuration: "failed", Persistence: "failed", Automation: "failed"},
		})
		return
	}
	response := s.health.Readiness()
	response.Checks.Configuration = normalizeReadinessCheck(response.Checks.Configuration)
	response.Checks.Persistence = normalizeReadinessCheck(response.Checks.Persistence)
	response.Checks.Automation = normalizeReadinessCheck(response.Checks.Automation)
	allReady := response.Checks.Configuration == "ready" &&
		response.Checks.Persistence == "ready" && response.Checks.Automation == "ready"
	status := http.StatusServiceUnavailable
	if response.Status == "ready" && allReady {
		status = http.StatusOK
	} else {
		response.Status = "not_ready"
	}
	writeJSON(w, status, response)
}

func (s *Server) controllerStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if s.health == nil {
		writeError(w, http.StatusServiceUnavailable, "Runtime status unavailable")
		return
	}
	if !validLivenessSnapshot(s.health.Liveness()) {
		writeError(w, http.StatusServiceUnavailable, "Controller is not live")
		return
	}
	status := s.health.ControllerStatus()
	if !validControllerStatus(status) {
		writeError(w, http.StatusServiceUnavailable, "Runtime status unavailable")
		return
	}
	// Current protocol implementations discard control response bytes. Do not
	// expose an acknowledgement or known output until the protocol proves one.
	status.Lamp.Acknowledgements = false
	status.Output.LastAcknowledged = nil
	status.Output.LastAcknowledgedAt = nil
	status.Output.Unknown = true
	status.Security = s.security.status()
	writeJSON(w, http.StatusOK, status)
}

func validLivenessSnapshot(snapshot contracts.LivenessResponse) bool {
	return snapshot.Status == "live" && snapshot.UptimeSeconds >= 0
}

func validControllerStatus(status contracts.ControllerStatus) bool {
	if status.Uptime < 0 {
		return false
	}

	switch status.Lamp.Connection {
	case contracts.ConnectionUnknown, contracts.ConnectionDisconnected, contracts.ConnectionConnected:
	default:
		return false
	}
	if status.Lamp.Connection == contracts.ConnectionUnknown &&
		(status.Lamp.LastAttemptAt != nil || status.Lamp.LastExchangeAt != nil || status.Lamp.LastCommand != "" || status.Lamp.LastError != "" || status.Output.LastAttempted != nil || status.Output.LastAttemptAt != nil) {
		return false
	}

	if err := status.Output.Desired.Validate(); err != nil {
		return false
	}
	if status.Output.LastAttempted != nil {
		if err := status.Output.LastAttempted.Validate(); err != nil {
			return false
		}
	}
	if (status.Output.LastAttempted == nil) != (status.Output.LastAttemptAt == nil) {
		return false
	}
	if status.Output.LastAcknowledged != nil {
		if err := status.Output.LastAcknowledged.Validate(); err != nil {
			return false
		}
	}

	// This protocol has no verified acknowledgement semantics. ACK fields or a
	// supposedly known output contradict the approved status contract.
	if status.Lamp.Acknowledgements || status.Output.LastAcknowledged != nil ||
		status.Output.LastAcknowledgedAt != nil || !status.Output.Unknown {
		return false
	}
	return true
}

func normalizeReadinessCheck(value string) string {
	switch value {
	case "starting", "ready", "failed":
		return value
	default:
		return "failed"
	}
}

func (s *Server) route(w http.ResponseWriter, r *http.Request, spec routeSpec) {
	if r.URL.Path != spec.path {
		http.NotFound(w, r)
		return
	}
	if r.Method != spec.method {
		methodNotAllowed(w, spec.method)
		return
	}
	if spec.operation == "version" {
		version := s.version
		if version == "" {
			version = "dev"
		}
		writeJSON(w, http.StatusOK, map[string]string{"platform": "docker_controller", "transport": "direct_lamp", "firmware": version, "target": "Docker", "git": "unknown"})
		return
	}
	if spec.operation == "unavailable" {
		writeError(w, http.StatusServiceUnavailable, "Wi-Fi signal telemetry is unavailable")
		return
	}
	if spec.operation == "devices" {
		writeJSON(w, http.StatusOK, deviceCatalog())
		return
	}
	if spec.operation == "capabilities" {
		caps, err := s.services.Capabilities(r.Context())
		if err != nil {
			s.fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"platform": "docker_controller", "transport": "direct_lamp", "capabilities": caps})
		return
	}
	if spec.operation == "presets" {
		value, err := s.services.Presets(r.Context())
		if err != nil {
			s.fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, value)
		return
	}
	body, err := decodeBody(r, spec.body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "Request body too large")
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if spec.body != noBody {
		if err := validatePayload(spec.resource, body); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	var result any
	switch spec.operation {
	case "get":
		result, err = s.services.Get(r.Context(), spec.resource)
	case "update":
		result, err = s.services.Update(r.Context(), spec.resource, body)
	case "command":
		result, err = s.services.Command(r.Context(), spec.resource, body)
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	if spec.resource == "backup" {
		w.Header().Set("Content-Disposition", `attachment; filename="k7controller-backup.json"`)
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, "/api/profiles/") {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodDelete {
		methodNotAllowed(w, http.MethodDelete)
		return
	}
	name, err := url.PathUnescape(strings.TrimPrefix(r.URL.EscapedPath(), "/api/profiles/"))
	if err != nil || strings.TrimSpace(name) == "" || strings.Contains(name, "/") {
		writeError(w, http.StatusBadRequest, "Profile name required")
		return
	}
	if err := s.servicesCommand(r.Context(), "profiles.delete", map[string]json.RawMessage{"name": mustJSON(name)}); err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) servicesCommand(ctx context.Context, action string, body map[string]json.RawMessage) error {
	_, err := s.services.Command(ctx, action, body)
	return err
}

func (s *Server) root(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	view := r.URL.Query().Get("view")
	ua := r.UserAgent()
	mobile := view == "mobile" || (view != "desktop" && (strings.Contains(ua, "Mobile") || strings.Contains(ua, "Android") || strings.Contains(ua, "iPhone") || strings.Contains(ua, "iPad")))
	name := "index.html"
	if mobile {
		name = "mobile.html"
	}
	s.serveAsset(w, name, "text/html; charset=utf-8")
}

func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/static/")
	if name == "" {
		name = "index.html"
	}
	if strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	content := "application/octet-stream"
	switch {
	case strings.HasSuffix(name, ".html"):
		content = "text/html; charset=utf-8"
	case strings.HasSuffix(name, ".css"):
		content = "text/css; charset=utf-8"
	case strings.HasSuffix(name, ".js"):
		content = "text/javascript; charset=utf-8"
	case strings.HasSuffix(name, ".png"):
		content = "image/png"
	}
	s.serveAsset(w, name, content)
}

func (s *Server) serveAsset(w http.ResponseWriter, name, contentType string) {
	if s.assets == nil {
		http.Error(w, "UI assets unavailable", http.StatusServiceUnavailable)
		return
	}
	f, err := s.assets.Open(name)
	if err != nil {
		http.NotFound(w, nil)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", contentType)
	if strings.HasPrefix(name, "vendor/") || strings.HasSuffix(name, ".png") {
		w.Header().Set("Cache-Control", "public, max-age=3600")
	} else {
		w.Header().Set("Cache-Control", "no-cache")
	}
	if _, err := io.Copy(w, f); err != nil {
		return
	}
}

func deviceCatalog() map[string]any {
	return map[string]any{
		"k7mini": map[string]any{"label": "K7 Mini", "channels": []string{"white", "royal_blue", "blue"}},
		"k7pro":  map[string]any{"label": "K7 Pro", "channels": []string{"white", "royal_blue", "green", "uv", "cyan", "red"}},
	}
}

func decodeBody(r *http.Request, policy bodyPolicy) (map[string]json.RawMessage, error) {
	if policy == noBody {
		return map[string]json.RawMessage{}, nil
	}
	if r.Body == nil || r.ContentLength == 0 {
		if policy == optionalBody {
			return map[string]json.RawMessage{}, nil
		}
		return nil, fmt.Errorf("Bad JSON")
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, (1<<20)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > 1<<20 {
		return nil, &http.MaxBytesError{Limit: 1 << 20}
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	var body map[string]json.RawMessage
	if err := dec.Decode(&body); err != nil || body == nil {
		return nil, fmt.Errorf("Bad JSON")
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("Bad JSON")
	}
	return body, nil
}

func validatePayload(resource string, body map[string]json.RawMessage) error {
	require := func(key string) (json.RawMessage, error) {
		v, ok := body[key]
		if !ok {
			return nil, fmt.Errorf("%s required", key)
		}
		return v, nil
	}
	var n int
	switch resource {
	case "master":
		v, e := require("value")
		if e != nil {
			return e
		}
		if json.Unmarshal(v, &n) != nil || n < 0 || n > 200 {
			return fmt.Errorf("value must be between 0 and 200")
		}
	case "preview", "hand":
		v, e := require("channels")
		if e != nil {
			return e
		}
		var a []int
		if json.Unmarshal(v, &a) != nil || len(a) != 6 {
			return fmt.Errorf("channels must contain six values")
		}
		for _, x := range a {
			if x < 0 || x > 100 {
				return fmt.Errorf("channel values must be between 0 and 100")
			}
		}
	case "push":
		for _, key := range []string{"schedule", "manual"} {
			v, e := require(key)
			if e != nil {
				return e
			}
			if key == "manual" {
				var a []int
				if json.Unmarshal(v, &a) != nil || len(a) != 6 {
					return fmt.Errorf("manual must contain six values")
				}
				for _, x := range a {
					if x < 0 || x > 100 {
						return fmt.Errorf("manual channel values must be between 0 and 100")
					}
				}
			} else {
				var a [][]int
				if json.Unmarshal(v, &a) != nil || len(a) != 24 {
					return fmt.Errorf("schedule must contain 24 rows")
				}
				for hour, row := range a {
					if len(row) != 8 {
						return fmt.Errorf("schedule rows must contain eight values")
					}
					if row[0] != hour || row[1] < 0 || row[1] > 59 {
						return fmt.Errorf("schedule row headers must match their hour and a valid minute")
					}
					for i, x := range row[2:] {
						if x < 0 || x > 100 {
							return fmt.Errorf("schedule channel %d out of range", i)
						}
					}
				}
			}
		}
	case "time":
		v, e := require("timestamp")
		if e != nil {
			return e
		}
		var timestamp int64
		if json.Unmarshal(v, &timestamp) != nil || timestamp <= 0 {
			return fmt.Errorf("timestamp must be a positive millisecond value")
		}
	case "ramp.start":
		v, e := require("consent")
		if e != nil {
			return e
		}
		var b bool
		if json.Unmarshal(v, &b) != nil || !b {
			return fmt.Errorf("Smooth Ramp requires explicit consent")
		}
	case "profiles.save":
		v, e := require("name")
		if e != nil {
			return e
		}
		var name string
		if json.Unmarshal(v, &name) != nil || strings.TrimSpace(name) == "" {
			return fmt.Errorf("Name required")
		}
	case "backup.restore":
		v, e := require("kind")
		if e != nil {
			return e
		}
		var kind string
		_ = json.Unmarshal(v, &kind)
		var schema int
		_ = json.Unmarshal(body["schema"], &schema)
		if (kind != "k7controller_backup" && kind != "k7_pc_bridge_backup") || schema != 1 {
			return fmt.Errorf("Unsupported backup format")
		}
	case "feed.start", "maintenance.start":
		for _, key := range []string{"duration", "intensity"} {
			if v, ok := body[key]; ok {
				if json.Unmarshal(v, &n) != nil {
					return fmt.Errorf("%s must be an integer", key)
				}
				max := 100
				min := 1
				if key == "duration" {
					max = 60
					if resource == "maintenance.start" {
						max = 180
					}
				}
				if n < min || n > max {
					return fmt.Errorf("%s must be between %d and %d", key, min, max)
				}
			}
		}
	}
	return nil
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid request")
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "Not found")
	case errors.Is(err, ErrUnavailable):
		writeError(w, http.StatusServiceUnavailable, "Service unavailable")
	default:
		writeError(w, http.StatusInternalServerError, "Internal server error")
	}
}
func methodNotAllowed(w http.ResponseWriter, allowed string) {
	w.Header().Set("Allow", allowed)
	writeError(w, http.StatusMethodNotAllowed, "Method not allowed")
}
func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}
func mustJSON(v any) json.RawMessage { b, _ := json.Marshal(v); return b }
