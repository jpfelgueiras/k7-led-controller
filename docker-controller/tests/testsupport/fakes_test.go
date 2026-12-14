package testsupport

import (
	"testing"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
)

func TestStaticHealthProviderReturnsOfflineSnapshotsWithoutLampDependency(t *testing.T) {
	provider := &StaticHealthProvider{}
	wantLive := contracts.LivenessResponse{Status: "ok", Version: "test", UptimeSeconds: 30}
	wantReady := contracts.ReadinessResponse{
		Status: "ready",
		Checks: contracts.ReadinessChecks{Configuration: "ok", Persistence: "ok", Automation: "ok"},
	}
	wantStatus := contracts.ControllerStatus{
		Version: "test",
		Lamp:    contracts.TransportStatus{Connection: contracts.ConnectionDisconnected, LastError: "lamp offline"},
	}
	provider.Set(wantLive, wantReady, wantStatus)

	if got := provider.Liveness(); got != wantLive {
		t.Errorf("Liveness() = %+v, want %+v", got, wantLive)
	}
	if got := provider.Readiness(); got != wantReady {
		t.Errorf("Readiness() = %+v, want %+v", got, wantReady)
	}
	if got := provider.ControllerStatus(); got != wantStatus {
		t.Errorf("ControllerStatus() = %+v, want %+v", got, wantStatus)
	}
}
