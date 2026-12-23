package app

import (
	"encoding/json"
	"testing"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/automation"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
)

func TestForecastIsReadOnly(t *testing.T) {
	store := &testStore{snap: knownSnapshot(), exists: true}
	lamp := &testLamp{readStarted: make(chan struct{}, 1)}
	app := newTestApplication(t, store, lamp)
	client := newAuthenticatedTestClient(t, app)
	response := client.get(t, "/api/schedule/forecast")
	var f automation.DayForecast
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &f) != nil || len(f.Points) < 1380 {
		t.Fatal(response.Code, len(f.Points))
	}
	if _, n := store.saved(); n != 0 || len(lamp.readStarted) != 0 || len(lamp.sets) != 0 || len(app.commands) != 0 {
		t.Fatal("preview produced side effects")
	}
	app.snapshot.ScheduleKnown = false
	if client.get(t, "/api/schedule/forecast").Code != 503 {
		t.Fatal("forecast without a schedule")
	}
	app.snapshot.ScheduleKnown = true
	app.clockStatusProvider = fixedClockStatus{contracts.ClockStatus{Validity: contracts.ClockUnknown}}
	app.refreshClockStatus(app.clock.Now())
	if client.get(t, "/api/schedule/forecast").Code != 503 {
		t.Fatal("forecast without clock")
	}
}
