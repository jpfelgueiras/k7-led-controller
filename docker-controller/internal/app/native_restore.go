package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

func (a *Application) restoreNativeAuto(ctx context.Context, body map[string]json.RawMessage) (any, error) {
	ctx, cancel := context.WithTimeout(ctx, 24*time.Second)
	defer cancel()
	var targetDigest, physicalDigest string
	var confirmed bool
	if decodeObject(body, "restore_target_digest", &targetDigest) != nil || len(targetDigest) != 64 ||
		decodeObject(body, "physical_digest", &physicalDigest) != nil || len(physicalDigest) != 64 ||
		decodeObject(body, "confirm_utc_clock_write", &confirmed) != nil || !confirmed {
		return nil, apiInvalid(errors.New("native restoration requires target and physical revisions plus ALL_SET/UTC confirmation"))
	}

	a.mu.RLock()
	started, generation, snapshot := a.started, a.generation, a.snapshot
	a.mu.RUnlock()
	if !started {
		return nil, apiUnavailable(errors.New("application is not accepting native restoration"))
	}
	if err := validateNativeRestoreSnapshot(snapshot, targetDigest); err != nil {
		return nil, apiInvalid(err)
	}

	var verified domain.LampSnapshot
	var didWrite bool
	var writtenAt time.Time
	err := a.submitLampCommand(ctx, queuedOutput{
		generation: generation,
		kind:       commandScheduleWrite,
		scheduleWrite: func(requestCtx context.Context, queuedGeneration uint64) error {
			a.outputPolicyMu.Lock()
			defer a.outputPolicyMu.Unlock()
			requestCtx, stopApp, cancelRequest := contextWithApplication(requestCtx, a.ctx)
			defer stopApp()
			defer cancelRequest()
			a.mutationMu.Lock()
			defer a.mutationMu.Unlock()
			if err := requestCtx.Err(); err != nil {
				return err
			}

			a.mu.RLock()
			latest := a.snapshot
			previewActive := a.preview != nil
			changed := queuedGeneration != a.generation
			a.mu.RUnlock()
			if changed || previewActive || latest.Runtime.TimedMode != nil || latest.Runtime.SmoothRampActive || latest.Runtime.LunarActive {
				return errors.New("native restoration blocked by a changed generation or active effect")
			}
			if err := validateNativeRestoreSnapshot(latest, targetDigest); err != nil {
				return err
			}

			state, err := a.lamp.ReadState(requestCtx)
			if err != nil {
				a.recordLampError(err)
				a.setPhysicalStale(true)
				return fmt.Errorf("restoration pending; pre-write read failed: %w", err)
			}
			a.setPhysicalReadback(state)
			physical := lampScheduleData(state.Model, state.AutoMode, state.Schedule, state.Manual)
			if physical.digest() != physicalDigest {
				return errors.New("physical lamp revision changed; read and review it again")
			}
			if state.Model != latest.Runtime.NativeRestoreTarget.Model {
				return errors.New("physical lamp model differs from the saved restoration target")
			}
			target := *latest.Runtime.NativeRestoreTarget
			targetState := lampScheduleData(target.Model, true, target.Schedule, target.Manual)
			if physical == targetState {
				verified = state
				return nil
			}

			at := a.clock.Now().UTC()
			if a.currentClockStatus(at).Validity != contracts.ClockValid {
				return errors.New("host clock is untrusted; native restoration remains pending")
			}
			if err := requestCtx.Err(); err != nil {
				return err
			}
			a.setPhysicalStale(true)
			a.markOutputUnknown()
			didWrite, writtenAt = true, at
			a.log.Info("attempting guarded native Auto restoration", "model", target.Model, "utc_clock", at.Format(time.RFC3339))
			writeErr := a.lamp.PushSchedule(requestCtx, target.Schedule, target.Manual, contracts.LampAuto, at)
			if writeErr != nil {
				a.recordLampError(writeErr)
			}
			readback, readErr := a.lamp.ReadState(requestCtx)
			if readErr != nil {
				a.recordLampError(readErr)
				a.setPhysicalStale(true)
				return fmt.Errorf("restoration pending; post-ALL_SET readback failed: %w", readErr)
			}
			a.setPhysicalReadback(readback)
			observed := lampScheduleData(readback.Model, readback.AutoMode, readback.Schedule, readback.Manual)
			if observed != targetState {
				if writeErr != nil {
					return fmt.Errorf("restoration pending; ALL_SET outcome is uncertain and READ_ALL differs: %w", writeErr)
				}
				return errors.New("restoration pending; READ_ALL did not match Auto, schedule, and manual registers")
			}
			if writeErr != nil {
				a.log.Warn("ALL_SET returned an error but READ_ALL verified native Auto restoration", "error", writeErr)
			}
			verified = readback
			return nil
		},
	})
	if err != nil {
		return nil, apiUnavailable(err)
	}

	if err := a.saveServiceSnapshot(ctx, func(current *domain.Snapshot) error {
		if err := validateNativeRestoreSnapshot(*current, targetDigest); err != nil {
			return err
		}
		target := current.Runtime.NativeRestoreTarget
		if current.Config.Model != target.Model || current.Config.BaseSchedule != target.Schedule || current.ManualChannels != target.Manual {
			return errors.New("saved schedule or manual values changed during restoration; pending state retained")
		}
		current.Runtime.NativeRestorePending = false
		current.Runtime.NativeRestoreTarget = nil
		current.Runtime.ManualOutput = nil
		return nil
	}); err != nil {
		return nil, apiUnavailable(fmt.Errorf("physical restoration verified but pending state could not be cleared: %w", err))
	}
	a.refreshTransportStatus()
	result := map[string]any{
		"restoration": "verified", "verified": true, "all_set_attempted": didWrite,
		"observed_at": verified.ObservedAt,
	}
	if didWrite {
		result["clock_utc"] = writtenAt
	}
	return result, nil
}

func validateNativeRestoreSnapshot(snapshot domain.Snapshot, targetDigest string) error {
	if snapshot.Config.OutputPolicy.Effective() != domain.OutputNative {
		return errors.New("native restoration requires native output policy")
	}
	if !snapshot.Runtime.NativeRestorePending || snapshot.Runtime.NativeRestoreTarget == nil {
		return errors.New("no native physical restoration is pending")
	}
	if !snapshot.ScheduleKnown {
		return errors.New("saved schedule is unknown; native restoration is blocked")
	}
	target := snapshot.Runtime.NativeRestoreTarget
	if snapshot.Config.Model != target.Model || snapshot.Config.BaseSchedule != target.Schedule || snapshot.ManualChannels != target.Manual {
		return errors.New("saved model, schedule, or manual values changed since controller-managed output began")
	}
	restore := lampScheduleData(target.Model, true, target.Schedule, target.Manual)
	if restore.digest() != targetDigest {
		return errors.New("restoration target changed; read and review it again")
	}
	return nil
}

func (a *Application) setPhysicalReadback(state domain.LampSnapshot) {
	a.mu.Lock()
	a.physicalState = &state
	a.physicalStale = false
	if !state.ObservedAt.IsZero() {
		a.lastReadAt = state.ObservedAt
	}
	a.mu.Unlock()
}

func (a *Application) setPhysicalStale(stale bool) {
	a.mu.Lock()
	a.physicalStale = stale
	a.mu.Unlock()
}

func contextWithApplication(requestCtx, appCtx context.Context) (context.Context, func() bool, context.CancelFunc) {
	ctx, cancel := context.WithCancel(requestCtx)
	stop := context.AfterFunc(appCtx, cancel)
	return ctx, stop, cancel
}
