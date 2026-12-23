package app

import (
	"context"
	"testing"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/automation"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

func TestAstronomicalRampDoesNotRepeatUnchangedTargets(t *testing.T) {
	a := &Application{}
	a.snapshot.Config.Lunar = domain.LunarSettings{Astronomical: true, Enabled: true}
	a.snapshot.Runtime.SmoothRampActive = true
	prev := &queuedOutput{generation: 4, channels: domain.Channels{0, 7}}
	result := contracts.AutomationResult{Desired: prev.channels, Source: "lunar"}
	if !a.sameAstronomicalRamp(prev, 4, result) || a.sameAstronomicalRamp(prev, 5, result) || a.sameAstronomicalRamp(nil, 4, result) {
		t.Fatal("failed to distinguish prior dispatch from reconnect or configuration change")
	}
	result.Desired[1]++
	if a.sameAstronomicalRamp(prev, 4, result) {
		t.Fatal("suppressed a changed lunar target")
	}
}

func TestAstronomicalBackupAndCalendar(t *testing.T) {
	ctx := context.Background()
	snapshot := knownSnapshot()
	snapshot.Config.OutputPolicy = domain.OutputNative
	snapshot.Config.Reef = domain.ReefSites()[1]
	store := &testStore{snap: snapshot, exists: true}
	app := newTestApplication(t, store, &testLamp{})
	lunar := domain.LunarSettings{Astronomical: true, Start: "19:30", End: "06:30", ScaleElevation: true, DarkStart: "23:00", DarkMinutes: 240, MaxIntensity: 15, DayThreshold: 2}
	if _, err := app.Update(ctx, "lunar", reefObject(t, lunar)); err != nil {
		t.Fatal(err)
	}
	saved, _ := store.saved()
	backup := reefObject(t, app.backup(saved, "test"))
	restoreStore := &testStore{snap: snapshot, exists: true}
	restored := newTestApplication(t, restoreStore, &testLamp{})
	if _, err := restored.restoreBackup(ctx, backup); err != nil {
		t.Fatal(err)
	}
	got, _ := restoreStore.saved()
	if got.Config.Lunar != lunar || got.Config.Reef != snapshot.Config.Reef {
		t.Fatal("lost settings")
	}
	reply, err := restored.Get(ctx, "lunar.calendar")
	if err != nil || len(serviceMap(t, reply)["days"].([]automation.LunarDay)) != 30 {
		t.Fatal("missing calendar", err)
	}
	restored.clockStatusProvider = fixedClockStatus{contracts.ClockStatus{Validity: contracts.ClockUnknown}}
	restored.refreshClockStatus(restored.clock.Now())
	if _, err := restored.Get(ctx, "lunar.calendar"); err == nil {
		t.Fatal("calendar used untrusted clock")
	}
}
