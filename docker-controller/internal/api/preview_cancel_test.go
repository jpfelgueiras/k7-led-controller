package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPreviewCancelRouteDispatchesLeaseGeneration(t *testing.T) {
	services := &fakeServices{}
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
}
