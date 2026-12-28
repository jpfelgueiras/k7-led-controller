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

func TestReefForecastIsReadOnlyAndNeedsTrustedClock(t *testing.T) {
	store := &testStore{snap: knownSnapshot(), exists: true}
	lamp := &testLamp{readStarted: make(chan struct{}, 1)}
	app := newTestApplication(t, store, lamp)
	client := newAuthenticatedTestClient(t, app)
	response := client.get(t, "/api/reef/forecast")
	var forecast struct {
		StatusAvailable bool                      `json:"status_available"`
		ClockValid      bool                      `json:"clock_valid"`
		Year            int                       `json:"year"`
		Timezone        string                    `json:"timezone"`
		Today           automation.DaylightPlan   `json:"today"`
		Months          []automation.DaylightPlan `json:"months"`
	}
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &forecast) != nil {
		t.Fatal(response.Code, response.Body.String())
	}
	if !forecast.StatusAvailable || !forecast.ClockValid || forecast.Year < 2025 || forecast.Timezone == "" || len(forecast.Months) != 12 || forecast.Today.Sunrise == "" || forecast.Today.Sunset == "" {
		t.Fatalf("incomplete reef forecast: %+v", forecast)
	}
	if _, n := store.saved(); n != 0 || len(lamp.readStarted) != 0 || len(lamp.sets) != 0 || len(app.commands) != 0 {
		t.Fatal("reef forecast produced side effects")
	}

	app.clockStatusProvider = fixedClockStatus{contracts.ClockStatus{Validity: contracts.ClockUnknown}}
	app.refreshClockStatus(app.clock.Now())
	response = client.get(t, "/api/reef/forecast")
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &forecast) != nil || forecast.StatusAvailable || forecast.ClockValid {
		t.Fatal("untrusted clock must make today's reef forecast unavailable", response.Code, response.Body.String())
	}
}
