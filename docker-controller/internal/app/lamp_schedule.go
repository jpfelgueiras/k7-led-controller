package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

type lampSchedule struct {
	Model  domain.DeviceModel          `json:"device"`
	Mode   contracts.LampMode          `json:"mode"`
	Manual domain.Channels             `json:"manual"`
	Rows   [domain.ScheduleRows][8]int `json:"schedule"`
}

func lampScheduleData(model domain.DeviceModel, auto bool, schedule domain.Schedule, manual domain.Channels) lampSchedule {
	mode := contracts.LampManual
	if auto {
		mode = contracts.LampAuto
	}
	var rows [domain.ScheduleRows][8]int
	for i, row := range schedule {
		rows[i][0] = int(row.MinuteOfDay / 60)
		rows[i][1] = int(row.MinuteOfDay % 60)
		for j, value := range row.Channels {
			rows[i][j+2] = int(value)
		}
	}
	return lampSchedule{Model: model, Mode: mode, Manual: manual, Rows: rows}
}

func (s lampSchedule) digest() string {
	// All fields have fixed JSON representations without custom marshaling.
	payload, _ := json.Marshal(s)
	return fmt.Sprintf("%x", sha256.Sum256(payload))
}

func (a *Application) readPhysicalSchedule(ctx context.Context) (any, error) {
	a.outputPolicyMu.Lock()
	defer a.outputPolicyMu.Unlock()
	a.mutationMu.Lock()
	defer a.mutationMu.Unlock()
	state, err := a.lamp.ReadState(ctx)
	if err != nil {
		return nil, apiUnavailable(err)
	}
	physical := lampScheduleData(state.Model, state.AutoMode, state.Schedule, state.Manual)
	a.mu.Lock()
	snapshot := a.snapshot
	a.physicalState = &state
	a.physicalStale = false
	a.mu.Unlock()
	saved := lampScheduleData(snapshot.Config.Model, snapshot.Runtime.ManualOutput == nil, snapshot.Config.BaseSchedule, snapshot.ManualChannels)
	result := map[string]any{
		"physical": physical, "physical_digest": physical.digest(), "observed_at": state.ObservedAt,
		"saved": saved, "saved_digest": saved.digest(), "schedule_known": snapshot.ScheduleKnown,
		"matches_saved":       snapshot.ScheduleKnown && physical == saved,
		"restoration_pending": snapshot.Runtime.NativeRestorePending,
	}
	if target := snapshot.Runtime.NativeRestoreTarget; target != nil {
		restore := lampScheduleData(target.Model, true, target.Schedule, target.Manual)
		result["restore_target"] = restore
		result["restore_target_digest"] = restore.digest()
	}
	return result, nil
}

func (a *Application) writePhysicalSchedule(ctx context.Context, body map[string]json.RawMessage) (any, error) {
	ctx, cancel := context.WithTimeout(ctx, 14*time.Second)
	defer cancel()
	var savedDigest, physicalDigest string
	var confirmed bool
	if decodeObject(body, "saved_digest", &savedDigest) != nil || len(savedDigest) != 64 ||
		decodeObject(body, "physical_digest", &physicalDigest) != nil || len(physicalDigest) != 64 ||
		decodeObject(body, "confirm_utc_clock_write", &confirmed) != nil || !confirmed {
		return nil, apiInvalid(errors.New("schedule write requires saved and physical revisions and UTC clock confirmation"))
	}
	a.mu.RLock()
	started, generation := a.started, a.generation
	a.mu.RUnlock()
	if !started {
		return nil, apiUnavailable(errors.New("application is not accepting lamp schedule writes"))
	}
	var writtenAt time.Time
	err := a.submitLampCommand(ctx, queuedOutput{generation: generation, kind: commandScheduleWrite, scheduleWrite: func(ctx context.Context, generation uint64) error {
		ctx, cancel := context.WithCancel(ctx)
		stop := context.AfterFunc(a.ctx, cancel)
		defer stop()
		defer cancel()
		a.mutationMu.Lock()
		defer a.mutationMu.Unlock()
		if err := ctx.Err(); err != nil {
			return err
		}
		a.mu.RLock()
		snapshot := a.snapshot
		changes := generation != a.generation || a.preview != nil || snapshot.Runtime.TimedMode != nil
		a.mu.RUnlock()
		saved := lampScheduleData(snapshot.Config.Model, snapshot.Runtime.ManualOutput == nil, snapshot.Config.BaseSchedule, snapshot.ManualChannels)
		if changes || !snapshot.ScheduleKnown || saved.digest() != savedDigest || !a.outputEligible() {
			return errors.New("schedule write blocked; check the clock, model, active effects and saved revision")
		}
		state, err := a.lamp.ReadState(ctx)
		if err != nil {
			return fmt.Errorf("pre-write read: %w", err)
		}
		physical := lampScheduleData(state.Model, state.AutoMode, state.Schedule, state.Manual)
		if physical.Model != saved.Model || physical.digest() != physicalDigest {
			return errors.New("lamp model or schedule changed; read and review it again")
		}
		if physical == saved {
			return errors.New("lamp already contains this schedule, mode and manual values")
		}
		at := a.clock.Now().UTC()
		if a.currentClockStatus(at).Validity != contracts.ClockValid {
			return errors.New("host clock became untrusted before schedule dispatch")
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		a.mu.Lock()
		a.physicalStale = true
		a.mu.Unlock()
		a.markOutputUnknown()
		a.log.Info("attempting lamp schedule write", "model", saved.Model, "utc_clock", at.Format("15:04:05"))
		if err := a.lamp.PushSchedule(ctx, snapshot.Config.BaseSchedule, saved.Manual, saved.Mode, at); err != nil {
			a.recordLampError(err)
			return fmt.Errorf("write outcome unknown; read the lamp before retrying: %w", err)
		}
		writtenAt = at
		a.refreshTransportStatus()
		return nil
	}})
	if err != nil {
		return nil, apiUnavailable(err)
	}
	return map[string]any{"sent": true, "acknowledged": false, "clock_utc": writtenAt}, nil
}
