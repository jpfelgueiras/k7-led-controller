package app

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/automation"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

func reefObject(t *testing.T, v any) map[string]json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]json.RawMessage
	if err = json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestReefPreviewSaveAndRestore(t *testing.T) {
	ctx := context.Background()
	snapshot := knownSnapshot()
	snapshot.Config.OutputPolicy = domain.OutputNative
	for i := range snapshot.Config.BaseSchedule {
		if i <= 7 || i >= 18 {
			snapshot.Config.BaseSchedule[i].Channels = domain.Channels{}
		}
	}
	store := &testStore{snap: snapshot, exists: true}
	app := newTestApplication(t, store, &testLamp{})
	settings := domain.ReefSettings{Site: "custom", Latitude: -18, Longitude: 147, Timezone: "Australia/Brisbane", Alignment: "local", NoonMinutes: 870}
	daylight := domain.DaylightSettings{Enabled: true, LimitMinutes: 60, Compensate: true}
	payload := reefObject(t, map[string]any{"reef": settings, "daylight": daylight})
	result, err := app.Update(ctx, "reef.preview", payload)
	if err != nil {
		t.Fatal(err)
	}
	rows := serviceMap(t, result)["months"].([]automation.DaylightPlan)
	if len(rows) != 12 || !rows[11].Limited || rows[11].Duration != 720 {
		t.Fatal(rows)
	}
	if _, count := store.saved(); count != 0 {
		t.Fatal("preview persisted")
	}
	if _, err = app.Update(ctx, "reef", payload); err != nil {
		t.Fatal(err)
	}
	saved, count := store.saved()
	if count != 1 || saved.Config.BaseSchedule != snapshot.Config.BaseSchedule || saved.Config.Daylight != daylight || saved.Config.Reef != settings {
		t.Fatal("wrong saved settings")
	}
	backup := reefObject(t, app.backup(saved, "test"))
	restoreStore := &testStore{snap: snapshot, exists: true}
	restored := newTestApplication(t, restoreStore, &testLamp{})
	if _, err = restored.restoreBackup(ctx, backup); err != nil {
		t.Fatal(err)
	}
	got, _ := restoreStore.saved()
	if got.Config.Reef != settings || got.Config.Daylight != daylight || got.Config.OutputPolicy != domain.OutputNative {
		t.Fatal("restore lost settings")
	}
	delete(backup, "daylight")
	delete(backup, "reef")
	if _, err = restored.restoreBackup(ctx, backup); err != nil {
		t.Fatal(err)
	}
	got, _ = restoreStore.saved()
	if got.Config.Daylight.Enabled {
		t.Fatal("old backup enabled daylight")
	}
}

func TestReefInvalidAndClock(t *testing.T) {
	ctx := context.Background()
	store := &testStore{snap: knownSnapshot(), exists: true}
	app := newTestApplication(t, store, &testLamp{})
	r := domain.ReefSettings{Site: "custom", Latitude: 0, Longitude: 0, Timezone: "UTC", Alignment: "local", NoonMinutes: 720}
	body := reefObject(t, map[string]any{"reef": r, "daylight": domain.DaylightSettings{Enabled: true}})
	for key, value := range map[string]string{"latitude": "null", "longitude": "181", "timezone": "\"Europe/Fake\"", "site": "\"invalid\"", "noon_minutes": "1440", "alignment": "\"x\""} {
		fields := reefObject(t, r)
		fields[key] = json.RawMessage(value)
		body["reef"], _ = json.Marshal(fields)
		if _, err := app.Update(ctx, "reef", body); err == nil {
			t.Fatal("accepted", key)
		}
	}
	body["reef"], _ = json.Marshal(r)
	app.clockStatusProvider = fixedClockStatus{contracts.ClockStatus{Validity: contracts.ClockUnknown}}
	app.refreshClockStatus(app.clock.Now())
	if _, err := app.Update(ctx, "reef", body); err == nil {
		t.Fatal("untrusted activation")
	}
	preview, err := app.Update(ctx, "reef.preview", body)
	if err != nil || serviceMap(t, preview)["clock_valid"] != false {
		t.Fatal(preview, err)
	}
	if _, n := store.saved(); n != 0 {
		t.Fatal("invalid changes persisted")
	}
}
