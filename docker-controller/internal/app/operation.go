package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

var errManagedOutput = errors.New("enable controller-managed output to use this control")

func (a *Application) managesOutput() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.snapshot.Config.OutputPolicy.Managed()
}

func (a *Application) dispatchLighting(queued queuedOutput) (bool, error) {
	// Policy changes wait for any in-flight lighting command. Pending work from
	// the old generation cannot send once the new policy is persisted.
	a.outputPolicyMu.Lock()
	defer a.outputPolicyMu.Unlock()
	if !a.managesOutput() || queued.generation != a.currentGeneration() || !a.outputEligible() || !a.transportConnected() {
		return false, nil
	}
	if queued.kind != commandPreview {
		return true, a.sendOutput(a.ctx, queued.channels, queued.command)
	}
	a.mu.RLock()
	lease := a.preview
	valid := lease != nil && lease.lease.Generation == queued.lease && a.monotonicNow().Before(lease.deadline)
	a.mu.RUnlock()
	if !valid {
		return false, nil
	}
	a.recordAttempt(queued.channels)
	err := a.lamp.Preview(a.ctx, queued.channels)
	a.recordWriteResult(err, queued.channels, queued.command)
	if err != nil {
		a.invalidatePreview(false, "preview write failed")
		a.markOutputUnknown()
	}
	return true, err
}

func (a *Application) operationStatusLocked() contracts.OperationStatus {
	snapshot := a.snapshot
	intended := contracts.LampAuto
	if snapshot.Runtime.ManualOutput != nil {
		intended = contracts.LampManual
	}
	policy := snapshot.Config.OutputPolicy.Effective()
	status := contracts.OperationStatus{
		Policy: policy, IntendedMode: intended, Synchronization: "unknown",
		Fallback: "unknown", Restoration: "none",
	}
	if snapshot.Runtime.NativeRestorePending {
		status.Restoration = "restoration_pending"
	}
	if ramp := snapshot.NativeRamp; ramp != nil {
		status.Override = "native_ramp"
		if ramp.Pending != nil || ramp.Stopping || ramp.Conflict != "" {
			status.Restoration = "native_ramp_pending"
		}
	}
	if policy.Managed() {
		status.Fallback = "unavailable"
		if a.preview != nil {
			status.Override = "preview"
			if left := a.preview.deadline.Sub(a.monotonicNow()); left > 0 {
				seconds := int((left + time.Second - 1) / time.Second)
				status.Remaining = &seconds
			}
		} else if mode := snapshot.Runtime.TimedMode; mode != nil {
			status.Override = string(mode.Kind)
			if left := a.timedDeadline.Sub(a.monotonicNow()); !a.timedSuspended && left > 0 {
				seconds := int((left + time.Second - 1) / time.Second)
				status.Remaining = &seconds
			}
		} else if snapshot.Runtime.SmoothRampActive {
			status.Override = "smooth_ramp"
		} else if snapshot.Runtime.LunarActive {
			status.Override = "lunar"
		}
		if status.Override != "" {
			status.Restoration = "controller_reconciliation"
		}
	}
	if a.physicalState == nil {
		return status
	}
	physical := a.physicalState
	mode := contracts.LampManual
	if physical.AutoMode {
		mode = contracts.LampAuto
	}
	status.PhysicalMode = mode
	if !physical.ObservedAt.IsZero() {
		status.PhysicalObservedAt = &physical.ObservedAt
	}
	if a.physicalStale {
		if policy == domain.OutputNative && !snapshot.Runtime.NativeRestorePending && snapshot.NativeRamp == nil {
			status.Restoration = "awaiting_readback"
		}
		return status
	}
	if snapshot.ScheduleKnown {
		status.Synchronization = "different"
		matchesActiveConfiguration := physical.Model == snapshot.Config.Model &&
			physical.Schedule == snapshot.Config.BaseSchedule && mode == intended
		if policy.Managed() {
			matchesActiveConfiguration = matchesActiveConfiguration && physical.Manual == snapshot.ManualChannels
		}
		if matchesActiveConfiguration {
			status.Synchronization = "matches"
		}
	}
	if policy == domain.OutputNative && snapshot.NativeRamp == nil {
		status.Fallback = "unavailable"
		if physical.AutoMode {
			status.Fallback = "available"
		}
		if mode != intended && !snapshot.Runtime.NativeRestorePending {
			status.Restoration = "requires_explicit_publication"
		}
	}
	return status
}

func (a *Application) changeOutputPolicy(ctx context.Context, policy domain.OutputPolicy) error {
	a.outputPolicyMu.Lock()
	defer a.outputPolicyMu.Unlock()
	a.mu.RLock()
	previous := a.snapshot.Config.OutputPolicy.Effective()
	current := a.snapshot
	a.mu.RUnlock()
	if current.NativeRamp != nil {
		return errors.New("stop and restore native ramp before changing output control")
	}
	var baseline *domain.NativeRestoreTarget
	if policy == domain.OutputManaged && previous == domain.OutputNative {
		if !current.ScheduleKnown {
			return errors.New("read and verify a complete native Auto schedule before enabling controller-managed output")
		}
		a.mutationMu.Lock()
		state, err := a.lamp.ReadState(ctx)
		if err != nil {
			a.recordLampError(err)
			a.setPhysicalStale(true)
			a.mutationMu.Unlock()
			return fmt.Errorf("controller-managed output blocked; native baseline read failed: %w", err)
		}
		a.setPhysicalReadback(state)
		a.mutationMu.Unlock()
		if !state.AutoMode || state.Model != current.Config.Model || state.Schedule != current.Config.BaseSchedule {
			return errors.New("controller-managed output blocked; lamp must be in verified Auto with the saved model and schedule")
		}
		baseline = &domain.NativeRestoreTarget{Model: state.Model, Schedule: state.Schedule, Manual: state.Manual}
	}
	return a.saveServiceSnapshot(ctx, func(snapshot *domain.Snapshot) error {
		a.mu.RLock()
		previewActive := a.preview != nil
		a.mu.RUnlock()
		if snapshot.Config.OutputPolicy.Effective() != previous {
			return errors.New("output policy changed during transition; retry after reading current status")
		}
		if policy == domain.OutputNative && (previewActive || snapshot.Runtime.TimedMode != nil ||
			snapshot.Runtime.SmoothRampActive || snapshot.Runtime.LunarActive) {
			return errors.New("stop active controller-managed effects before switching to native operation")
		}
		if policy == domain.OutputManaged && snapshot.Runtime.NativeRestorePending {
			return errors.New("complete verified physical Auto restoration before enabling controller-managed output")
		}
		if policy == domain.OutputManaged && previous == domain.OutputNative {
			if baseline == nil || !snapshot.ScheduleKnown || snapshot.Config.Model != baseline.Model ||
				snapshot.Config.BaseSchedule != baseline.Schedule {
				return errors.New("saved model or schedule changed after native readback; re-read and verify Auto before enabling controller-managed output")
			}
			snapshot.Runtime.NativeRestoreTarget = baseline
		}
		if policy == domain.OutputNative {
			if (previous.Managed() || snapshot.Runtime.ManualOutput != nil) && snapshot.Runtime.NativeRestoreTarget == nil {
				return errors.New("no verified original native baseline is available; physical restoration cannot be safely prepared")
			}
			if snapshot.Runtime.NativeRestoreTarget != nil &&
				(snapshot.Config.Model != snapshot.Runtime.NativeRestoreTarget.Model ||
					snapshot.Config.BaseSchedule != snapshot.Runtime.NativeRestoreTarget.Schedule) {
				return errors.New("saved model or schedule changed; resolve it before switching to native operation")
			}
			if previous.Managed() || snapshot.Runtime.ManualOutput != nil {
				snapshot.Runtime.NativeRestorePending = true
			}
			// Native policy intends the lamp's own Auto schedule. Physical mode
			// remains pending until the guarded ALL_SET and READ_STATE complete.
			snapshot.Runtime.ManualOutput = nil
		}
		snapshot.Config.OutputPolicy = policy
		return nil
	})
}
