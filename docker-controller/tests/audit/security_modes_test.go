package audit

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/api"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
)

type modeServices struct{}

func (modeServices) Get(context.Context, string) (any, error) { return map[string]any{"ok": true}, nil }
func (modeServices) Update(context.Context, string, map[string]json.RawMessage) (any, error) {
	return map[string]any{"ok": true}, nil
}
func (modeServices) Command(context.Context, string, map[string]json.RawMessage) (any, error) {
	return map[string]any{"ok": true}, nil
}
func (modeServices) Capabilities(context.Context) (map[string]bool, error) {
	return map[string]bool{}, nil
}
func (modeServices) Presets(context.Context) (any, error) { return []any{}, nil }

type modeHealth struct{}

func (modeHealth) Liveness() contracts.LivenessResponse {
	return contracts.LivenessResponse{Status: "live"}
}
func (modeHealth) Readiness() contracts.ReadinessResponse {
	return contracts.ReadinessResponse{Status: "ready"}
}
func (modeHealth) ControllerStatus() contracts.ControllerStatus { return contracts.ControllerStatus{} }

type modeAuthStore struct {
	state contracts.SecuritySnapshot
	saved bool
}

func (s *modeAuthStore) LoadAuthState(context.Context) (contracts.SecuritySnapshot, error) {
	if !s.saved {
		return contracts.SecuritySnapshot{}, api.AuthStateMissing
	}
	return s.state, nil
}
func (s *modeAuthStore) SaveAuthState(_ context.Context, v contracts.SecuritySnapshot) error {
	s.state = v
	s.saved = true
	return nil
}

func TestAPIApprovedSecurityModesFailClosedAndProtectMutations(t *testing.T) {
	cases := []struct {
		name      string
		options   api.SecurityOptions
		wantError bool
	}{
		{name: "standalone-without-tls", options: api.SecurityOptions{Mode: contracts.SecurityStandalone, BootstrapPassword: "test-password", AuthStateStore: &modeAuthStore{}}, wantError: true},
		{name: "standalone-https", options: api.SecurityOptions{Mode: contracts.SecurityStandalone, TLSActive: true, BootstrapPassword: "test-password", AuthStateStore: &modeAuthStore{}}},
		{name: "trusted-proxy", options: api.SecurityOptions{Mode: contracts.SecurityTrustedProxy, TLSActive: true, TrustedProxyCIDRs: []string{"127.0.0.1/32"}, BootstrapPassword: "test-password", AuthStateStore: &modeAuthStore{}}},
		{name: "trusted-proxy-missing-peer-list", options: api.SecurityOptions{Mode: contracts.SecurityTrustedProxy, TLSActive: true, BootstrapPassword: "test-password", AuthStateStore: &modeAuthStore{}}, wantError: true},
		{name: "development-loopback", options: api.SecurityOptions{Mode: contracts.SecurityInsecureDevelopment, ListenHost: net.ParseIP("127.0.0.1"), BootstrapPassword: "test-password", AuthStateStore: &modeAuthStore{}}},
		{name: "development-lan-bind", options: api.SecurityOptions{Mode: contracts.SecurityInsecureDevelopment, ListenHost: net.ParseIP("192.0.2.10"), BootstrapPassword: "test-password", AuthStateStore: &modeAuthStore{}}, wantError: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, err := api.NewWithError(api.Options{Services: modeServices{}, Health: modeHealth{}, Security: &tc.options})
			if tc.wantError {
				if err == nil {
					t.Fatal("invalid security mode/configuration accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest(http.MethodPost, "/api/preview", nil)
			r.RemoteAddr = "127.0.0.1:12345"
			if tc.options.TLSActive {
				r.TLS = &tls.ConnectionState{}
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusUnauthorized && w.Code != http.StatusForbidden {
				t.Fatalf("unauthenticated mutation status=%d, want authorization rejection", w.Code)
			}
			live := httptest.NewRecorder()
			healthRequest := httptest.NewRequest(http.MethodGet, "/health/live", nil)
			healthRequest.RemoteAddr = "127.0.0.1:12345"
			if tc.options.TLSActive {
				healthRequest.TLS = &tls.ConnectionState{}
			}
			h.ServeHTTP(live, healthRequest)
			if live.Code != http.StatusOK {
				t.Fatalf("liveness status=%d", live.Code)
			}
		})
	}
}
