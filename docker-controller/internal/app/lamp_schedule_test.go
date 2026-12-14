package app

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

type scheduleLamp struct {
	testLamp
	writes int
	at     time.Time
}

func (l *scheduleLamp) PushSchedule(_ context.Context, schedule domain.Schedule, manual domain.Channels, mode contracts.LampMode, at time.Time) error {
	l.writes++
	l.at = at
	l.mu.Lock()
	defer l.mu.Unlock()
	l.state.Schedule, l.state.Manual, l.state.AutoMode = schedule, manual, mode == contracts.LampAuto
	return nil
}

func TestPhysicalScheduleExplicitWriteAndIndependentReadback(t *testing.T) {
	saved := knownSnapshot()
	physical := saved.Config.BaseSchedule
	physical[12].Channels[0]++
	clock := &auditClock{now: time.Date(2026, 12, 14, 12, 34, 56, 0, time.FixedZone("fixture", 3600)), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
	lamp := &scheduleLamp{testLamp: testLamp{state: domain.LampSnapshot{Model: saved.Config.Model, Schedule: physical, AutoMode: true}}}
	store := &testStore{snap: saved, exists: true}
	app := newAuditApp(t, saved, clock, lamp, store)
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	defer stopTestApp(t, app)
	read := func() map[string]any {
		t.Helper()
		value, err := app.Command(context.Background(), "lamp.schedule.read", nil)
		if err != nil {
			t.Fatal(err)
		}
		return serviceMap(t, value)
	}
	revisions := read()
	if revisions["matches_saved"] != false || revisions["physical"].(lampSchedule).Rows[12][2] != int(physical[12].Channels[0]) {
		t.Fatalf("read returned controller state instead of the physical schedule: %+v", revisions)
	}
	body := make(map[string]json.RawMessage)
	for _, field := range []string{"saved_digest", "physical_digest"} {
		body[field], _ = json.Marshal(revisions[field])
	}
	if _, err := app.Command(context.Background(), "lamp.schedule.write", body); err == nil {
		t.Fatal("write did not require UTC clock confirmation")
	}
	body["confirm_utc_clock_write"] = json.RawMessage("true")
	previous := body["physical_digest"]
	body["physical_digest"], _ = json.Marshal(revisions["saved_digest"])
	if _, err := app.Command(context.Background(), "lamp.schedule.write", body); err == nil {
		t.Fatal("write did not reject stale physical revision")
	}
	body["physical_digest"] = previous
	result, err := app.Command(context.Background(), "lamp.schedule.write", body)
	if err != nil {
		t.Fatal(err)
	}
	if got := serviceMap(t, result); got["sent"] != true || got["acknowledged"] != false {
		t.Fatalf("write overstated evidence: %+v", got)
	}
	if read()["matches_saved"] != true || lamp.writes != 1 || lamp.at.Format("15:04:05 MST") != "11:34:56 UTC" {
		t.Fatalf("unexpected physical result: writes=%d clock=%v", lamp.writes, lamp.at)
	}
	if _, saves := store.saved(); saves != 0 {
		t.Fatalf("physical operations modified local storage %d times", saves)
	}
}
