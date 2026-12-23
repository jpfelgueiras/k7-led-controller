package api

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
)

func securityOptions(mode contracts.SecurityMode, store contracts.AuthStateStore) SecurityOptions {
	options := SecurityOptions{Mode: mode, AuthStateStore: store}
	switch mode {
	case contracts.SecurityStandalone:
		options.TLSActive = true
	case contracts.SecurityTrustedProxy:
		options.TLSActive = true
		options.TrustedProxyCIDRs = []string{"127.0.0.1/32"}
	case contracts.SecurityInsecureDevelopment:
		options.ListenHost = net.ParseIP("127.0.0.1")
	}
	return options
}

func newSecurityTestServer(t *testing.T, mode contracts.SecurityMode, store contracts.AuthStateStore, services Services, health contracts.HealthProvider) *Server {
	t.Helper()
	if store == nil {
		store = newMemoryAuthStore(t)
	}
	handler, err := NewWithError(Options{
		Services: services, Health: health, Version: "test",
		Security: ptrSecurityOptions(securityOptions(mode, store)),
	})
	if err != nil {
		t.Fatalf("NewWithError: %v", err)
	}
	return handler.(*Server)
}

func ptrSecurityOptions(options SecurityOptions) *SecurityOptions { return &options }

func requestFor(server *Server, method, path string, body []byte, authenticated bool) *http.Request {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if len(body) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	req.RemoteAddr = "127.0.0.1:12345"
	switch server.security.mode {
	case contracts.SecurityStandalone:
		req.Host = "controller.example:8443"
		req.TLS = &tls.ConnectionState{}
		req.Header.Set("Origin", "https://controller.example:8443")
	case contracts.SecurityTrustedProxy:
		req.Host = "controller.internal:8080"
		req.Header.Set("X-Forwarded-Proto", "https")
		req.Header.Set("X-Forwarded-Host", "aquarium.example")
		req.Header.Set("X-Forwarded-For", "198.51.100.10")
		req.Header.Set("Origin", "https://aquarium.example")
	case contracts.SecurityInsecureDevelopment:
		req.Host = "127.0.0.1:8080"
		req.Header.Set("Origin", "http://127.0.0.1:8080")
	}
	if authenticated {
		token, claims, err := server.security.newSession(time.Now().Add(sessionDuration))
		if err != nil {
			panic(err)
		}
		req.AddCookie(&http.Cookie{Name: server.security.cookieName(), Value: token})
		if isMutationMethod(method) {
			req.Header.Set(csrfHeaderName, claims.CSRF)
		}
	}
	if requiresJSONContentType(path, method) && len(body) != 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	return req
}

func performRequest(server *Server, request *http.Request) *httptest.ResponseRecorder {
	response := httptest.NewRecorder()
	server.ServeHTTP(response, request)
	return response
}

func TestPBKDF2SHA256MatchesKnownVector(t *testing.T) {
	got := pbkdf2SHA256([]byte("password"), []byte("salt"), 1, 32)
	if hex.EncodeToString(got) != "120fb6cffcf8b32c43e7225256c4f837a86548c92ccc35480805987cb70be17b" {
		t.Fatalf("PBKDF2-SHA256 vector mismatch: %x", got)
	}
}

func TestNewFailsClosedWithoutSecurityConfiguration(t *testing.T) {
	health := &fakeHealth{liveness: contracts.LivenessResponse{Status: "live", Version: "test"}}
	if _, err := NewWithError(Options{Health: health}); err == nil {
		t.Fatal("NewWithError accepted missing security configuration")
	}
	handler := New(Options{Health: health})
	for _, path := range []string{"/api/version", "/api/controller/status"} {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusServiceUnavailable {
			t.Errorf("unconfigured %s status=%d, want 503", path, response.Code)
		}
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health/live", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("health liveness unavailable without API security config: %d", response.Code)
	}
}

func TestSecurityModesFailClosedOnInvalidTransportAndBindSettings(t *testing.T) {
	store := newMemoryAuthStore(t)
	cases := []struct {
		name    string
		options SecurityOptions
	}{
		{"standalone without TLS", SecurityOptions{Mode: contracts.SecurityStandalone, AuthStateStore: store}},
		{"trusted proxy without TLS", SecurityOptions{Mode: contracts.SecurityTrustedProxy, TrustedProxyCIDRs: []string{"127.0.0.1/32"}, AuthStateStore: store}},
		{"trusted proxy without CIDRs", SecurityOptions{Mode: contracts.SecurityTrustedProxy, TLSActive: true, AuthStateStore: store}},
		{"invalid proxy CIDR", SecurityOptions{Mode: contracts.SecurityTrustedProxy, TLSActive: true, TrustedProxyCIDRs: []string{"not-cidr"}, AuthStateStore: store}},
		{"development wildcard", SecurityOptions{Mode: contracts.SecurityInsecureDevelopment, ListenHost: net.ParseIP("0.0.0.0"), AuthStateStore: store}},
		{"development unspecified", SecurityOptions{Mode: contracts.SecurityInsecureDevelopment, ListenHost: net.IPv4zero, AuthStateStore: store}},
		{"development TLS", SecurityOptions{Mode: contracts.SecurityInsecureDevelopment, TLSActive: true, ListenHost: net.ParseIP("127.0.0.1"), AuthStateStore: store}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := newSecurityManager(tc.options); err == nil {
				t.Fatal("invalid security options accepted")
			}
		})
	}
}

func TestHealthProbesUnauthenticatedInEveryConfiguredMode(t *testing.T) {
	for _, mode := range []contracts.SecurityMode{contracts.SecurityStandalone, contracts.SecurityTrustedProxy, contracts.SecurityInsecureDevelopment} {
		t.Run(string(mode), func(t *testing.T) {
			health := &fakeHealth{
				liveness:  contracts.LivenessResponse{Status: "live", Version: "test"},
				readiness: contracts.ReadinessResponse{Status: "ready", Checks: contracts.ReadinessChecks{Configuration: "ready", Persistence: "ready", Automation: "ready"}},
				status:    contracts.ControllerStatus{Version: "test", Automation: contracts.AutomationStatus{Running: true}},
			}
			server := newSecurityTestServer(t, mode, nil, &fakeServices{}, health)
			for _, path := range []string{"/health/live", "/health/ready"} {
				response := performRequest(server, requestFor(server, http.MethodGet, path, nil, false))
				if response.Code != http.StatusOK {
					t.Errorf("unauthenticated %s status=%d", path, response.Code)
				}
			}
			response := performRequest(server, requestFor(server, http.MethodGet, "/api/controller/status", nil, false))
			if response.Code != http.StatusUnauthorized {
				t.Errorf("controller status must remain authenticated: %d", response.Code)
			}
		})
	}
}

func TestTrustedProxyHealthProbeAllowsLocalHostAndConfiguredHTTPSProxyOnly(t *testing.T) {
	health := &fakeHealth{liveness: contracts.LivenessResponse{Status: "live", Version: "test"}}
	server := newSecurityTestServer(t, contracts.SecurityTrustedProxy, nil, &fakeServices{}, health)
	local := requestFor(server, http.MethodGet, "/health/live", nil, false)
	if response := performRequest(server, local); response.Code != http.StatusOK {
		t.Fatalf("local liveness probe status=%d", response.Code)
	}
	untrusted := requestFor(server, http.MethodGet, "/health/live", nil, false)
	untrusted.RemoteAddr = "192.0.2.99:4567"
	if response := performRequest(server, untrusted); response.Code != http.StatusForbidden {
		t.Fatalf("untrusted direct liveness probe status=%d", response.Code)
	}
}

func TestInsecureDevelopmentRejectsNonLoopbackPeerIncludingHealth(t *testing.T) {
	server := newSecurityTestServer(t, contracts.SecurityInsecureDevelopment, nil, &fakeServices{}, nil)
	for _, path := range []string{"/health/live", "/api/version", "/auth/csrf"} {
		req := requestFor(server, http.MethodGet, path, nil, true)
		req.RemoteAddr = "192.0.2.25:9000"
		response := performRequest(server, req)
		if response.Code != http.StatusForbidden {
			t.Errorf("non-loopback %s status=%d, want 403", path, response.Code)
		}
	}
}

func validMutationBody(path string) []byte {
	switch path {
	case "/api/lamp/restore-native":
		return []byte(validBody("lamp.restore.native"))
	case "/api/lamp/schedule/import", "/api/lamp/schedule":
		return []byte(validBody("lamp.schedule.write"))
	case "/api/master":
		return []byte(`{"value":50}`)
	case "/api/preview", "/api/hand":
		return []byte(`{"channels":[10,20,30,40,50,60]}`)
	case "/api/preview/cancel":
		return []byte(`{"generation":1}`)
	case "/api/push":
		rows := make([][]int, 24)
		for hour := range rows {
			rows[hour] = []int{hour, 0, 0, 0, 0, 0, 0, 0}
		}
		body, _ := json.Marshal(map[string]any{"schedule": rows, "manual": []int{0, 0, 0, 0, 0, 0}})
		return body
	case "/api/time":
		return []byte(`{"timestamp":1}`)
	case "/api/profiles":
		return []byte(`{"name":"reef"}`)
	case "/api/backup":
		return []byte(`{"kind":"k7_pc_bridge_backup","schema":1}`)
	case "/api/ramp/start":
		return []byte(`{"consent":true}`)
	case "/api/feed/start", "/api/maintenance/start":
		return []byte(`{}`)
	case "/api/reef/config", "/api/reef/preview", "/api/config", "/api/siesta/schedule", "/api/acclimation/config", "/api/seasonal/config", "/api/lunar/schedule":
		return []byte(`{}`)
	default:
		return nil
	}
}

func TestEveryMutationRouteRequiresSessionAndAcceptsAuthorizedMutation(t *testing.T) {
	services := &fakeServices{capabilities: map[string]bool{}}
	server := newSecurityTestServer(t, contracts.SecurityStandalone, nil, services, nil)
	paths := make([]struct{ method, path string }, 0)
	for _, route := range routes {
		if isMutationMethod(route.method) {
			paths = append(paths, struct{ method, path string }{route.method, route.path})
		}
	}
	paths = append(paths, struct{ method, path string }{http.MethodDelete, "/api/profiles/reef"})
	for _, item := range paths {
		t.Run(item.method+" "+item.path, func(t *testing.T) {
			body := validMutationBody(item.path)
			unauthorized := requestFor(server, item.method, item.path, body, false)
			response := performRequest(server, unauthorized)
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("unauthenticated mutation status=%d body=%s", response.Code, response.Body.String())
			}
			authorized := requestFor(server, item.method, item.path, body, true)
			response = performRequest(server, authorized)
			if response.Code < 200 || response.Code >= 300 {
				t.Fatalf("authorized mutation status=%d body=%s", response.Code, response.Body.String())
			}
		})
	}
}

func TestOriginCSRFContentTypeAndSessionCookieRules(t *testing.T) {
	server := newSecurityTestServer(t, contracts.SecurityStandalone, nil, &fakeServices{}, nil)
	validRequest := func() *http.Request {
		return requestFor(server, http.MethodPost, "/api/master", []byte(`{"value":50}`), true)
	}
	cases := []struct {
		name   string
		mutate func(*http.Request)
		want   int
	}{
		{"valid", func(*http.Request) {}, http.StatusOK},
		{"missing origin", func(r *http.Request) { r.Header.Del("Origin") }, http.StatusForbidden},
		{"foreign origin", func(r *http.Request) { r.Header.Set("Origin", "https://attacker.example") }, http.StatusForbidden},
		{"duplicate origin", func(r *http.Request) { r.Header.Add("Origin", "https://attacker.example") }, http.StatusForbidden},
		{"missing csrf", func(r *http.Request) { r.Header.Del(csrfHeaderName) }, http.StatusForbidden},
		{"forged csrf", func(r *http.Request) { r.Header.Set(csrfHeaderName, "forged") }, http.StatusForbidden},
		{"duplicate csrf", func(r *http.Request) { r.Header.Add(csrfHeaderName, "forged") }, http.StatusForbidden},
		{"wrong content type", func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }, http.StatusUnsupportedMediaType},
		{"multiple session cookies", func(r *http.Request) { r.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "attacker"}) }, http.StatusUnauthorized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := validRequest()
			tc.mutate(req)
			response := performRequest(server, req)
			if response.Code != tc.want {
				t.Fatalf("status=%d body=%s want %d", response.Code, response.Body.String(), tc.want)
			}
		})
	}
	get := requestFor(server, http.MethodGet, "/api/version", nil, false)
	if response := performRequest(server, get); response.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated read status=%d, want 401", response.Code)
	}
}

func TestLoginBootstrapUsesPBKDFVerifierAndSessionsRotateAndRevoke(t *testing.T) {
	store := newMissingMemoryAuthStore()
	options := securityOptions(contracts.SecurityStandalone, store)
	options.BootstrapPassword = testPassword
	handler, err := NewWithError(Options{Services: &fakeServices{}, Security: &options})
	if err != nil {
		t.Fatalf("bootstrap security: %v", err)
	}
	server := handler.(*Server)
	state := store.snapshot()
	if state.SchemaVersion != authSchemaVersion || len(state.SessionKey) != 32 || !validPasswordHash(state.PasswordHash) || strings.Contains(state.PasswordHash, testPassword) {
		t.Fatalf("invalid or unsafe persisted auth state: %#v", state)
	}
	parts := strings.Split(state.PasswordHash, "$")
	if len(parts) != 5 || parts[1] != "pbkdf2-sha256" || parts[2] != "600000" {
		t.Fatalf("unexpected verifier format: %q", state.PasswordHash)
	}

	login := func(password string) (*httptest.ResponseRecorder, *http.Cookie) {
		body, _ := json.Marshal(map[string]string{"password": password})
		req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
		req.RemoteAddr = "192.0.2.8:1234"
		req.Host = "controller.example:8443"
		req.TLS = &tls.ConnectionState{}
		req.Header.Set("Origin", "https://controller.example:8443")
		req.Header.Set("Content-Type", "application/json")
		response := performRequest(server, req)
		var cookie *http.Cookie
		for _, candidate := range response.Result().Cookies() {
			if candidate.Name == sessionCookieName {
				cookie = candidate
			}
		}
		return response, cookie
	}
	bad, _ := login("incorrect-password")
	if bad.Code != http.StatusUnauthorized || strings.Contains(bad.Body.String(), "incorrect-password") {
		t.Fatalf("bad login was not generic: %d %s", bad.Code, bad.Body.String())
	}
	firstResponse, firstCookie := login(testPassword)
	if firstResponse.Code != http.StatusOK || firstCookie == nil {
		t.Fatalf("login failed: %d %s", firstResponse.Code, firstResponse.Body.String())
	}
	if firstCookie.Secure != true || firstCookie.HttpOnly != true || firstCookie.Path != "/" || firstCookie.Domain != "" || firstCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("insecure standalone cookie attributes: %#v", firstCookie)
	}
	if firstResponse.Header().Get("Cache-Control") != "no-store" || strings.Contains(firstResponse.Body.String(), testPassword) {
		t.Fatal("login response was cacheable or exposed the bootstrap password")
	}
	var loginResult struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.Unmarshal(firstResponse.Body.Bytes(), &loginResult); err != nil || loginResult.CSRFToken == "" {
		t.Fatalf("login csrf response invalid: %v %s", err, firstResponse.Body.String())
	}

	secondResponse, secondCookie := login(testPassword)
	if secondResponse.Code != http.StatusOK || secondCookie == nil || secondCookie.Value == firstCookie.Value {
		t.Fatal("repeated login did not issue a fresh session")
	}
	apiReq := httptest.NewRequest(http.MethodGet, "/api/version", nil)
	apiReq.RemoteAddr = "192.0.2.8:1234"
	apiReq.Host = "controller.example:8443"
	apiReq.TLS = &tls.ConnectionState{}
	apiReq.AddCookie(firstCookie)
	if response := performRequest(server, apiReq); response.Code != http.StatusOK {
		t.Fatalf("authenticated session rejected: %d %s", response.Code, response.Body.String())
	}

	var csrfReply struct {
		Token string `json:"csrf_token"`
	}
	csrfReq := httptest.NewRequest(http.MethodGet, "/auth/csrf", nil)
	csrfReq.RemoteAddr = "192.0.2.8:1234"
	csrfReq.Host = "controller.example:8443"
	csrfReq.TLS = &tls.ConnectionState{}
	csrfReq.AddCookie(firstCookie)
	csrfResponse := performRequest(server, csrfReq)
	if csrfResponse.Code != http.StatusOK || json.Unmarshal(csrfResponse.Body.Bytes(), &csrfReply) != nil || csrfReply.Token != loginResult.CSRFToken {
		t.Fatalf("csrf retrieval failed: %d %s", csrfResponse.Code, csrfResponse.Body.String())
	}

	logout := httptest.NewRequest(http.MethodPost, "/auth/logout", strings.NewReader(""))
	logout.RemoteAddr = "192.0.2.8:1234"
	logout.Host = "controller.example:8443"
	logout.TLS = &tls.ConnectionState{}
	logout.Header.Set("Origin", "https://controller.example:8443")
	logout.Header.Set(csrfHeaderName, loginResult.CSRFToken)
	logout.AddCookie(firstCookie)
	logoutResponse := performRequest(server, logout)
	if logoutResponse.Code != http.StatusOK {
		t.Fatalf("logout failed: %d %s", logoutResponse.Code, logoutResponse.Body.String())
	}
	rotated := store.snapshot()
	if bytes.Equal(rotated.SessionKey, state.SessionKey) || !bytes.Equal(rotated.SessionKey, server.security.currentSessionKey()) {
		t.Fatal("logout did not persist session-key rotation")
	}
	for _, candidate := range []*Server{server, newSecurityTestServer(t, contracts.SecurityStandalone, store, &fakeServices{}, nil)} {
		req := httptest.NewRequest(http.MethodGet, "/api/version", nil)
		req.RemoteAddr = "192.0.2.8:1234"
		req.Host = "controller.example:8443"
		req.TLS = &tls.ConnectionState{}
		req.AddCookie(firstCookie)
		response := performRequest(candidate, req)
		if response.Code != http.StatusUnauthorized {
			t.Errorf("pre-logout session survived logout/restart: %d", response.Code)
		}
	}
}

func TestExpiredSessionIsRejected(t *testing.T) {
	server := newSecurityTestServer(t, contracts.SecurityStandalone, nil, &fakeServices{}, nil)
	token, _, err := server.security.newSession(time.Now().Add(-time.Second))
	if err != nil {
		t.Fatal(err)
	}
	req := requestFor(server, http.MethodGet, "/api/version", nil, false)
	req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token})
	if response := performRequest(server, req); response.Code != http.StatusUnauthorized {
		t.Fatalf("expired session status=%d", response.Code)
	}
}

func TestStandaloneModeRejectsPlainHTTPRequests(t *testing.T) {
	server := newSecurityTestServer(t, contracts.SecurityStandalone, nil, &fakeServices{}, &fakeHealth{liveness: contracts.LivenessResponse{Status: "live", Version: "test"}})
	request := requestFor(server, http.MethodGet, "/health/live", nil, false)
	request.TLS = nil
	if response := performRequest(server, request); response.Code != http.StatusForbidden {
		t.Fatalf("standalone cleartext request status=%d", response.Code)
	}
}

func TestLoginAuthenticationAttemptsAreRateLimitedAndRecover(t *testing.T) {
	server := newSecurityTestServer(t, contracts.SecurityStandalone, nil, &fakeServices{}, nil)
	now := time.Unix(1_800_000_000, 0)
	server.security.now = func() time.Time { return now }
	login := func() int {
		req := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(`{"password":""}`))
		req.RemoteAddr = "192.0.2.50:5000"
		req.Host = "controller.example:8443"
		req.TLS = &tls.ConnectionState{}
		req.Header.Set("Origin", "https://controller.example:8443")
		req.Header.Set("Content-Type", "application/json")
		return performRequest(server, req).Code
	}
	for attempt := 0; attempt < loginBurst; attempt++ {
		if got := login(); got != http.StatusUnauthorized {
			t.Fatalf("attempt %d status=%d, want 401", attempt+1, got)
		}
	}
	if got := login(); got != http.StatusTooManyRequests {
		t.Fatalf("sixth attempt status=%d, want 429", got)
	}
	now = now.Add(6 * time.Second)
	if got := login(); got != http.StatusUnauthorized {
		t.Fatalf("limiter did not restore one token after refill: status=%d", got)
	}
	now = now.Add(time.Minute)
	if got := login(); got != http.StatusUnauthorized {
		t.Fatalf("limiter permanently locked source after recovery interval: status=%d", got)
	}
}

func TestGlobalLoginWorkBudgetBoundsConcurrentChecksAcrossSources(t *testing.T) {
	server := newSecurityTestServer(t, contracts.SecurityStandalone, nil, &fakeServices{}, nil)
	now := time.Unix(1_800_000_000, 0)
	server.security.now = func() time.Time { return now }
	server.security.workBudget = newLoginWorkBudget(now)

	var active, maximum atomic.Int32
	entered := make(chan struct{}, maxConcurrentPasswordChecks+24)
	release := make(chan struct{})
	server.security.verifyPassword = func(string, []byte) bool {
		current := active.Add(1)
		for previous := maximum.Load(); current > previous && !maximum.CompareAndSwap(previous, current); previous = maximum.Load() {
		}
		entered <- struct{}{}
		<-release
		active.Add(-1)
		return false
	}

	var requests sync.WaitGroup
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
		requests.Wait()
	}()

	for i := 1; i <= maxConcurrentPasswordChecks; i++ {
		requests.Add(1)
		go func(source int) {
			defer requests.Done()
			_ = loginAttempt(server, fmt.Sprintf("192.0.2.%d", source), "wrong-password")
		}(i)
	}
	for i := 0; i < maxConcurrentPasswordChecks; i++ {
		select {
		case <-entered:
		case <-time.After(5 * time.Second):
			t.Fatal("password verification did not start")
		}
	}

	// These requests use distinct source identities. They must be rejected
	// while the first two test verifiers remain blocked, proving there is no
	// hidden waiter queue behind the KDF slots.
	const additionalSources = 24
	rejected := make(chan *httptest.ResponseRecorder, additionalSources)
	for i := 0; i < additionalSources; i++ {
		requests.Add(1)
		go func(source int) {
			defer requests.Done()
			rejected <- loginAttempt(server, fmt.Sprintf("198.51.100.%d", source+1), "wrong-password")
		}(i)
	}
	for i := 0; i < additionalSources; i++ {
		select {
		case response := <-rejected:
			if response.Code != http.StatusTooManyRequests || response.Header().Get("Retry-After") != "1" {
				t.Fatalf("saturated login status=%d Retry-After=%q, want immediate 429/1", response.Code, response.Header().Get("Retry-After"))
			}
		case <-time.After(5 * time.Second):
			t.Fatal("overloaded login waited for a password-verification slot")
		}
	}
	if got := maximum.Load(); got != maxConcurrentPasswordChecks {
		t.Fatalf("maximum simultaneous password checks=%d, want %d", got, maxConcurrentPasswordChecks)
	}
	close(release)
	requests.Wait()
	if got := active.Load(); got != 0 {
		t.Fatalf("password checks still active after release: %d", got)
	}
}

func TestGlobalLoginRateBudgetComposesWithSourceLimitAndRecovers(t *testing.T) {
	server := newSecurityTestServer(t, contracts.SecurityStandalone, nil, &fakeServices{}, nil)
	now := time.Unix(1_800_000_000, 0)
	server.security.now = func() time.Time { return now }
	server.security.workBudget = newLoginWorkBudget(now)
	var checks atomic.Int32
	server.security.verifyPassword = func(_ string, password []byte) bool {
		checks.Add(1)
		return string(password) == testPassword
	}

	var firstInvalid *httptest.ResponseRecorder
	for attempt := 0; attempt < loginBurst; attempt++ {
		response := loginAttempt(server, "192.0.2.80", "wrong-password")
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("same-source attempt %d status=%d, want 401", attempt+1, response.Code)
		}
		if firstInvalid == nil {
			firstInvalid = response
		}
	}
	emptyPassword := loginAttempt(server, "192.0.2.81", "")
	if emptyPassword.Code != http.StatusUnauthorized || emptyPassword.Body.String() != firstInvalid.Body.String() {
		t.Fatalf("invalid credential responses differ: wrong=%q empty=%q", firstInvalid.Body.String(), emptyPassword.Body.String())
	}
	if got := checks.Load(); got != loginBurst {
		t.Fatalf("empty credential invoked verifier: checks=%d, want %d", got, loginBurst)
	}
	perSourceLimited := loginAttempt(server, "192.0.2.80", "wrong-password")
	if perSourceLimited.Code != http.StatusTooManyRequests || perSourceLimited.Header().Get("Retry-After") != "6" {
		t.Fatalf("per-source limit status=%d Retry-After=%q", perSourceLimited.Code, perSourceLimited.Header().Get("Retry-After"))
	}
	if got := checks.Load(); got != loginBurst {
		t.Fatalf("per-source-rejected request reached verifier: checks=%d", got)
	}

	// Distinct sources share the remaining global work budget.
	for source := 1; source <= globalLoginBurst-loginBurst; source++ {
		response := loginAttempt(server, fmt.Sprintf("198.51.100.%d", source), "wrong-password")
		if response.Code != http.StatusUnauthorized {
			t.Fatalf("distinct-source attempt %d status=%d, want 401", source, response.Code)
		}
	}
	globalLimited := loginAttempt(server, "198.51.100.20", "wrong-password")
	if globalLimited.Code != http.StatusTooManyRequests || globalLimited.Header().Get("Retry-After") != "2" {
		t.Fatalf("global limit status=%d Retry-After=%q, want 429/2", globalLimited.Code, globalLimited.Header().Get("Retry-After"))
	}
	if got := checks.Load(); got != globalLoginBurst {
		t.Fatalf("globally rejected request reached verifier: checks=%d, want %d", got, globalLoginBurst)
	}

	// One global token refills every two seconds; after six seconds the
	// original source also has one per-source token again.
	now = now.Add(2 * time.Second)
	globalRecovered := loginAttempt(server, "203.0.113.10", testPassword)
	if globalRecovered.Code != http.StatusOK {
		t.Fatalf("valid login after global budget refill status=%d body=%s", globalRecovered.Code, globalRecovered.Body.String())
	}
	now = now.Add(4 * time.Second)
	sourceRecovered := loginAttempt(server, "192.0.2.80", testPassword)
	if sourceRecovered.Code != http.StatusOK {
		t.Fatalf("valid login after source and global refill status=%d body=%s", sourceRecovered.Code, sourceRecovered.Body.String())
	}
	if got := checks.Load(); got != globalLoginBurst+2 {
		t.Fatalf("unexpected verifier count after recovery: %d", got)
	}
}

func loginAttempt(server *Server, source, password string) *httptest.ResponseRecorder {
	body, _ := json.Marshal(map[string]string{"password": password})
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
	req.RemoteAddr = net.JoinHostPort(source, "1234")
	req.Host = "controller.example:8443"
	req.TLS = &tls.ConnectionState{}
	req.Header.Set("Origin", "https://controller.example:8443")
	req.Header.Set("Content-Type", "application/json")
	return performRequest(server, req)
}

func TestTrustedProxyHeadersRequireConfiguredImmediatePeerAndNeverAuthenticate(t *testing.T) {
	services := &fakeServices{}
	server := newSecurityTestServer(t, contracts.SecurityTrustedProxy, nil, services, nil)
	forged := requestFor(server, http.MethodPost, "/api/master", []byte(`{"value":90}`), false)
	forged.RemoteAddr = "192.0.2.99:4567"
	forged.Header.Set("X-Forwarded-For", "127.0.0.1")
	forged.Header.Set("X-Forwarded-Proto", "https")
	forged.Header.Set("X-Forwarded-Host", "aquarium.example")
	forged.Header.Set("X-Forwarded-User", "admin")
	if response := performRequest(server, forged); response.Code != http.StatusForbidden {
		t.Fatalf("untrusted peer with forged proxy headers status=%d", response.Code)
	}
	if len(services.updates)+len(services.commands) != 0 {
		t.Fatalf("forged proxy request reached services: updates=%v commands=%v", services.updates, services.commands)
	}

	forwardedIdentity := requestFor(server, http.MethodGet, "/api/version", nil, false)
	forwardedIdentity.Header.Set("X-Forwarded-User", "admin")
	forwardedIdentity.Header.Set("X-Remote-User", "admin")
	if response := performRequest(server, forwardedIdentity); response.Code != http.StatusUnauthorized {
		t.Fatalf("trusted proxy identity headers bypassed application authentication: %d", response.Code)
	}

	request := requestFor(server, http.MethodPost, "/api/master", []byte(`{"value":90}`), true)
	request.Header.Set("X-Forwarded-User", "admin")
	request.Header.Set("X-Remote-User", "admin")
	if response := performRequest(server, request); response.Code != http.StatusOK {
		t.Fatalf("trusted proxied authenticated request rejected: %d %s", response.Code, response.Body.String())
	}
	if !server.security.limiter.Allow("test-source", time.Now()) {
		t.Fatal("test limiter setup unexpectedly blocked")
	}
	login := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(`{"password":""}`))
	login.RemoteAddr = "127.0.0.1:12345"
	login.Host = "controller.internal:8080"
	login.Header.Set("X-Forwarded-Proto", "https")
	login.Header.Set("X-Forwarded-Host", "aquarium.example")
	login.Header.Set("X-Forwarded-For", "198.51.100.10")
	login.Header.Set("Origin", "https://aquarium.example")
	login.Header.Set("Content-Type", "application/json")
	_ = performRequest(server, login)
	server.security.limiter.mu.Lock()
	_, found := server.security.limiter.buckets["198.51.100.10"]
	server.security.limiter.mu.Unlock()
	if !found {
		t.Fatal("trusted X-Forwarded-For client address was not used for per-source throttling")
	}
}

func TestMalformedAndOversizedJSONAreRejectedBeforeServices(t *testing.T) {
	services := &fakeServices{}
	server := newSecurityTestServer(t, contracts.SecurityStandalone, nil, services, nil)
	for _, tc := range []struct {
		name string
		body []byte
		want int
	}{
		{"malformed", []byte(`{"value":`), http.StatusBadRequest},
		{"oversized", bytes.Repeat([]byte("x"), maxRequestBodyBytes+1), http.StatusRequestEntityTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := requestFor(server, http.MethodPost, "/api/master", tc.body, true)
			response := performRequest(server, req)
			if response.Code != tc.want {
				t.Fatalf("status=%d body=%s want=%d", response.Code, response.Body.String(), tc.want)
			}
		})
	}
	if len(services.updates) != 0 {
		t.Fatalf("invalid requests reached service: updates=%v", services.updates)
	}
	tooLargeLogin := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(bytes.Repeat([]byte("x"), maxRequestBodyBytes+1)))
	tooLargeLogin.RemoteAddr = "192.0.2.10:1234"
	tooLargeLogin.Host = "controller.example:8443"
	tooLargeLogin.TLS = &tls.ConnectionState{}
	tooLargeLogin.Header.Set("Origin", "https://controller.example:8443")
	tooLargeLogin.Header.Set("Content-Type", "application/json")
	if response := performRequest(server, tooLargeLogin); response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized login body status=%d", response.Code)
	}
}

type blockingServices struct {
	started chan struct{}
	release chan struct{}
	calls   atomic.Int64
}

func (s *blockingServices) Get(ctx context.Context, _ string) (any, error) {
	s.calls.Add(1)
	s.started <- struct{}{}
	select {
	case <-s.release:
		return map[string]any{"ok": true}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func (*blockingServices) Update(context.Context, string, map[string]json.RawMessage) (any, error) {
	return map[string]any{"ok": true}, nil
}
func (*blockingServices) Command(context.Context, string, map[string]json.RawMessage) (any, error) {
	return map[string]any{"ok": true}, nil
}
func (*blockingServices) Capabilities(context.Context) (map[string]bool, error) {
	return map[string]bool{}, nil
}
func (*blockingServices) Presets(context.Context) (any, error) { return map[string]any{}, nil }

func TestConcurrentHandlerLimitBoundsServiceCallsAndLeavesHealthResponsive(t *testing.T) {
	services := &blockingServices{started: make(chan struct{}, maxConcurrentAPIHandlers), release: make(chan struct{})}
	health := &fakeHealth{liveness: contracts.LivenessResponse{Status: "live", Version: "test"}}
	server := newSecurityTestServer(t, contracts.SecurityStandalone, nil, services, health)
	var completed atomic.Int64
	for i := 0; i < maxConcurrentAPIHandlers; i++ {
		go func() {
			req := requestFor(server, http.MethodGet, "/api/state", nil, true)
			response := performRequest(server, req)
			if response.Code == http.StatusOK {
				completed.Add(1)
			}
		}()
	}
	for i := 0; i < maxConcurrentAPIHandlers; i++ {
		select {
		case <-services.started:
		case <-time.After(5 * time.Second):
			close(services.release)
			t.Fatalf("only %d service calls started", i)
		}
	}
	if got := services.calls.Load(); got != maxConcurrentAPIHandlers {
		t.Fatalf("active service calls=%d, want %d", got, maxConcurrentAPIHandlers)
	}
	for i := 0; i < 100; i++ {
		response := performRequest(server, requestFor(server, http.MethodGet, "/api/state", nil, true))
		if response.Code != http.StatusServiceUnavailable {
			t.Fatalf("overload request %d status=%d, want 503", i, response.Code)
		}
	}
	if got := services.calls.Load(); got != maxConcurrentAPIHandlers {
		t.Fatalf("overload reached service: calls=%d", got)
	}
	healthResponse := performRequest(server, requestFor(server, http.MethodGet, "/health/live", nil, false))
	if healthResponse.Code != http.StatusOK {
		t.Fatalf("health blocked during API saturation: %d", healthResponse.Code)
	}
	close(services.release)
	deadline := time.Now().Add(5 * time.Second)
	for completed.Load() != maxConcurrentAPIHandlers && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if completed.Load() != maxConcurrentAPIHandlers {
		t.Fatalf("completed service calls=%d, want %d", completed.Load(), maxConcurrentAPIHandlers)
	}
}

func TestRequestCancellationReleasesConcurrencySlot(t *testing.T) {
	services := &blockingServices{started: make(chan struct{}, 1), release: make(chan struct{})}
	server := newSecurityTestServer(t, contracts.SecurityStandalone, nil, services, nil)
	ctx, cancel := context.WithCancel(context.Background())
	req := requestFor(server, http.MethodGet, "/api/state", nil, true).WithContext(ctx)
	done := make(chan int, 1)
	go func() {
		response := performRequest(server, req)
		done <- response.Code
	}()
	select {
	case <-services.started:
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("service call did not start")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("request cancellation did not return")
	}
	if got := len(server.activeAPI); got != 0 {
		t.Fatalf("active handler slot leaked after cancellation: %d", got)
	}
}

type cancellableSlowBody struct {
	ctx     context.Context
	started chan struct{}
	once    sync.Once
}

func (b *cancellableSlowBody) Read([]byte) (int, error) {
	b.once.Do(func() { close(b.started) })
	<-b.ctx.Done()
	return 0, b.ctx.Err()
}

func (*cancellableSlowBody) Close() error { return nil }

func TestSlowRequestBodyCancellationReleasesHandlerSlot(t *testing.T) {
	services := &fakeServices{}
	server := newSecurityTestServer(t, contracts.SecurityStandalone, nil, services, nil)
	ctx, cancel := context.WithCancel(context.Background())
	req := requestFor(server, http.MethodPost, "/api/config", nil, true).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	body := &cancellableSlowBody{ctx: ctx, started: make(chan struct{})}
	req.Body = body
	req.ContentLength = -1
	done := make(chan int, 1)
	go func() {
		response := performRequest(server, req)
		done <- response.Code
	}()
	select {
	case <-body.started:
	case <-time.After(5 * time.Second):
		cancel()
		t.Fatal("handler did not begin reading slow body")
	}
	cancel()
	select {
	case status := <-done:
		if status != http.StatusBadRequest {
			t.Fatalf("canceled slow body status=%d", status)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("canceled body read did not return")
	}
	if got := len(server.activeAPI); got != 0 {
		t.Fatalf("handler slot leaked after slow body cancellation: %d", got)
	}
	if len(services.updates) != 0 {
		t.Fatalf("canceled request reached service: updates=%v", services.updates)
	}
}

func TestJSONContentTypeAcceptsApplicationJSONParametersOnly(t *testing.T) {
	for _, header := range []string{"application/json", "application/json; charset=utf-8", "Application/JSON; charset=UTF-8"} {
		req := httptest.NewRequest(http.MethodPost, "/api/master", strings.NewReader(`{"value":50}`))
		req.Header.Set("Content-Type", header)
		if !hasJSONContentType(req) {
			t.Errorf("rejected valid JSON media type %q", header)
		}
	}
	for _, header := range []string{"", "text/json", "text/plain", "application/jsonx", "application/json, text/plain"} {
		req := httptest.NewRequest(http.MethodPost, "/api/master", strings.NewReader(`{"value":50}`))
		if header != "" {
			req.Header.Set("Content-Type", header)
		}
		if hasJSONContentType(req) {
			t.Errorf("accepted invalid JSON media type %q", header)
		}
	}
}

func TestRequestBodyLimitAllowsExactlyOneMiBAndRejectsLargerChunkedBody(t *testing.T) {
	services := &fakeServices{}
	server := newSecurityTestServer(t, contracts.SecurityStandalone, nil, services, nil)
	prefix, suffix := []byte(`{"padding":"`), []byte(`"}`)
	exact := append(append(bytes.Clone(prefix), bytes.Repeat([]byte("a"), maxRequestBodyBytes-len(prefix)-len(suffix))...), suffix...)
	if len(exact) != maxRequestBodyBytes {
		t.Fatalf("fixture length=%d", len(exact))
	}
	req := requestFor(server, http.MethodPost, "/api/config", exact, true)
	response := performRequest(server, req)
	if response.Code != http.StatusOK {
		t.Fatalf("exact maximum body status=%d body=%s", response.Code, response.Body.String())
	}

	tooLarge := append(bytes.Clone(exact), ' ')
	chunked := requestFor(server, http.MethodPost, "/api/config", tooLarge, true)
	chunked.ContentLength = -1
	response = performRequest(server, chunked)
	if response.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("chunked oversized body status=%d body=%s", response.Code, response.Body.String())
	}
}

func TestPasswordHashVerifierFormatHasFixedSaltAndDerivedSizes(t *testing.T) {
	state, err := makeAuthSnapshot(testPassword, time.Unix(1_700_000_000, 0))
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(state.PasswordHash, "$")
	if len(parts) != 5 || parts[1] != "pbkdf2-sha256" || parts[2] != fmt.Sprint(passwordHashIterations) {
		t.Fatalf("wrong password verifier: %q", state.PasswordHash)
	}
	material, err := base64RawURLDecode(parts[3], parts[4])
	if err != nil || len(material[0]) != 16 || len(material[1]) != 32 {
		t.Fatalf("wrong verifier salt/key size: %v", err)
	}
	if !checkPassword(state.PasswordHash, []byte(testPassword)) || checkPassword(state.PasswordHash, []byte("wrong")) {
		t.Fatal("password verification did not match expected credentials")
	}
}

func base64RawURLDecode(values ...string) ([][]byte, error) {
	result := make([][]byte, len(values))
	for i, value := range values {
		decoded, err := base64.RawURLEncoding.DecodeString(value)
		if err != nil {
			return nil, err
		}
		result[i] = decoded
	}
	return result, nil
}

func TestTrustedProxyRequiresValidForwardingMetadataForMutations(t *testing.T) {
	server := newSecurityTestServer(t, contracts.SecurityTrustedProxy, nil, &fakeServices{}, nil)
	tests := []struct {
		name   string
		mutate func(*http.Request)
	}{
		{"missing forwarded scheme", func(r *http.Request) { r.Header.Del("X-Forwarded-Proto") }},
		{"http forwarded scheme", func(r *http.Request) { r.Header.Set("X-Forwarded-Proto", "http") }},
		{"duplicate forwarded host", func(r *http.Request) { r.Header.Add("X-Forwarded-Host", "attacker.example") }},
		{"missing forwarded host", func(r *http.Request) { r.Header.Del("X-Forwarded-Host") }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := requestFor(server, http.MethodPost, "/api/master", []byte(`{"value":70}`), true)
			tc.mutate(req)
			if response := performRequest(server, req); response.Code != http.StatusForbidden {
				t.Fatalf("invalid trusted-proxy metadata status=%d", response.Code)
			}
		})
	}
}

func TestAuthStateStoreFailureDoesNotStartAPI(t *testing.T) {
	store := newMemoryAuthStore(t)
	store.err = errors.New("disk failure")
	options := securityOptions(contracts.SecurityStandalone, store)
	if _, err := NewWithError(Options{Security: &options}); err == nil {
		t.Fatal("constructor accepted unreadable auth state")
	}
}
