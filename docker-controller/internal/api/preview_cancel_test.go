package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
)

func TestPreviewCancelRouteDispatchesLeaseGeneration(t *testing.T) {
	services := &fakeServices{commandResults: map[string]any{
		"preview.cancel": map[string]any{"ok": true, "cancelled": false},
	}}
	handler := newTestHandler(services)
	request := httptest.NewRequest(http.MethodPost, "/api/preview/cancel", strings.NewReader(`{"generation":42}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	if len(services.commands) != 1 || services.commands[0] != "preview.cancel" {
		t.Fatalf("commands=%v, want preview.cancel", services.commands)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
	var generation uint64
	if err := json.Unmarshal(services.commandPayloads["preview.cancel"]["generation"], &generation); err != nil || generation != 42 {
		t.Fatalf("generation payload = %d, err=%v", generation, err)
	}
	var cancelled bool
	if err := json.Unmarshal(got["cancelled"], &cancelled); err != nil {
		t.Fatalf("cancelled response is missing: %v", err)
	}
	if cancelled {
		t.Fatal("stale/missing preview generation was reported as canceled")
	}
}

func TestPreviewRouteReturnsDocumentedLeaseEnvelope(t *testing.T) {
	expires := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	services := &fakeServices{commandResults: map[string]any{
		"preview": map[string]any{
			"ok":      true,
			"preview": contracts.PreviewLease{Generation: 7, ExpiresAt: expires},
		},
	}}
	handler := newTestHandler(services)
	request := httptest.NewRequest(http.MethodPost, "/api/preview", strings.NewReader(`{"channels":[1,2,3,0,0,0],"duration_ms":10000}`))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	var got struct {
		OK      bool                   `json:"ok"`
		Preview contracts.PreviewLease `json:"preview"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
	if !got.OK || got.Preview.Generation != 7 || !got.Preview.ExpiresAt.Equal(expires) {
		t.Fatalf("Preview lease response=%#v", got)
	}
}
