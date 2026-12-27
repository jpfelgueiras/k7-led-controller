package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/automation"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

type lunarActionSpy struct {
	engine automation.Engine
	starts int
	stops  int
}

func (s *lunarActionSpy) Evaluate(input contracts.AutomationInput) (contracts.AutomationResult, error) {
	return s.engine.Evaluate(input)
}

func (s *lunarActionSpy) StartLunar(input contracts.AutomationInput) (automation.LunarActionResult, error) {
	s.starts++
	return s.engine.StartLunar(input)
}

func (s *lunarActionSpy) StopLunar(input contracts.AutomationInput) (automation.LunarActionResult, error) {
	s.stops++
	return s.engine.StopLunar(input)
}

func TestRestoreMigratesESP32BackupState(t *testing.T) {
	initial := defaultSnapshot("Europe/Lisbon")
	initial.Config.Model = domain.ModelPro
	store := &testStore{snap: initial, exists: true}
	app := newTestApplication(t, store, &testLamp{status: contracts.TransportStatus{Connection: contracts.ConnectionUnknown}})
	body := json.RawMessage(fmt.Sprintf(`{
		"kind":"k7controller_backup","schema":1,
		"controller":{"device":"k7pro"},
		"state":{"schedule":%s,"manual":[1,2,3,4,5,6],"auto_mode":false,"master_brightness":125,"schedule_shift_minutes":30,"feed_duration":20,"feed_intensity":75,"maintenance_duration":45,"maintenance_intensity":65,"ramp":true,"ramp_consent":true,"lunar":true},
		"lunar":{"enabled":true,"start":"18:30","end":"06:30","clamp_start":"18:00","clamp_end":"08:00","max_intensity":15,"day_threshold":2,"track_moonrise":false},
		"siesta":{"enabled":true,"start":"13:00","duration_mins":90,"intensity":25},
		"profiles":{"Evening":{"schedule":[]}}
	}`, encodedSchedule(24)))
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	if _, err := app.restoreBackup(context.Background(), decoded); err != nil {
		t.Fatal(err)
	}
	got, _ := store.saved()
	if !got.ScheduleKnown || got.Config.Model != domain.ModelPro || got.Config.MasterBrightness != 125 || got.Config.ScheduleShiftMinutes != 30 {
		t.Fatalf("restored ESP32 backup config = %+v", got)
	}
	if got.Config.OutputPolicy != domain.OutputNative || got.Runtime.ManualOutput != nil || got.Runtime.SmoothRampActive || got.Runtime.RampConsent || got.Runtime.LunarActive || !got.Runtime.LunarStopped {
		t.Fatalf("backup import resumed live output/effects: config=%+v runtime=%+v", got.Config, got.Runtime)
	}
	if got.Config.TimedModes.FeedDurationMinutes != 20 || got.Config.TimedModes.FeedIntensity != 75 || got.Config.TimedModes.MaintenanceDurationMinutes != 45 || got.Config.TimedModes.MaintenanceIntensity != 65 {
		t.Fatalf("restored ESP32 timed-mode defaults = %+v", got.Config.TimedModes)
	}
	if !got.Config.Lunar.Enabled || !got.Config.Siesta.Enabled || len(got.Profiles) != 1 {
		t.Fatalf("restored ESP32 effect/profile state = %+v profiles=%v", got.Config, got.Profiles)
	}
}

func TestRestoreRejectsCrossModelBackupBeforePersistence(t *testing.T) {
	initial := defaultSnapshot("Europe/Lisbon")
	store := &testStore{snap: initial, exists: true}
	app := newTestApplication(t, store, &testLamp{status: contracts.TransportStatus{Connection: contracts.ConnectionUnknown}})
	body := json.RawMessage(fmt.Sprintf(`{
		"kind":"k7controller_backup","schema":1,
		"controller":{"device":"k7pro"},
		"state":{"schedule":%s,"manual":[1,2,3,4,5,6]}
	}`, encodedSchedule(24)))
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	if _, err := app.restoreBackup(context.Background(), decoded); err == nil {
		t.Fatal("cross-model backup was accepted without explicit reconciliation")
	}
	after, saves := store.saved()
	if saves != 0 || after.Config.Model != domain.ModelMini || after.ScheduleKnown {
		t.Fatalf("rejected backup changed persisted state: saves=%d snapshot=%+v", saves, after)
	}
}

func TestRestoreMigratesPCBridgeSchemaOneBackup(t *testing.T) {
	store := &testStore{}
	app := newTestApplication(t, store, &testLamp{status: contracts.TransportStatus{Connection: contracts.ConnectionUnknown}})
	body := json.RawMessage(fmt.Sprintf(`{
		"kind":"k7_pc_bridge_backup","schema":1,
		"config":{"host":"192.168.4.1","port":8266,"device":"k7mini"},
		"state":{"mode":"manual","manual":[11,22,33,0,0,0],"schedule":%s,"active_preset":"reef","schedule_shift_minutes":-15,"master_brightness":80,
		"siesta":{"enabled":true,"start":"12:00","duration_mins":60,"intensity":20},
		"lunar":{"enabled":true,"active":false,"start":"19:00","end":"05:00","clamp_start":"18:00","clamp_end":"07:00","max_intensity":12,"day_threshold":3,"track_moonrise":true}},
		"profiles":{"Day":{"schedule":[]}}
	}`, encodedSchedule(24)))
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	if _, err := app.restoreBackup(context.Background(), decoded); err != nil {
		t.Fatal(err)
	}
	got, _ := store.saved()
	if got.Config.Model != domain.ModelMini || got.Config.MasterBrightness != 80 || got.Config.ScheduleShiftMinutes != -15 || got.Config.ActivePreset != "reef" {
		t.Fatalf("restored PC Bridge config = %+v", got.Config)
	}
	if got.Config.OutputPolicy != domain.OutputNative || got.Runtime.ManualOutput != nil || got.Runtime.LunarActive || !got.Runtime.LunarStopped {
		t.Fatalf("restored PC Bridge runtime = %+v", got.Runtime)
	}
	if !got.Config.Siesta.Enabled || !got.Config.Lunar.Enabled || len(got.Profiles) != 1 {
		t.Fatalf("restored PC Bridge effect/profile state = %+v profiles=%v", got.Config, got.Profiles)
	}
}

func TestRestoreRejectsIncompleteBackupWithoutChangingSavedSchedule(t *testing.T) {
	before := knownSnapshot()
	store := &testStore{snap: before, exists: true}
	app := newTestApplication(t, store, &testLamp{})
	body := json.RawMessage(fmt.Sprintf(`{"kind":"k7controller_backup","schema":1,"state":{"schedule":%s,"manual":[0,0,0,0,0,0]}}`, encodedSchedule(23)))
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatal(err)
	}
	if _, err := app.restoreBackup(context.Background(), decoded); err == nil {
		t.Fatal("incomplete backup was accepted")
	}
	after, saves := store.saved()
	if saves != 0 || after.Config.BaseSchedule != before.Config.BaseSchedule {
		t.Fatal("rejected backup modified persisted schedule")
	}
}

func TestStateAndBackupEncodeManualChannelsAsJSONNumbers(t *testing.T) {
	snapshot := knownSnapshot()
	snapshot.ManualChannels = domain.Channels{11, 22, 33, 0, 0, 0}
	app := newTestApplication(t, &testStore{snap: snapshot, exists: true}, &testLamp{})
	for _, resource := range []string{"state", "backup"} {
		t.Run(resource, func(t *testing.T) {
			value, err := app.Get(context.Background(), resource)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			var outer map[string]json.RawMessage
			if err := json.Unmarshal(encoded, &outer); err != nil {
				t.Fatal(err)
			}
			manual := outer["manual"]
			if resource == "backup" {
				var backup map[string]json.RawMessage
				if err := json.Unmarshal(encoded, &backup); err != nil {
					t.Fatal(err)
				}
				var state map[string]json.RawMessage
				if err := json.Unmarshal(backup["state"], &state); err != nil {
					t.Fatal(err)
				}
				manual = state["manual"]
			}
			var channels []int
			if err := json.Unmarshal(manual, &channels); err != nil {
				t.Fatalf("manual channels were not a JSON number array: %s (%v)", manual, err)
			}
			if len(channels) != domain.ChannelCount || channels[0] != 11 || channels[1] != 22 || channels[2] != 33 {
				t.Fatalf("unexpected manual channel values: %v", channels)
			}
		})
	}
}

func TestBackupExportsFirmwareStateFields(t *testing.T) {
	snapshot := knownSnapshot()
	snapshot.Config.Model = domain.ModelPro
	manual := domain.Channels{1, 2, 3, 4, 5, 6}
	snapshot.ManualChannels = manual
	snapshot.Runtime.ManualOutput = &manual
	snapshot.Runtime.SmoothRampActive = true
	snapshot.Runtime.RampConsent = true
	snapshot.Runtime.LunarActive = true
	snapshot.Config.MasterBrightness = 145
	snapshot.Config.TimedModes.FeedDurationMinutes = 20
	snapshot.Config.TimedModes.FeedIntensity = 75
	snapshot.Config.TimedModes.MaintenanceDurationMinutes = 45
	snapshot.Config.TimedModes.MaintenanceIntensity = 65
	app := newTestApplication(t, &testStore{snap: snapshot, exists: true}, &testLamp{})
	value, err := app.Get(context.Background(), "backup")
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var outer map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &outer); err != nil {
		t.Fatal(err)
	}
	var state map[string]any
	if err := json.Unmarshal(outer["state"], &state); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{
		"auto_mode": false, "master_brightness": float64(145), "ramp": true,
		"ramp_consent": true, "lunar": true, "feed_duration": float64(20),
		"feed_intensity": float64(75), "maintenance_duration": float64(45), "maintenance_intensity": float64(65),
	} {
		if state[key] != want {
			t.Errorf("backup state %s = %v, want %v", key, state[key], want)
		}
	}
}

func TestLunarStatusIncludesSharedUIPhaseAndWindowFields(t *testing.T) {
	snapshot := knownSnapshot()
	snapshot.Runtime.LunarActive = true
	snapshot.Config.Lunar = domain.LunarSettings{Enabled: true, Start: "18:30", End: "06:30", ClampStart: "18:00", ClampEnd: "08:00", MaxIntensity: 15, DayThreshold: 2}
	app := newTestApplication(t, &testStore{snap: snapshot, exists: true}, &testLamp{})
	value, err := app.Get(context.Background(), "lunar")
	if err != nil {
		t.Fatal(err)
	}
	status := value.(map[string]any)
	for _, key := range []string{"phase", "illumination", "phase_name", "effective_start", "effective_end", "shift_minutes"} {
		if _, ok := status[key]; !ok {
			t.Errorf("Lunar status omitted shared-UI field %q", key)
		}
	}
	if status["active"] != true || status["phase_name"] == "" {
		t.Fatalf("Lunar status did not describe active cycle: %+v", status)
	}
}

func TestOutputStatusEncodesChannelArraysAndUnknownState(t *testing.T) {
	snapshot := knownSnapshot()
	app := newTestApplication(t, &testStore{snap: snapshot, exists: true}, &testLamp{})
	attempted := domain.Channels{11, 22, 33, 0, 0, 0}
	attemptedAt := time.Now()
	app.statusMu.Lock()
	app.output.LastAttempted = &attempted
	app.output.LastAttemptAt = &attemptedAt
	app.output.Unknown = true
	app.output.Desired = domain.Channels{1, 2, 3, 4, 5, 6}
	app.statusMu.Unlock()
	value, err := app.Get(context.Background(), "output")
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var status map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &status); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string][]int{"target": {1, 2, 3, 4, 5, 6}, "sent": {11, 22, 33, 0, 0, 0}} {
		var got []int
		if err := json.Unmarshal(status[key], &got); err != nil {
			t.Fatalf("%s is not a JSON number array: %s (%v)", key, status[key], err)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
	var gotAttemptAt time.Time
	if err := json.Unmarshal(status["last_attempt_at"], &gotAttemptAt); err != nil {
		t.Fatalf("last_attempt_at is not a JSON timestamp: %s (%v)", status["last_attempt_at"], err)
	}
	if !gotAttemptAt.Equal(attemptedAt) {
		t.Errorf("last_attempt_at = %s, want %s", gotAttemptAt, attemptedAt)
	}
	var unknown bool
	if err := json.Unmarshal(status["unknown"], &unknown); err != nil || !unknown {
		t.Fatalf("output status unknown=%t err=%v", unknown, err)
	}
}

func TestBackupRestoreDoesNotResumeLiveOutputOrLunar(t *testing.T) {
	for _, active := range []bool{true, false} {
		t.Run(fmt.Sprintf("active_%t", active), func(t *testing.T) {
			store := &testStore{}
			engine := &lunarActionSpy{engine: automation.New()}
			app, err := New(context.Background(), appConfig(t), Options{Lamp: &testLamp{}, Store: store, Engine: engine, ClockStatus: trustedTestClock{}})
			if err != nil {
				t.Fatal(err)
			}
			body := json.RawMessage(fmt.Sprintf(`{
				"kind":"k7controller_backup","schema":1,
				"state":{"schedule":%s,"manual":[0,0,0,0,0,0],"auto_mode":true,"lunar":%t,"ramp_interval_minutes":5},
				"lunar":{"enabled":true,"start":"00:00","end":"23:59","clamp_start":"00:00","clamp_end":"23:59","max_intensity":15,"day_threshold":100,"track_moonrise":false}
			}`, encodedSchedule(24), active))
			var decoded map[string]json.RawMessage
			if err := json.Unmarshal(body, &decoded); err != nil {
				t.Fatal(err)
			}
			if _, err := app.restoreBackup(context.Background(), decoded); err != nil {
				t.Fatal(err)
			}
			if engine.starts != 0 || engine.stops != 0 {
				t.Fatalf("backup import called Lunar actions: StartLunar=%d StopLunar=%d", engine.starts, engine.stops)
			}
			got, _ := store.saved()
			if got.Config.RampMinutes() != 5 {
				t.Fatal("backup lost the saved ramp interval")
			}
			if got.Runtime.LunarActive || !got.Runtime.LunarStopped || got.Runtime.ManualOutput != nil || got.Runtime.SmoothRampActive || got.Runtime.RampConsent {
				t.Fatalf("backup import resumed active runtime state %t: %+v", active, got.Runtime)
			}
		})
	}
}

func TestBackupRestoreRequiresNativeIdleOperation(t *testing.T) {
	backup := json.RawMessage(fmt.Sprintf(`{"kind":"k7controller_backup","schema":1,"state":{"schedule":%s,"manual":[0,0,0,0,0,0]}}`, encodedSchedule(24)))
	var decoded map[string]json.RawMessage
	if err := json.Unmarshal(backup, &decoded); err != nil {
		t.Fatal(err)
	}
	manual := domain.Channels{1, 2, 3, 0, 0, 0}
	now := time.Now()
	cases := map[string]func(*domain.Snapshot){
		"managed policy": func(s *domain.Snapshot) { s.Config.OutputPolicy = domain.OutputManaged },
		"manual output":  func(s *domain.Snapshot) { s.Runtime.ManualOutput = &manual },
		"timed mode": func(s *domain.Snapshot) {
			s.Runtime.TimedMode = &domain.TimedMode{Kind: domain.ModeFeed, StartedAt: now, ExpiresAt: now.Add(time.Hour), Intensity: 10}
		},
		"pending native restoration": func(s *domain.Snapshot) {
			s.Runtime.NativeRestoreTarget = &domain.NativeRestoreTarget{Model: s.Config.Model, Schedule: s.Config.BaseSchedule, Manual: s.ManualChannels}
			s.Runtime.NativeRestorePending = true
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			initial := defaultSnapshot("Europe/Lisbon")
			initial.ScheduleKnown = true
			mutate(&initial)
			store := &testStore{snap: initial, exists: true}
			lamp := &testLamp{status: contracts.TransportStatus{Connection: contracts.ConnectionConnected}}
			app := newTestApplication(t, store, lamp)
			if _, err := app.restoreBackup(context.Background(), decoded); err == nil {
				t.Fatal("backup import was accepted while output was managed or active")
			}
			got, saves := store.saved()
			if saves != 0 || got.Config.OutputPolicy != initial.Config.OutputPolicy || got.Runtime != initial.Runtime {
				t.Fatalf("rejected import changed state: saves=%d initial=%+v got=%+v", saves, initial, got)
			}
			if len(lamp.sets) != 0 {
				t.Fatalf("rejected import sent manual output: %v", lamp.sets)
			}
		})
	}
}

func encodedSchedule(rows int) string {
	values := make([]string, rows)
	for i := range values {
		values[i] = fmt.Sprintf("[%d,0,10,20,30,0,0,0]", i)
	}
	return "[" + strings.Join(values, ",") + "]"
}
