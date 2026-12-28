package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/api"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/automation"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

type lunarActions interface {
	StartLunar(contracts.AutomationInput) (automation.LunarActionResult, error)
	StopLunar(contracts.AutomationInput) (automation.LunarActionResult, error)
}

func (a *Application) Get(ctx context.Context, resource string) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	a.mu.RLock()
	snapshot := a.snapshot
	previewing := a.preview != nil
	firstRun, lampName, lastRead, lastPushed := a.firstRun, a.lampName, a.lastReadAt, a.lastPushedAt
	warnings := append([]string(nil), a.lastWarnings...)
	timed := timedStatusFor(snapshot.Runtime.TimedMode, a.timedSuspended)
	remaining := a.timedDeadline.Sub(a.monotonicNow())
	a.mu.RUnlock()
	now := a.clock.Now()
	clockStatus := a.currentClockStatus(now)
	switch resource {
	case "config":
		return map[string]any{"host": a.cfg.LampHost, "port": a.cfg.LampPort, "device": snapshot.Config.Model, "output_policy": snapshot.Config.OutputPolicy.Effective()}, nil
	case "state":
		return map[string]any{"name": lampName, "device": snapshot.Config.Model, "mode": modeOf(snapshot.Runtime), "active_preset": snapshot.Config.ActivePreset, "first_run": firstRun, "schedule_shift_minutes": snapshot.Config.ScheduleShiftMinutes, "schedule": scheduleRows(snapshot.Config.BaseSchedule), "manual": snapshot.ManualChannels, "clock_set": clockStatus.Validity == contracts.ClockValid, "schedule_known": snapshot.ScheduleKnown, "last_read_at": optionalTime(lastRead), "last_pushed_at": optionalTime(lastPushed)}, nil
	case "master":
		return map[string]any{"value": snapshot.Config.MasterBrightness}, nil
	case "schedule.forecast":
		if !snapshot.ScheduleKnown {
			return nil, apiUnavailable(errors.New("save a schedule to predict output"))
		}
		if clockStatus.Validity != contracts.ClockValid {
			return nil, apiUnavailable(automation.ErrClockUntrusted)
		}
		forecast, err := automation.Forecast(ctx, contracts.AutomationInput{Config: snapshot.Config, Runtime: snapshot.Runtime, At: now, Clock: clockStatus})
		if err != nil {
			return nil, apiUnavailable(err)
		}
		if previewing {
			forecast.Override = "preview"
		}
		if snapshot.NativeRamp != nil {
			forecast.Override = "native ramp"
		}
		return forecast, nil
	case "lunar.calendar":
		if clockStatus.Validity != contracts.ClockValid || !snapshot.ScheduleKnown {
			return nil, apiUnavailable(errors.New("a trusted clock and a known schedule are required"))
		}
		days, err := automation.LunarCalendar(ctx, contracts.AutomationInput{Config: snapshot.Config, At: now, Clock: clockStatus})
		if err != nil {
			return nil, apiInvalid(err)
		}
		return map[string]any{"days": days, "timezone": snapshot.Config.Timezone}, nil
	case "lunar":
		if clockStatus.Validity != contracts.ClockValid {
			response := lunarResponse(snapshot.Config.Lunar, snapshot.Runtime, automation.LunarStatusSnapshot{}, false)
			response["phase"] = nil
			response["illumination"] = nil
			response["phase_name"] = ""
			response["effective_start"] = nil
			response["effective_end"] = nil
			response["shift_minutes"] = nil
			response["status_available"] = false
			response["clock_valid"] = false
			response["clock_fault"] = clockStatus.Fault
			response["active"] = nil
			return response, nil
		}
		var lunarStatus automation.LunarStatusSnapshot
		var err error
		if snapshot.Config.Lunar.Astronomical {
			lunarStatus, err = automation.AstronomicalStatus(snapshot.Config, now)
		} else {
			lunarStatus, err = automation.LunarStatus(snapshot.Config.Lunar, now, snapshot.Config.Timezone)
		}
		if err != nil {
			return nil, err
		}
		active := snapshot.Runtime.LunarActive
		if snapshot.ScheduleKnown && snapshot.Config.Lunar.Enabled && !snapshot.Runtime.LunarStopped {
			if result, evalErr := a.evaluate(now); evalErr == nil && result.Source == "lunar" {
				active = true
			}
		}
		response := lunarResponse(snapshot.Config.Lunar, snapshot.Runtime, lunarStatus, active)
		response["status_available"] = true
		response["clock_valid"] = true
		return response, nil
	case "siesta":
		if clockStatus.Validity != contracts.ClockValid {
			return map[string]any{"enabled": snapshot.Config.Siesta.Enabled, "active": nil, "start": snapshot.Config.Siesta.Start, "duration": snapshot.Config.Siesta.DurationMins, "duration_mins": snapshot.Config.Siesta.DurationMins, "intensity": snapshot.Config.Siesta.Intensity, "status_available": false, "clock_valid": false, "clock_fault": clockStatus.Fault}, nil
		}
		active := siestaActive(snapshot.Config.Siesta, now, snapshot.Config.ScheduleShiftMinutes)
		return map[string]any{"enabled": snapshot.Config.Siesta.Enabled, "active": active, "start": snapshot.Config.Siesta.Start, "duration": snapshot.Config.Siesta.DurationMins, "duration_mins": snapshot.Config.Siesta.DurationMins, "intensity": snapshot.Config.Siesta.Intensity, "status_available": true, "clock_valid": true}, nil
	case "acclimation":
		if clockStatus.Validity != contracts.ClockValid {
			return map[string]any{"enabled": snapshot.Config.Acclimation.Enabled, "start_percent": snapshot.Config.Acclimation.StartPercent, "duration_days": snapshot.Config.Acclimation.DurationDays, "start_epoch": snapshot.Config.Acclimation.StartEpoch, "current_percent": nil, "days_remaining": nil, "status_available": false, "clock_valid": false, "clock_fault": clockStatus.Fault}, nil
		}
		pct, remaining := acclimationStatus(snapshot.Config.Acclimation, now)
		return map[string]any{"enabled": snapshot.Config.Acclimation.Enabled, "start_percent": snapshot.Config.Acclimation.StartPercent, "duration_days": snapshot.Config.Acclimation.DurationDays, "start_epoch": snapshot.Config.Acclimation.StartEpoch, "current_percent": pct, "days_remaining": remaining, "status_available": true, "clock_valid": true}, nil
	case "reef":
		return reefStatus(snapshot.Config), nil
	case "reef.forecast":
		if clockStatus.Validity != contracts.ClockValid {
			return map[string]any{"status_available": false, "clock_valid": false, "clock_fault": clockStatus.Fault}, nil
		}
		loc, err := time.LoadLocation(snapshot.Config.Timezone)
		if err != nil {
			return nil, apiUnavailable(err)
		}
		localNow := now.In(loc)
		months := make([]automation.DaylightPlan, 12)
		for i := range months {
			months[i] = automation.PlanDaylight(snapshot.Config, time.Date(localNow.Year(), time.Month(i+1), 21, 12, 0, 0, 0, loc))
		}
		return map[string]any{
			"status_available": true,
			"clock_valid":      true,
			"year":             localNow.Year(),
			"timezone":         loc.String(),
			"today":            automation.PlanDaylight(snapshot.Config, localNow),
			"months":           months,
		}, nil
	case "seasonal":
		if clockStatus.Validity != contracts.ClockValid {
			return map[string]any{"reef_daylight": snapshot.Config.Daylight.Enabled, "enabled": snapshot.Config.Seasonal.Enabled, "max_shift_minutes": snapshot.Config.Seasonal.MaxShiftMinutes, "current_shift_minutes": nil, "status_available": false, "clock_valid": false, "clock_fault": clockStatus.Fault}, nil
		}
		shift, err := automation.SeasonalShift(snapshot.Config.Seasonal, now, snapshot.Config.Timezone)
		if err != nil {
			return nil, err
		}
		return map[string]any{"reef_daylight": snapshot.Config.Daylight.Enabled, "enabled": snapshot.Config.Seasonal.Enabled, "max_shift_minutes": snapshot.Config.Seasonal.MaxShiftMinutes, "current_shift_minutes": shift, "status_available": true, "clock_valid": true}, nil
	case "ramp":
		return rampStatus(snapshot), nil
	case "feed":
		return timedModeServiceStatus(&timed, remaining, clockStatus, domain.ModeFeed, snapshot.Config.TimedModes.FeedDurationMinutes, snapshot.Config.TimedModes.FeedIntensity), nil
	case "maintenance":
		return timedModeServiceStatus(&timed, remaining, clockStatus, domain.ModeMaintenance, snapshot.Config.TimedModes.MaintenanceDurationMinutes, snapshot.Config.TimedModes.MaintenanceIntensity), nil
	case "warnings":
		items := make([]map[string]string, 0, len(warnings)+4)
		for _, warning := range warnings {
			items = append(items, map[string]string{"level": "warning", "message": warning})
		}
		status := a.ControllerStatus()
		if clockStatus.Validity != contracts.ClockValid {
			message := clockStatus.Fault
			if message == "" {
				message = "host clock has not been validated; time-dependent lighting is withheld"
			}
			items = append(items, map[string]string{"level": "caution", "code": "clock_fault", "message": message})
		}
		if status.Model != nil && (status.Model.Mismatch || status.Model.ReconciliationRequired) {
			items = append(items, map[string]string{"level": "caution", "code": "model_mismatch", "message": fmt.Sprintf("configured lamp model %s does not match detected model %s; reconcile the model before writing", status.Model.Configured, status.Model.Detected)})
		}
		if status.Output.LastError != "" {
			items = append(items, map[string]string{"level": "warning", "code": "lamp_output_unavailable", "message": status.Output.LastError})
		}
		if a.Readiness().Checks.Persistence == "failed" {
			items = append(items, map[string]string{"level": "warning", "code": "persistence_fault", "message": "controller configuration could not be saved; changes were not applied"})
		}
		return map[string]any{"items": items}, nil
	case "output":
		status := a.ControllerStatus()
		modelReady := status.Model == nil || (!status.Model.Mismatch && !status.Model.ReconciliationRequired)
		desiredKnown := status.Automation.LastEvaluatedAt != nil || !status.Output.DesiredAt.IsZero() || status.Output.Desired != (domain.Channels{})
		hasTarget := snapshot.ScheduleKnown && clockStatus.Validity == contracts.ClockValid && modelReady && desiredKnown
		var sent domain.Channels
		if status.Output.LastAttempted != nil {
			sent = *status.Output.LastAttempted
		}
		targetAge, sentAge := int64(0), int64(0)
		if !status.Output.DesiredAt.IsZero() {
			targetAge = max(int64(0), now.Sub(status.Output.DesiredAt).Milliseconds())
		}
		if status.Output.LastAttemptAt != nil {
			sentAge = max(int64(0), now.Sub(*status.Output.LastAttemptAt).Milliseconds())
		}
		var target any
		if hasTarget {
			target = status.Output.Desired
		}
		attemptStatus := "not_attempted"
		if status.Output.LastAttempted != nil {
			attemptStatus = "sent_unacknowledged"
			if status.Output.LastError != "" {
				attemptStatus = "failed"
			}
		}
		return map[string]any{
			"source": status.Automation.CurrentMode,
			// A successful TCP operation is not evidence that the proprietary lamp
			// applied the requested output. Keep the legacy field false until ACK
			// semantics are independently established.
			"last_write_ok": false,
			"connection":    status.Lamp.Connection, "attempt_status": attemptStatus,
			"actual_known": false, "actual": nil, "acknowledged": false,
			"has_target": hasTarget, "has_sent": status.Output.LastAttempted != nil,
			"last_attempt_at": status.Output.LastAttemptAt,
			"target_age_ms":   targetAge, "sent_age_ms": sentAge, "target": target, "sent": sent,
			"unknown": true, "last_error": status.Output.LastError,
			"clock_valid": clockStatus.Validity == contracts.ClockValid, "clock_fault": clockStatus.Fault,
		}, nil
	case "profiles":
		return decodeProfiles(snapshot.Profiles)
	case "community-presets":
		if len(a.assets.Community) == 0 {
			return nil, fmt.Errorf("local community preset index is unavailable")
		}
		var value any
		if err := json.Unmarshal(a.assets.Community, &value); err != nil {
			return nil, fmt.Errorf("invalid local community preset index: %w", err)
		}
		return value, nil
	case "backup":
		if snapshot.ScheduleKnown && snapshot.Config.Lunar.Enabled && !snapshot.Runtime.LunarStopped {
			if result, evalErr := a.evaluate(now); evalErr == nil && result.Source == "lunar" {
				snapshot.Runtime.LunarActive = true
			}
		}
		return a.backup(snapshot, lampName), nil
	default:
		return nil, apiNotFound(resource)
	}
}

func (a *Application) Update(ctx context.Context, resource string, body map[string]json.RawMessage) (any, error) {
	switch resource {
	case "reef", "reef.preview":
		return a.updateReef(ctx, body, resource == "reef.preview")
	case "config":
		if _, exists := body["ramp_interval_minutes"]; exists {
			minutes, err := integer(body, "ramp_interval_minutes")
			if len(body) != 1 || err != nil || minutes <= 0 {
				return nil, apiInvalid(errors.New("send ramp_interval_minutes alone as a positive integer"))
			}
			if err := a.saveServiceSnapshot(ctx, func(snapshot *domain.Snapshot) error {
				a.mu.RLock()
				previewActive := a.preview != nil
				a.mu.RUnlock()
				if previewActive {
					return errors.New("stop Preview before changing the ramp interval")
				}
				snapshot.Config.RampIntervalMinutes = minutes
				return nil
			}); err != nil {
				return nil, apiSaveFailure(err)
			}
			return a.Get(ctx, "ramp")
		}
		if raw, exists := body["output_policy"]; exists {
			var policy domain.OutputPolicy
			if len(body) != 1 || json.Unmarshal(raw, &policy) != nil ||
				(policy != domain.OutputNative && policy != domain.OutputManaged) {
				return nil, apiInvalid(errors.New("send output_policy alone as native or controller"))
			}
			if err := a.changeOutputPolicy(ctx, policy); err != nil {
				return nil, apiSaveFailure(err)
			}
			return a.Get(ctx, "config")
		}
		var host string
		if decodeObject(body, "host", &host) == nil && host != a.cfg.LampHost {
			return nil, apiInvalid(fmt.Errorf("lamp host is controlled by K7_HOST; update the environment and restart"))
		}
		var device string
		if raw, exists := body["device"]; exists {
			if err := json.Unmarshal(raw, &device); err != nil {
				return nil, apiInvalid(fmt.Errorf("device must be a supported model"))
			}
			candidate := domain.DeviceModel(strings.ToLower(strings.TrimSpace(device)))
			if err := candidate.Validate(); err != nil {
				return nil, apiInvalid(err)
			}
			reconcile := false
			if raw, exists := body["reconcile"]; exists {
				if err := json.Unmarshal(raw, &reconcile); err != nil {
					return nil, apiInvalid(fmt.Errorf("reconcile must be a boolean"))
				}
			}
			a.mu.RLock()
			configured := a.snapshot.Config.Model
			a.mu.RUnlock()
			if candidate != configured && !reconcile {
				return nil, apiInvalid(fmt.Errorf("changing the lamp model requires explicit reconciliation"))
			}
			if reconcile {
				a.mu.RLock()
				candidateSnapshot := a.snapshot
				a.mu.RUnlock()
				candidateSnapshot.Config.Model = candidate
				if err := candidateSnapshot.Validate(); err != nil {
					return nil, apiInvalid(err)
				}
				if err := validateServiceSnapshot(candidateSnapshot); err != nil {
					return nil, apiInvalid(err)
				}
				if detected := a.modelStatusDetected(); detected != "" && detected != candidate {
					return nil, apiInvalid(fmt.Errorf("selected model %s does not match detected model %s", candidate, detected))
				}
				if err := a.ReconcileModel(candidate); err != nil {
					if strings.Contains(err.Error(), "does not match detected") {
						return nil, apiInvalid(err)
					}
					return nil, apiSaveFailure(err)
				}
			}
		}
		return a.Get(ctx, "config")
	case "master":
		value, err := integer(body, "value")
		if err != nil || value < 0 || value > domain.MaxMasterBrightness {
			return nil, apiInvalid(fmt.Errorf("master brightness must be 0–%d", domain.MaxMasterBrightness))
		}
		if err := a.saveServiceSnapshot(ctx, func(s *domain.Snapshot) error { s.Config.MasterBrightness = uint8(value); return nil }); err != nil {
			return nil, apiSaveFailure(err)
		}
		a.schedulePush()
		return map[string]any{"value": value}, nil
	case "lunar":
		if err := a.saveServiceSnapshot(ctx, func(s *domain.Snapshot) error {
			if err := mergeJSON(body, &s.Config.Lunar); err != nil {
				return fmt.Errorf("invalid controller update: %w", err)
			}
			return nil
		}); err != nil {
			return nil, apiSaveFailure(err)
		}
		a.schedulePush()
		return a.Get(ctx, "lunar")
	case "siesta":
		if err := a.saveServiceSnapshot(ctx, func(s *domain.Snapshot) error {
			if err := mergeJSON(body, &s.Config.Siesta); err != nil {
				return fmt.Errorf("invalid controller update: %w", err)
			}
			return nil
		}); err != nil {
			return nil, apiSaveFailure(err)
		}
		a.schedulePush()
		return a.Get(ctx, "siesta")
	case "acclimation":
		if err := a.saveServiceSnapshot(ctx, func(s *domain.Snapshot) error {
			wasEnabled := s.Config.Acclimation.Enabled
			if err := mergeJSON(body, &s.Config.Acclimation); err != nil {
				return fmt.Errorf("invalid controller update: %w", err)
			}
			if s.Config.Acclimation.Enabled && !wasEnabled && s.Config.Acclimation.StartEpoch == 0 {
				s.Config.Acclimation.StartEpoch = uint32(a.clock.Now().Unix())
			}
			return nil
		}); err != nil {
			return nil, apiSaveFailure(err)
		}
		a.schedulePush()
		return a.Get(ctx, "acclimation")
	case "seasonal":
		if err := a.saveServiceSnapshot(ctx, func(s *domain.Snapshot) error {
			if err := mergeJSON(body, &s.Config.Seasonal); err != nil {
				return fmt.Errorf("invalid controller update: %w", err)
			}
			return nil
		}); err != nil {
			return nil, apiSaveFailure(err)
		}
		a.schedulePush()
		return a.Get(ctx, "seasonal")
	default:
		return nil, apiNotFound(resource)
	}
}

func (a *Application) Command(ctx context.Context, action string, body map[string]json.RawMessage) (any, error) {
	if action == "ramp.start" && body["mode"] != nil {
		var mode string
		if decodeObject(body, "mode", &mode) != nil || mode != "native_auto" {
			return nil, apiInvalid(errors.New("unsupported ramp mode"))
		}
		return a.nativeRampCommand(ctx, body, false)
	}
	if action == "ramp.stop" && a.nativeRampEnabled() {
		return a.nativeRampCommand(ctx, body, true)
	}
	switch action {
	case "preview", "hand", "ramp.start", "ramp.tick", "feed.start", "maintenance.start", "lunar.start":
		if !a.managesOutput() {
			return nil, apiInvalid(errManagedOutput)
		}
	}
	switch action {
	case "lamp.schedule.read":
		return a.readPhysicalSchedule(ctx)
	case "lamp.schedule.import":
		return a.importPhysicalSchedule(ctx, body)
	case "lamp.schedule.write":
		return a.writePhysicalSchedule(ctx, body)
	case "lamp.restore.native":
		return a.restoreNativeAuto(ctx, body)
	case "lamp.read":
		state, err := a.lamp.ReadState(ctx)
		if err != nil {
			a.recordLampError(err)
			if errors.Is(err, contracts.ErrIncompleteSchedule) {
				return nil, apiUnavailable(fmt.Errorf("lamp returned an incomplete schedule; saved schedule retained"))
			}
			return nil, apiUnavailable(err)
		}
		if err := a.onLampRead(state); err != nil {
			return nil, apiUnavailable(err)
		}
		a.mu.Lock()
		a.lastReadAt = a.clock.Now()
		a.mu.Unlock()
		return a.Get(ctx, "state")
	case "preview":
		channels, err := channelArray(body, "channels")
		if err != nil {
			return nil, apiInvalid(err)
		}
		a.mu.RLock()
		master := a.snapshot.Config.MasterBrightness
		model := a.snapshot.Config.Model
		a.mu.RUnlock()
		if err := channels.ValidateForModel(model); err != nil {
			return nil, apiInvalid(err)
		}
		for i := range channels {
			value := (int(channels[i])*int(master) + 50) / 100
			if value > 100 {
				value = 100
			}
			channels[i] = uint8(value)
		}
		durationMS := uint32(0)
		if raw, exists := body["duration_ms"]; exists {
			if err := json.Unmarshal(raw, &durationMS); err != nil {
				return nil, apiInvalid(fmt.Errorf("duration_ms must be an unsigned integer"))
			}
		}
		lease, err := a.Preview(ctx, contracts.PreviewRequest{Channels: channels, DurationMS: durationMS})
		if err != nil {
			if strings.Contains(err.Error(), "unavailable") || strings.Contains(err.Error(), "connected") {
				return nil, apiUnavailable(err)
			}
			return nil, apiInvalid(err)
		}
		return map[string]any{"ok": true, "preview": lease}, nil
	case "preview.cancel":
		var generation uint64
		if err := decodeObject(body, "generation", &generation); err != nil || generation == 0 {
			return nil, apiInvalid(fmt.Errorf("preview lease generation required"))
		}
		cancelled, err := a.CancelPreview(ctx, contracts.PreviewLease{Generation: generation})
		if err != nil {
			return nil, apiInvalid(err)
		}
		return map[string]bool{"ok": true, "cancelled": cancelled}, nil
	case "hand":
		channels, err := channelArray(body, "channels")
		if err != nil {
			return nil, apiInvalid(err)
		}
		if err := a.saveServiceSnapshot(ctx, func(s *domain.Snapshot) error {
			if !s.Config.OutputPolicy.Managed() {
				return errManagedOutput
			}
			s.ManualChannels = channels
			manual := channels
			s.Runtime.ManualOutput = &manual
			return nil
		}); err != nil {
			return nil, apiSaveFailure(err)
		}
		a.schedulePush()
		return map[string]bool{"ok": true}, nil
	case "push":
		var rows [][]int
		if err := decodeObject(body, "schedule", &rows); err != nil {
			return nil, apiInvalid(err)
		}
		schedule, err := parseSchedule(rows)
		if err != nil {
			return nil, apiInvalid(err)
		}
		manual, err := channelArray(body, "manual")
		if err != nil {
			return nil, apiInvalid(err)
		}
		var mode string
		if decodeObject(body, "mode", &mode) != nil {
			mode = "auto"
		}
		if mode != "auto" && mode != "manual" {
			return nil, apiInvalid(fmt.Errorf("mode must be auto or manual"))
		}
		shift := 0
		if v, err := integer(body, "schedule_shift_minutes"); err == nil {
			shift = v
		}
		var preset string
		_ = decodeObject(body, "active_preset", &preset)
		if err := a.saveServiceSnapshot(ctx, func(s *domain.Snapshot) error {
			s.Config.BaseSchedule = schedule
			s.Config.ScheduleShiftMinutes = shift
			s.Config.ActivePreset = preset
			s.ManualChannels = manual
			s.ScheduleKnown = true
			if mode == "manual" {
				m := manual
				s.Runtime.ManualOutput = &m
			} else {
				s.Runtime.ManualOutput = nil
			}
			return nil
		}); err != nil {
			return nil, apiSaveFailure(err)
		}
		a.mu.Lock()
		a.firstRun = false
		a.lastPushedAt = a.clock.Now()
		a.mu.Unlock()
		a.schedulePush()
		return map[string]bool{"ok": true}, nil
	case "time":
		if err := a.SyncClock(ctx); err != nil {
			return nil, apiUnavailable(err)
		}
		return map[string]bool{"ok": true}, nil
	case "profiles.save":
		var name string
		if err := decodeObject(body, "name", &name); err != nil || strings.TrimSpace(name) == "" {
			return nil, apiInvalid(fmt.Errorf("profile name required"))
		}
		name = strings.TrimSpace(name)
		if len([]byte(name)) > maxProfileNameBytes {
			return nil, apiInvalid(fmt.Errorf("profile name must be at most %d UTF-8 bytes", maxProfileNameBytes))
		}
		a.mu.RLock()
		model := a.snapshot.Config.Model
		a.mu.RUnlock()
		if err := validateProfileForModel(body, model); err != nil {
			return nil, apiInvalid(err)
		}
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		if len(encoded) > maxProfileBytes {
			return nil, apiInvalid(fmt.Errorf("profile must be at most %d bytes", maxProfileBytes))
		}
		if err := a.saveServiceSnapshot(ctx, func(s *domain.Snapshot) error {
			if s.Profiles == nil {
				s.Profiles = make(map[string]json.RawMessage)
			}
			s.Profiles[name] = encoded
			return nil
		}); err != nil {
			return nil, apiSaveFailure(err)
		}
		return map[string]bool{"ok": true}, nil
	case "profiles.delete":
		var name string
		if err := decodeObject(body, "name", &name); err != nil || name == "" {
			return nil, apiInvalid(fmt.Errorf("profile name required"))
		}
		if err := a.saveServiceSnapshot(ctx, func(s *domain.Snapshot) error { delete(s.Profiles, strings.TrimSpace(name)); return nil }); err != nil {
			return nil, apiSaveFailure(err)
		}
		return map[string]bool{"ok": true}, nil
	case "ramp.start", "ramp.stop", "ramp.tick":
		if err := a.saveServiceSnapshot(ctx, func(s *domain.Snapshot) error {
			if action != "ramp.stop" && !s.Config.OutputPolicy.Managed() {
				return errManagedOutput
			}
			s.Runtime.SmoothRampActive = action != "ramp.stop"
			s.Runtime.RampConsent = action != "ramp.stop"
			return nil
		}); err != nil {
			return nil, apiSaveFailure(err)
		}
		a.schedulePush()
		return a.Get(ctx, "ramp")
	case "feed.start", "maintenance.start":
		kind := domain.ModeFeed
		duration, intensity := 15, 80
		if action == "maintenance.start" {
			kind, duration, intensity = domain.ModeMaintenance, 30, 70
		}
		if n, err := integer(body, "duration"); err == nil {
			duration = n
		}
		if n, err := integer(body, "intensity"); err == nil {
			intensity = n
		}
		maxDuration := 60
		if kind == domain.ModeMaintenance {
			maxDuration = 180
		}
		if duration < 1 || duration > maxDuration || intensity < 1 || intensity > 100 {
			return nil, apiInvalid(fmt.Errorf("timed mode duration or intensity is outside supported range"))
		}
		now := a.clock.Now()
		timed := &domain.TimedMode{Kind: kind, StartedAt: now, ExpiresAt: now.Add(time.Duration(duration) * time.Minute), Intensity: uint8(intensity)}
		alreadyActive := false
		if err := a.saveServiceSnapshot(ctx, func(s *domain.Snapshot) error {
			if !s.Config.OutputPolicy.Managed() {
				return errManagedOutput
			}
			a.mu.RLock()
			unexpired := a.timedSuspended || a.monotonicNow().Before(a.timedDeadline)
			a.mu.RUnlock()
			if s.Runtime.TimedMode != nil && s.Runtime.TimedMode.Kind == kind && unexpired {
				alreadyActive = true
				return errTimedModeAlreadyActive
			}
			s.Runtime.TimedMode = timed
			if kind == domain.ModeFeed {
				s.Config.TimedModes.FeedDurationMinutes = uint16(duration)
				s.Config.TimedModes.FeedIntensity = uint8(intensity)
			} else {
				s.Config.TimedModes.MaintenanceDurationMinutes = uint16(duration)
				s.Config.TimedModes.MaintenanceIntensity = uint8(intensity)
			}
			return nil
		}); err != nil && !errors.Is(err, errTimedModeAlreadyActive) {
			return nil, apiSaveFailure(err)
		}
		if !alreadyActive {
			a.schedulePush()
		}
		return map[string]bool{"ok": true}, nil
	case "feed.stop", "maintenance.stop":
		kind := domain.ModeFeed
		if action == "maintenance.stop" {
			kind = domain.ModeMaintenance
		}
		if err := a.saveServiceSnapshot(ctx, func(s *domain.Snapshot) error {
			if s.Runtime.TimedMode != nil && s.Runtime.TimedMode.Kind == kind {
				s.Runtime.TimedMode = nil
			}
			return nil
		}); err != nil {
			return nil, apiSaveFailure(err)
		}
		a.schedulePush()
		return map[string]bool{"ok": true}, nil
	case "lunar.start", "lunar.stop":
		input := a.automationInput(a.clock.Now())
		if input.Clock.Validity != contracts.ClockValid {
			return nil, apiUnavailable(fmt.Errorf("lunar transition is suspended until the host clock is validated: %s", input.Clock.Fault))
		}
		engine, ok := a.engine.(lunarActions)
		if !ok {
			return nil, apiUnavailable(fmt.Errorf("automation engine does not support Lunar transitions"))
		}
		if err := a.saveServiceSnapshot(ctx, func(s *domain.Snapshot) error {
			if action == "lunar.start" && !s.Config.OutputPolicy.Managed() {
				return errManagedOutput
			}
			if action == "lunar.start" {
				s.Runtime.LunarActive = true
				s.Runtime.LunarStopped = false
			} else {
				s.Runtime.LunarActive = false
				s.Runtime.LunarStopped = true
			}
			return nil
		}); err != nil {
			return nil, apiSaveFailure(err)
		}
		var result automation.LunarActionResult
		var err error
		if action == "lunar.start" {
			result, err = engine.StartLunar(input)
		} else {
			result, err = engine.StopLunar(input)
		}
		if err != nil {
			return nil, apiInvalid(err)
		}
		if result.Apply {
			a.queueEvaluation(a.currentGeneration(), result.Output)
		}
		a.setEvaluation(result.Output, input.At)
		return a.Get(ctx, "lunar")
	case "backup.restore":
		return a.restoreBackup(ctx, body)
	default:
		return nil, apiNotFound(action)
	}
}

func (a *Application) Capabilities(context.Context) (map[string]bool, error) {
	return map[string]bool{
		"read_lamp": true, "push_schedule": true, "manual_preview": true, "profiles": true,
		"community_presets": true, "community_presets_browse": len(a.assets.Community) > 0, "backup_restore": true,
		"fixed_lunar": true, "siesta_baked_schedule": false, "smooth_ramp": true,
		"astronomical_lunar": true, "tracked_lunar": true, "acclimation": true, "seasonal_daylength": true,
		"feed_mode": true, "maintenance_mode": true, "setup_portal": false,
		"schedule_warnings": true, "output_status": true, "controller_status": true, "logs": false,
		"persistent_controller_clock": false, "physical_schedule": true,
	}, nil
}

func (a *Application) Presets(ctx context.Context) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(a.assets.Presets) == 0 {
		return nil, fmt.Errorf("built-in preset catalog unavailable")
	}
	var byModel map[string]json.RawMessage
	if err := json.Unmarshal(a.assets.Presets, &byModel); err != nil {
		return nil, fmt.Errorf("invalid preset catalog: %w", err)
	}
	a.mu.RLock()
	model := a.snapshot.Config.Model
	a.mu.RUnlock()
	raw := byModel[string(model)]
	if len(raw) == 0 {
		return nil, fmt.Errorf("preset catalog has no entries for %s", model)
	}
	var result any
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func (a *Application) automationInput(at time.Time) contracts.AutomationInput {
	a.mu.RLock()
	config, runtime := a.snapshot.Config, a.runtimeAtLocked(at)
	a.mu.RUnlock()
	return contracts.AutomationInput{Config: config, Runtime: runtime, At: at, Zone: config.Timezone, Clock: a.currentClockStatus(at)}
}

func (a *Application) refreshTransportStatus() {
	status := a.lamp.Status()
	status.Acknowledgements = false
	a.statusMu.Lock()
	a.lampStatus = status
	a.statusMu.Unlock()
}

func apiInvalid(err error) error     { return fmt.Errorf("%w: %v", api.ErrInvalid, err) }
func apiUnavailable(err error) error { return fmt.Errorf("%w: %v", api.ErrUnavailable, err) }
func apiSaveFailure(err error) error {
	if strings.HasPrefix(err.Error(), "invalid controller update:") || strings.HasPrefix(err.Error(), "invalid service snapshot:") {
		return apiInvalid(err)
	}
	return apiUnavailable(err)
}
func apiNotFound(resource string) error {
	return fmt.Errorf("%w: unknown resource %q", api.ErrNotFound, resource)
}
