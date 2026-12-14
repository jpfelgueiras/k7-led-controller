package app

import (
	"context"
	"errors"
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
		if policy == domain.OutputNative {
			status.Restoration = "awaiting_readback"
		}
		return status
	}
	if snapshot.ScheduleKnown {
		status.Synchronization = "different"
		if physical.Model == snapshot.Config.Model && physical.Schedule == snapshot.Config.BaseSchedule &&
			physical.Manual == snapshot.ManualChannels && mode == intended {
			status.Synchronization = "matches"
		}
	}
	if policy == domain.OutputNative {
		status.Fallback = "unavailable"
		if physical.AutoMode {
			status.Fallback = "available"
		}
		if mode != intended {
			status.Restoration = "requires_explicit_publication"
		}
	}
	return status
}

func (a *Application) changeOutputPolicy(ctx context.Context, policy domain.OutputPolicy) error {
	a.outputPolicyMu.Lock()
	defer a.outputPolicyMu.Unlock()
	return a.saveServiceSnapshot(ctx, func(snapshot *domain.Snapshot) error {
		a.mu.RLock()
		previewActive := a.preview != nil
		a.mu.RUnlock()
		if policy == domain.OutputNative && (previewActive || snapshot.Runtime.TimedMode != nil ||
			snapshot.Runtime.SmoothRampActive || snapshot.Runtime.LunarActive) {
			return errors.New("stop active controller-managed effects before switching to native operation")
		}
		snapshot.Config.OutputPolicy = policy
		return nil
	})
}
