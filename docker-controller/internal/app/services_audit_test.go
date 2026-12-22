package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/api"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

func TestRampIntervalPersistsWithoutChangingActiveRamp(t *testing.T) {
	snapshot := knownSnapshot()
	snapshot.Runtime.SmoothRampActive = true
	snapshot.Runtime.RampConsent = true
	store := &testStore{snap: snapshot, exists: true}
	app := newTestApplication(t, store, &testLamp{})
	ctx := context.Background()
	for _, raw := range []string{"0", "null", "-1", "3", "2.5", "60", `"5"`} {
		if _, err := app.Update(ctx, "config", map[string]json.RawMessage{"ramp_interval_minutes": json.RawMessage(raw)}); !errors.Is(err, api.ErrInvalid) {
			t.Fatalf("interval %s: %v", raw, err)
		}
	}
	if _, err := app.Update(ctx, "config", map[string]json.RawMessage{"ramp_interval_minutes": json.RawMessage("15")}); err != nil {
		t.Fatal(err)
	}
	saved, saves := store.saved()
	if saves != 1 || saved.Config.RampMinutes() != 15 || !saved.Runtime.SmoothRampActive || !saved.Runtime.RampConsent {
		t.Fatal("expected one interval change with active ramp and consent preserved")
	}
	restarted := newTestApplication(t, store, &testLamp{})
	result, err := restarted.Get(ctx, "ramp")
	if err != nil || serviceMap(t, result)["interval_minutes"] != 15 {
		t.Fatalf("interval missing after restart: %v %v", result, err)
	}
}

type fixedClockStatus struct{ status contracts.ClockStatus }

func (c fixedClockStatus) Now() time.Time { return time.Now() }

func (c fixedClockStatus) Status() contracts.ClockStatus { return c.status }

type mutableClockStatus struct {
	mu       sync.RWMutex
	validity contracts.ClockValidity
}

func (c *mutableClockStatus) Now() time.Time { return time.Now() }
func (c *mutableClockStatus) Status() contracts.ClockStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return contracts.ClockStatus{Validity: c.validity}
}
func (c *mutableClockStatus) Set(validity contracts.ClockValidity) {
	c.mu.Lock()
	c.validity = validity
	c.mu.Unlock()
}

func TestClockSyncRequiresTrustedTimeAndUsesCommandOwner(t *testing.T) {
	store := &testStore{snap: knownSnapshot(), exists: true}
	clock := &mutableClockStatus{validity: contracts.ClockUnknown}
	setGate := make(chan struct{})
	lamp := &testLamp{state: domain.LampSnapshot{Model: domain.ModelMini}, setGate: setGate}
	app, err := New(context.Background(), appConfig(t), Options{Lamp: lamp, Store: store, Clock: clock, ClockStatus: clock})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Command(context.Background(), "time", nil); err == nil {
		t.Fatal("time sync succeeded while the host clock was unknown")
	}
	lamp.mu.Lock()
	if len(lamp.syncTimes) != 0 {
		lamp.mu.Unlock()
		t.Fatal("untrusted time reached the lamp")
	}
	lamp.status.Connection = contracts.ConnectionConnected
	lamp.setStarted = make(chan struct{}, 1)
	lamp.mu.Unlock()

	clock.Set(contracts.ClockValid)
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	defer stopTestApp(t, app)
	select {
	case <-lamp.setStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("lighting command did not enter the command owner")
	}
	syncDone := make(chan error, 1)
	go func() { syncDone <- app.SyncClock(context.Background()) }()
	time.Sleep(50 * time.Millisecond)
	lamp.mu.Lock()
	syncCountWhileBlocked := len(lamp.syncTimes)
	lamp.mu.Unlock()
	if syncCountWhileBlocked != 0 {
		t.Fatal("clock sync bypassed a blocked lighting command")
	}
	clock.Set(contracts.ClockInvalid)
	close(setGate)
	select {
	case err := <-syncDone:
		if err == nil {
			t.Fatal("clock sync reached the lamp after trust was revoked while queued")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("queued clock sync did not observe revoked trust")
	}
	clock.Set(contracts.ClockValid)
	if err := app.SyncClock(context.Background()); err != nil {
		t.Fatalf("trusted clock sync failed: %v", err)
	}
	lamp.mu.Lock()
	defer lamp.mu.Unlock()
	if len(lamp.syncTimes) != 1 {
		t.Fatalf("expected one serialized clock sync, got %d", len(lamp.syncTimes))
	}
}

func serviceBody(t *testing.T, value string) map[string]json.RawMessage {
	t.Helper()
	var body map[string]json.RawMessage
	if err := json.Unmarshal([]byte(value), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func serviceMap(t *testing.T, value any) map[string]any {
	t.Helper()
	got, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("expected object response, got %T", value)
	}
	return got
}

func TestServiceTimeDependentStatusIsUnavailableWithoutTrustedClock(t *testing.T) {
	snapshot := knownSnapshot()
	app := newTestApplication(t, &testStore{snap: snapshot, exists: true}, &testLamp{})
	app.clockStatusProvider = fixedClockStatus{contracts.ClockStatus{Validity: contracts.ClockUnknown, Fault: "trusted clock check pending"}}
	app.refreshClockStatus(app.clock.Now())

	for _, resource := range []string{"lunar", "seasonal", "siesta", "acclimation"} {
		t.Run(resource, func(t *testing.T) {
			value, err := app.Get(context.Background(), resource)
			if err != nil {
				t.Fatal(err)
			}
			got := serviceMap(t, value)
			if got["status_available"] != false || got["clock_valid"] != false || got["clock_fault"] != "trusted clock check pending" {
				t.Fatalf("untrusted clock status not surfaced: %#v", got)
			}
			for _, key := range []string{"phase", "illumination", "current_shift_minutes", "current_percent", "days_remaining", "active"} {
				if value, exists := got[key]; exists && value != nil {
					t.Errorf("%s reports current %s during clock fault: %#v", resource, key, value)
				}
			}
		})
	}
	value, err := app.Get(context.Background(), "output")
	if err != nil {
		t.Fatal(err)
	}
	output := serviceMap(t, value)
	if output["has_target"] != false || output["unknown"] != true || output["actual_known"] != false || output["last_write_ok"] != false {
		t.Fatalf("output status made an unsupported current-output claim: %#v", output)
	}
}

func TestAutomationInputCarriesValidatedClockStatus(t *testing.T) {
	app := newTestApplication(t, &testStore{}, &testLamp{})
	input := app.automationInput(time.Now())
	if input.Clock.Validity != contracts.ClockValid {
		t.Fatalf("automation input clock = %#v, want valid", input.Clock)
	}
}

func TestServiceRejectsInvalidMiniChannelsAndModelChangeWithoutReconciliation(t *testing.T) {
	store := &testStore{}
	app := newTestApplication(t, store, &testLamp{})
	_, err := app.Command(context.Background(), "hand", serviceBody(t, `{"channels":[10,20,30,1,2,3]}`))
	if !errors.Is(err, api.ErrInvalid) {
		t.Fatalf("Mini accepted nonzero unused channels: %v", err)
	}
	_, err = app.Update(context.Background(), "config", serviceBody(t, `{"device":"k7pro"}`))
	if !errors.Is(err, api.ErrInvalid) {
		t.Fatalf("model change without reconciliation = %v", err)
	}
	if _, saves := store.saved(); saves != 0 {
		t.Fatalf("rejected updates persisted %d times", saves)
	}
}

func TestProfileQuotasAndModelValidationRejectBeforePersistence(t *testing.T) {
	t.Run("UTF-8 name length", func(t *testing.T) {
		store := &testStore{}
		app := newTestApplication(t, store, &testLamp{})
		body := serviceBody(t, `{"device":"k7mini","schedule":[],"manual":[0,0,0,0,0,0]}`)
		name, _ := json.Marshal(strings.Repeat("é", 65))
		body["name"] = name
		if _, err := app.Command(context.Background(), "profiles.save", body); !errors.Is(err, api.ErrInvalid) {
			t.Fatalf("oversized UTF-8 name error = %v", err)
		}
		if _, saves := store.saved(); saves != 0 {
			t.Fatalf("invalid profile persisted %d times", saves)
		}
	})

	t.Run("model-specific channels", func(t *testing.T) {
		store := &testStore{}
		app := newTestApplication(t, store, &testLamp{})
		if _, err := app.Command(context.Background(), "profiles.save", serviceBody(t, `{"name":"bad","device":"k7mini","manual":[1,2,3,4,0,0]}`)); !errors.Is(err, api.ErrInvalid) {
			t.Fatalf("invalid Mini profile error = %v", err)
		}
		if _, saves := store.saved(); saves != 0 {
			t.Fatalf("invalid model profile persisted %d times", saves)
		}
	})

	t.Run("profile count", func(t *testing.T) {
		snapshot := knownSnapshot()
		snapshot.Profiles = make(map[string]json.RawMessage, maxProfileCount)
		for i := 0; i < maxProfileCount; i++ {
			snapshot.Profiles[fmt.Sprintf("p-%03d", i)] = json.RawMessage(`{"schedule":[]}`)
		}
		store := &testStore{snap: snapshot, exists: true}
		app := newTestApplication(t, store, &testLamp{})
		if _, err := app.Command(context.Background(), "profiles.save", serviceBody(t, `{"name":"overflow","device":"k7mini"}`)); !errors.Is(err, api.ErrInvalid) {
			t.Fatalf("profile quota error = %v", err)
		}
		if _, saves := store.saved(); saves != 0 {
			t.Fatalf("over-quota profile persisted %d times", saves)
		}
	})
}

func TestPersistenceFailureIsNotReportedAsInvalidInput(t *testing.T) {
	store := &testStore{lastErr: errors.New("disk full")}
	app := newTestApplication(t, store, &testLamp{})
	_, err := app.Update(context.Background(), "master", serviceBody(t, `{"value":80}`))
	if !errors.Is(err, api.ErrUnavailable) {
		t.Fatalf("storage failure classification = %v, want unavailable", err)
	}
}

func TestRepeatedTimedModeStartDoesNotExtendExpiry(t *testing.T) {
	store := &testStore{snap: knownSnapshot(), exists: true}
	app := newTestApplication(t, store, &testLamp{})
	body := serviceBody(t, `{"duration":10,"intensity":60}`)
	if _, err := app.Command(context.Background(), "feed.start", body); err != nil {
		t.Fatal(err)
	}
	first, saves := store.saved()
	if first.Runtime.TimedMode == nil || saves != 1 {
		t.Fatalf("first start result = mode %v, saves %d", first.Runtime.TimedMode, saves)
	}
	if _, err := app.Command(context.Background(), "feed.start", body); err != nil {
		t.Fatal(err)
	}
	second, saves := store.saved()
	if second.Runtime.TimedMode == nil || !second.Runtime.TimedMode.ExpiresAt.Equal(first.Runtime.TimedMode.ExpiresAt) || saves != 1 {
		t.Fatalf("repeated start changed expiry or persisted: before=%+v after=%+v saves=%d", first.Runtime.TimedMode, second.Runtime.TimedMode, saves)
	}
}

func TestTimedModeStatusReportsSuspensionWithoutWallClockCountdown(t *testing.T) {
	status := &contracts.TimedModeStatus{State: contracts.TimedModeActive, Kind: domain.ModeFeed}
	got := timedModeServiceStatus(status, time.Minute, contracts.ClockStatus{Validity: contracts.ClockInvalid, Fault: "clock invalid"}, domain.ModeFeed, 10, 60)
	if got["state"] != contracts.TimedModeSuspended || got["active"] != nil || got["remaining"] != nil || got["remaining_available"] != false {
		t.Fatalf("timed status fabricated an active countdown: %#v", got)
	}
}

func TestOutputDesiredTargetCanBeKnownWhileLampOutputIsUnknown(t *testing.T) {
	app := newTestApplication(t, &testStore{snap: knownSnapshot(), exists: true}, &testLamp{})
	at := time.Now()
	app.statusMu.Lock()
	app.output.Desired = domain.Channels{1, 2, 3, 0, 0, 0}
	app.automationStatus.LastEvaluatedAt = &at
	app.output.Unknown = true
	app.statusMu.Unlock()
	value, err := app.Get(context.Background(), "output")
	if err != nil {
		t.Fatal(err)
	}
	got := serviceMap(t, value)
	if got["has_target"] != true || got["unknown"] != true || got["actual_known"] != false || got["acknowledged"] != false || got["last_write_ok"] != false {
		t.Fatalf("desired/actual distinction was lost: %#v", got)
	}
}

func TestPreviewServiceReturnsLeaseAndDelegatesCancellation(t *testing.T) {
	lamp := &testLamp{status: contracts.TransportStatus{Connection: contracts.ConnectionConnected}}
	app := newTestApplication(t, &testStore{snap: knownSnapshot(), exists: true}, lamp)
	app.statusMu.Lock()
	app.clockStatus = contracts.ClockStatus{Validity: contracts.ClockValid}
	app.lampStatus = contracts.TransportStatus{Connection: contracts.ConnectionConnected}
	app.statusMu.Unlock()
	value, err := app.Command(context.Background(), "preview", serviceBody(t, `{"channels":[10,20,30,0,0,0],"duration_ms":10000}`))
	if err != nil {
		t.Fatal(err)
	}
	response := value.(map[string]any)
	if response["ok"] != true {
		t.Fatalf("Preview response missing success marker: %#v", response)
	}
	lease := response["preview"].(contracts.PreviewLease)
	if lease.Generation == 0 || !lease.ExpiresAt.After(time.Now()) {
		t.Fatalf("invalid Preview lease: %#v", lease)
	}
	body, _ := json.Marshal(map[string]uint64{"generation": lease.Generation})
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(body, &raw)
	cancelResult, err := app.Command(context.Background(), "preview.cancel", raw)
	if err != nil {
		t.Fatalf("cancel lease: %v", err)
	}
	if cancelResult.(map[string]bool)["cancelled"] != true {
		t.Fatalf("active preview was not reported canceled: %#v", cancelResult)
	}
	if app.preview != nil {
		t.Fatal("cancel service left the app Preview lease active")
	}
}

func TestStalePreviewCancellationDoesNotCancelNewerLease(t *testing.T) {
	lamp := &testLamp{status: contracts.TransportStatus{Connection: contracts.ConnectionConnected}}
	app := newTestApplication(t, &testStore{snap: knownSnapshot(), exists: true}, lamp)
	app.statusMu.Lock()
	app.clockStatus = contracts.ClockStatus{Validity: contracts.ClockValid}
	app.lampStatus = contracts.TransportStatus{Connection: contracts.ConnectionConnected}
	app.statusMu.Unlock()
	first, err := app.Preview(context.Background(), contracts.PreviewRequest{Channels: domain.Channels{10, 20, 30}})
	if err != nil {
		t.Fatal(err)
	}
	second, err := app.Preview(context.Background(), contracts.PreviewRequest{Channels: domain.Channels{20, 30, 40}})
	if err != nil {
		t.Fatal(err)
	}
	if canceled, err := app.CancelPreview(context.Background(), first); err != nil || canceled {
		t.Fatalf("stale cancel = (%t, %v), want (false, nil)", canceled, err)
	}
	if app.preview == nil || app.preview.lease.Generation != second.Generation {
		t.Fatalf("stale cancellation disturbed newer lease: active=%+v want=%+v", app.preview, second)
	}
	if canceled, err := app.CancelPreview(context.Background(), second); err != nil || !canceled {
		t.Fatalf("active cancel = (%t, %v), want (true, nil)", canceled, err)
	}
}

func TestEmptyLegacyProfileScheduleRemainsAccepted(t *testing.T) {
	store := &testStore{}
	app := newTestApplication(t, store, &testLamp{})
	_, err := app.Command(context.Background(), "profiles.save", serviceBody(t, `{"name":"legacy","device":"k7mini","schedule":[]}`))
	if err != nil {
		t.Fatalf("empty optional legacy profile schedule rejected: %v", err)
	}
	snapshot, saves := store.saved()
	if saves != 1 || snapshot.Profiles["legacy"] == nil {
		t.Fatalf("legacy profile was not persisted: saves=%d profiles=%v", saves, snapshot.Profiles)
	}
}

func TestTimedModeCountdownUsesMonotonicDeadline(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	for _, kind := range []domain.TimedModeKind{domain.ModeFeed, domain.ModeMaintenance} {
		t.Run(string(kind), func(t *testing.T) {
			snapshot := knownSnapshot()
			snapshot.Runtime.TimedMode = &domain.TimedMode{Kind: kind, StartedAt: now, ExpiresAt: now.Add(time.Minute), Intensity: 25}
			clock := &auditClock{now: now.Add(15 * time.Second), status: contracts.ClockStatus{Validity: contracts.ClockValid}}
			store := &testStore{snap: snapshot, exists: true}
			lamp := &testLamp{}
			mono := now
			app, err := New(context.Background(), appConfig(t), Options{Lamp: lamp, Store: store, Clock: clock, MonotonicNow: func() time.Time { return mono }})
			if err != nil {
				t.Fatal(err)
			}
			check := func(active bool, seconds int) {
				t.Helper()
				value, err := app.Get(context.Background(), string(kind))
				if err != nil {
					t.Fatal(err)
				}
				got := serviceMap(t, value)
				if got["active"] != active || got["remaining"] != seconds || got["remaining_available"] != true {
					t.Fatalf("unexpected countdown: %#v", got)
				}
			}
			check(true, 45)
			clock.now = clock.now.Add(-time.Hour)
			mono = mono.Add(44*time.Second + 900*time.Millisecond)
			check(true, 1)
			result, err := app.evaluate(clock.Now())
			if err != nil || result.Source != string(kind) {
				t.Fatalf("output did not follow the countdown after a wall-clock step: source=%s err=%v", result.Source, err)
			}
			mono = mono.Add(100 * time.Millisecond)
			check(false, 0)
			if _, saves := store.saved(); saves != 0 || len(lamp.sets) != 0 {
				t.Fatal("reading countdown caused a persistence write or lamp command")
			}
		})
	}
}
