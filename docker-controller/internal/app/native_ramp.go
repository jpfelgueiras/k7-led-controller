package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/automation"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

const nativeRampDailyLimit = 720

func (a *Application) nativeRampEnabled() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.snapshot.NativeRamp != nil
}

func rampStatus(snapshot domain.Snapshot) map[string]any {
	result := map[string]any{
		"active": snapshot.Runtime.SmoothRampActive, "consent": snapshot.Runtime.RampConsent,
		"interval_minutes": snapshot.Config.RampMinutes(), "native_auto": false,
	}
	if ramp := snapshot.NativeRamp; ramp != nil {
		result["native_auto"] = true
		result["recovery_pending"] = ramp.Pending != nil || ramp.Stopping || ramp.Conflict != ""
		result["conflict"] = ramp.Conflict
		result["stopping"] = ramp.Stopping
		result["attempts"] = ramp.Attempts
		for hour, row := range ramp.Original.Schedule {
			if row != ramp.Expected[hour] {
				result["temporary_hour"] = hour
			}
			if ramp.Pending != nil && row != ramp.Pending[hour] {
				result["pending_hour"] = hour
			}
		}
	}
	return result
}

func (a *Application) nativeRampCommand(ctx context.Context, body map[string]json.RawMessage, stop bool) (any, error) {
	var consent, clockWrite bool
	var savedDigest, physicalDigest string
	if !stop && (decodeObject(body, "consent", &consent) != nil || !consent ||
		decodeObject(body, "confirm_utc_clock_write", &clockWrite) != nil || !clockWrite ||
		decodeObject(body, "saved_digest", &savedDigest) != nil || len(savedDigest) != 64 ||
		decodeObject(body, "physical_digest", &physicalDigest) != nil || len(physicalDigest) != 64) {
		return nil, apiInvalid(errors.New("native ramp requires reviewed revisions and consent to repeated schedule and UTC clock writes"))
	}
	a.mu.RLock()
	started, generation := a.started, a.generation
	a.mu.RUnlock()
	if !started {
		return nil, apiUnavailable(errors.New("lamp command owner not running"))
	}
	ctx, cancel := context.WithTimeout(ctx, 14*time.Second)
	defer cancel()
	err := a.submitLampCommand(ctx, queuedOutput{kind: commandScheduleWrite, generation: generation,
		scheduleWrite: func(request context.Context, generation uint64) error {
			request, detach, finish := contextWithApplication(request, a.ctx)
			defer detach()
			defer finish()
			if stop {
				return a.nativeRampStep(request, true, true)
			}
			return a.startNativeRamp(request, generation, savedDigest, physicalDigest)
		},
	})
	if err != nil {
		return nil, apiUnavailable(err)
	}
	return a.Get(ctx, "ramp")
}

func (a *Application) startNativeRamp(ctx context.Context, generation uint64, savedDigest, physicalDigest string) error {
	a.outputPolicyMu.Lock()
	defer a.outputPolicyMu.Unlock()
	a.mutationMu.Lock()
	defer a.mutationMu.Unlock()
	a.mu.RLock()
	current := a.snapshot
	changed := a.generation != generation || a.preview != nil
	a.mu.RUnlock()
	if changed || current.NativeRamp != nil {
		return errors.New("ramp or settings changed; review again")
	}
	if err := current.ValidateNativeRamp(); err != nil {
		return err
	}
	saved := lampScheduleData(current.Config.Model, true, current.Config.BaseSchedule, current.ManualChannels)
	if saved.digest() != savedDigest {
		return errors.New("saved schedule changed; review again")
	}
	state, err := a.readRampState(ctx)
	if err != nil {
		return err
	}
	if !state.AutoMode || state.Model != current.Config.Model || state.Schedule != current.Config.BaseSchedule ||
		lampScheduleData(state.Model, true, state.Schedule, state.Manual).digest() != physicalDigest {
		return errors.New("native ramp requires unchanged physical Auto matching the saved schedule and model")
	}
	now := a.clock.Now().UTC()
	if a.currentClockStatus(now).Validity != contracts.ClockValid {
		return errors.New("native ramp requires a trusted UTC clock")
	}
	current.NativeRamp = &domain.NativeRamp{
		Original: domain.NativeRestoreTarget{Model: state.Model, Schedule: state.Schedule, Manual: state.Manual},
		LampName: state.Name,
		Expected: state.Schedule, AttemptDay: now.Format(time.DateOnly),
	}
	return a.persistSnapshotLocked(ctx, current)
}

func (a *Application) readRampState(ctx context.Context) (domain.LampSnapshot, error) {
	started := a.clock.Now()
	state, err := a.lamp.ReadState(ctx)
	if err != nil {
		a.recordLampError(err)
		a.setPhysicalStale(true)
		return state, fmt.Errorf("native ramp read failed: %w", err)
	}
	now := a.clock.Now()
	if state.ObservedAt.Before(started) || state.ObservedAt.After(now) || now.Sub(state.ObservedAt) > 10*time.Second {
		a.setPhysicalStale(true)
		return state, errors.New("native ramp readback is stale")
	}
	a.setPhysicalReadback(state)
	a.refreshTransportStatus()
	return state, nil
}

func (a *Application) nativeRampStep(ctx context.Context, stop, explicit bool) error {
	a.outputPolicyMu.Lock()
	defer a.outputPolicyMu.Unlock()
	a.mutationMu.Lock()
	defer a.mutationMu.Unlock()
	a.mu.RLock()
	current := a.snapshot
	a.mu.RUnlock()
	if current.NativeRamp == nil {
		return nil
	}
	journal := *current.NativeRamp
	if !explicit && journal.Conflict != "" {
		return errors.New(journal.Conflict)
	}
	save := func() error {
		copyJournal := journal
		current.NativeRamp = &copyJournal
		return a.persistSnapshotLocked(ctx, current)
	}
	pause := func(reason error) error {
		journal.Conflict = reason.Error()
		return errors.Join(reason, save())
	}
	if stop && !journal.Stopping {
		journal.Stopping = true
		if err := save(); err != nil {
			return err
		}
	}
	state, err := a.readRampState(ctx)
	if err != nil {
		return err
	}
	now := a.clock.Now().UTC()
	day := now.Format(time.DateOnly)
	if a.currentClockStatus(now).Validity != contracts.ClockValid || day < journal.AttemptDay {
		return errors.New("native ramp requires a trusted, non-regressing UTC clock")
	}
	if day > journal.AttemptDay {
		journal.AttemptDay, journal.Attempts = day, 0
	}
	if !explicit && journal.Pending != nil && *journal.Pending != state.Schedule &&
		!(journal.Stopping && state.Schedule == journal.Original.Schedule) {
		return pause(errors.New("unverified native ramp write; review the lamp before stopping"))
	}
	write, err := automation.PlanNativeRamp(&journal, state, now, journal.Stopping, nativeRampDailyLimit)
	if err != nil {
		return pause(err)
	}
	if write {
		if err := save(); err != nil {
			return err
		}
		at := a.clock.Now().UTC()
		if ctx.Err() != nil || at.Before(now) || at.Truncate(time.Hour) != now.Truncate(time.Hour) ||
			at.Sub(state.ObservedAt) > 10*time.Second || a.currentClockStatus(at).Validity != contracts.ClockValid {
			return errors.New("native ramp dispatch expired; review pending state")
		}
		a.setPhysicalStale(true)
		a.markOutputUnknown()
		writeErr := a.lamp.PushSchedule(ctx, *journal.Pending, journal.Original.Manual, contracts.LampAuto, at)
		observed, readErr := a.readRampState(ctx)
		if readErr != nil {
			return errors.Join(writeErr, readErr)
		}
		if observed.Name != journal.LampName || !observed.AutoMode || observed.Model != journal.Original.Model ||
			observed.Manual != journal.Original.Manual || observed.Schedule != *journal.Pending {
			return pause(errors.New("native ramp readback differs; review the lamp before stopping"))
		}
		journal.Expected, journal.Pending = observed.Schedule, nil
	}
	if journal.Stopping {
		current.NativeRamp = nil
		return a.persistSnapshotLocked(ctx, current)
	}
	if journal != *current.NativeRamp {
		return save()
	}
	return nil
}

func (a *Application) runNativeRampTick(interval time.Duration) time.Time {
	ctx, cancel := context.WithTimeout(a.ctx, 14*time.Second)
	defer cancel()
	err := a.nativeRampStep(ctx, false, false)
	now := a.clock.Now().UTC()
	next := now.Truncate(interval).Add(interval)
	a.mu.RLock()
	journal := a.snapshot.NativeRamp
	a.mu.RUnlock()
	if journal == nil {
		return time.Time{}
	}
	status := contracts.AutomationStatus{Running: true, CurrentMode: "native_ramp", LastEvaluatedAt: &now}
	if err != nil {
		a.log.Warn("native ramp deferred", "error", err)
		status.LastError = err.Error()
		if !a.transportConnected() {
			next = time.Time{}
		} else if retry := now.Add(time.Minute); retry.Before(next) {
			next = retry
		}
	}
	if !next.IsZero() && journal.Conflict == "" {
		status.NextEvaluationAt = &next
	}
	a.statusMu.Lock()
	a.automationStatus = status
	a.output.Unknown = true
	if err == nil {
		a.output.Desired = journal.Expected[now.Hour()].Channels
		a.output.DesiredAt = now
	}
	a.statusMu.Unlock()
	return next
}

func (a *Application) shutdownNativeRamp() {
	if !a.nativeRampEnabled() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	if err := a.nativeRampStep(ctx, true, false); err != nil {
		a.log.Warn("native ramp restoration pending at shutdown", "error", err)
	}
}
