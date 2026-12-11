package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/automation"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

const (
	maxProfileNameBytes = 128
	maxProfileCount     = 100
	maxProfileBytes     = 64 * 1024
	maxSnapshotBytes    = 16 * 1024 * 1024
)

var errTimedModeAlreadyActive = errors.New("same timed mode is already active")

// saveServiceSnapshot applies the service-owned opaque profile quotas before
// saveSnapshot can persist or publish the candidate snapshot.
func (a *Application) saveServiceSnapshot(ctx context.Context, mutate func(*domain.Snapshot) error) error {
	return a.saveSnapshot(ctx, func(snapshot *domain.Snapshot) error {
		if err := mutate(snapshot); err != nil {
			return fmt.Errorf("invalid service snapshot: %w", err)
		}
		if err := validateServiceSnapshot(*snapshot); err != nil {
			return fmt.Errorf("invalid service snapshot: %w", err)
		}
		return nil
	})
}

func validateServiceSnapshot(snapshot domain.Snapshot) error {
	if len(snapshot.Profiles) > maxProfileCount {
		return fmt.Errorf("profile count must be at most %d", maxProfileCount)
	}
	for name, raw := range snapshot.Profiles {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("profile name cannot be empty")
		}
		if len([]byte(name)) > maxProfileNameBytes {
			return fmt.Errorf("profile name must be at most %d UTF-8 bytes", maxProfileNameBytes)
		}
		if len(raw) > maxProfileBytes {
			return fmt.Errorf("profile %q must be at most %d bytes", name, maxProfileBytes)
		}
		if !json.Valid(raw) {
			return fmt.Errorf("profile %q contains invalid JSON", name)
		}
		var profile map[string]json.RawMessage
		if err := json.Unmarshal(raw, &profile); err != nil {
			return fmt.Errorf("profile %q must be a JSON object", name)
		}
		if err := validateProfileForModel(profile, snapshot.Config.Model); err != nil {
			return fmt.Errorf("profile %q: %w", name, err)
		}
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		return fmt.Errorf("serialize controller snapshot: %w", err)
	}
	if len(encoded) > maxSnapshotBytes {
		return fmt.Errorf("serialized controller snapshot must be at most %d bytes", maxSnapshotBytes)
	}
	return nil
}

func validateProfileForModel(profile map[string]json.RawMessage, model domain.DeviceModel) error {
	if raw, ok := profile["device"]; ok {
		var profileModel string
		if err := json.Unmarshal(raw, &profileModel); err != nil {
			return fmt.Errorf("profile device must be a supported model")
		}
		if profileModel != "" && domain.DeviceModel(strings.ToLower(strings.TrimSpace(profileModel))) != model {
			return fmt.Errorf("profile device %q does not match configured model %q", profileModel, model)
		}
	}
	for _, key := range []string{"schedule", "scheduleBase"} {
		raw, ok := profile[key]
		if !ok {
			continue
		}
		var rows [][]int
		if err := json.Unmarshal(raw, &rows); err != nil {
			return fmt.Errorf("profile %s is invalid: %w", key, err)
		}
		// Older PC Bridge backups can contain an empty optional profile schedule.
		// Preserve that metadata; any non-empty schedule still requires the
		// complete, model-valid 24-hour structure before it can be applied.
		if len(rows) == 0 {
			continue
		}
		schedule, err := parseSchedule(rows)
		if err != nil {
			return fmt.Errorf("profile %s: %w", key, err)
		}
		if err := schedule.ValidateForModel(model); err != nil {
			return fmt.Errorf("profile %s: %w", key, err)
		}
	}
	if raw, ok := profile["manual"]; ok {
		var values []int
		if err := json.Unmarshal(raw, &values); err != nil {
			return fmt.Errorf("profile manual channels are invalid: %w", err)
		}
		if len(values) != domain.ChannelCount {
			return fmt.Errorf("profile manual must contain six channel values")
		}
		var channels domain.Channels
		for i, value := range values {
			if value < 0 || value > 100 {
				return fmt.Errorf("profile manual channel %d must be 0–100", i)
			}
			channels[i] = uint8(value)
		}
		if err := channels.ValidateForModel(model); err != nil {
			return fmt.Errorf("profile manual: %w", err)
		}
	}
	return nil
}

func mergeJSON(changes map[string]json.RawMessage, target any) error {
	base, err := json.Marshal(target)
	if err != nil {
		return err
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(base, &object); err != nil {
		return err
	}
	for key, value := range changes {
		object[key] = value
	}
	merged, err := json.Marshal(object)
	if err != nil {
		return err
	}
	return json.Unmarshal(merged, target)
}

func integer(body map[string]json.RawMessage, key string) (int, error) {
	var value int
	raw, ok := body[key]
	if !ok {
		return 0, fmt.Errorf("missing %s", key)
	}
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, err
	}
	return value, nil
}

func channelArray(body map[string]json.RawMessage, key string) (domain.Channels, error) {
	var values []int
	if err := decodeObject(body, key, &values); err != nil {
		return domain.Channels{}, err
	}
	if len(values) != domain.ChannelCount {
		return domain.Channels{}, fmt.Errorf("%s must contain six channel values", key)
	}
	var channels domain.Channels
	for i, value := range values {
		if value < 0 || value > 100 {
			return channels, fmt.Errorf("channel %d must be 0–100", i)
		}
		channels[i] = uint8(value)
	}
	return channels, nil
}

func parseSchedule(rows [][]int) (domain.Schedule, error) {
	if len(rows) != domain.ScheduleRows {
		return domain.Schedule{}, fmt.Errorf("schedule must contain 24 rows")
	}
	var schedule domain.Schedule
	for i, row := range rows {
		if len(row) != 8 || row[0] != i || row[1] < 0 || row[1] > 59 {
			return domain.Schedule{}, fmt.Errorf("schedule row %d must contain hour, minute and six channels", i)
		}
		schedule[i].MinuteOfDay = uint16(i*60 + row[1])
		for channel, value := range row[2:] {
			if value < 0 || value > 100 {
				return domain.Schedule{}, fmt.Errorf("schedule row %d channel %d outside 0–100", i, channel)
			}
			schedule[i].Channels[channel] = uint8(value)
		}
	}
	return schedule, schedule.Validate()
}

func scheduleRows(schedule domain.Schedule) [][]int {
	rows := make([][]int, 0, domain.ScheduleRows)
	for _, point := range schedule {
		minute := int(point.MinuteOfDay)
		row := []int{minute / 60, minute % 60}
		for _, value := range point.Channels {
			row = append(row, int(value))
		}
		rows = append(rows, row)
	}
	return rows
}

func optionalTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value.Format(time.RFC3339)
}

func decodeProfiles(profiles map[string]json.RawMessage) (map[string]any, error) {
	out := make(map[string]any, len(profiles))
	for name, raw := range profiles {
		var value any
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, fmt.Errorf("invalid saved profile %q: %w", name, err)
		}
		out[name] = value
	}
	return out, nil
}

func modeOf(runtime domain.RuntimeState) string {
	if runtime.ManualOutput != nil {
		return "manual"
	}
	return "auto"
}

func siestaActive(settings domain.SiestaSettings, at time.Time, shift int) bool {
	if !settings.Enabled {
		return false
	}
	parts := strings.Split(settings.Start, ":")
	if len(parts) != 2 {
		return false
	}
	h, errH := strconv.Atoi(parts[0])
	m, errM := strconv.Atoi(parts[1])
	if errH != nil || errM != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return false
	}
	start := (h*60 + m + shift + 1440) % 1440
	now := at.Hour()*60 + at.Minute()
	return (now-start+1440)%1440 < int(settings.DurationMins)
}

func timedStatus(active *domain.TimedMode, kind domain.TimedModeKind, duration uint16, intensity uint8, now time.Time) map[string]any {
	remaining := 0
	isActive := active != nil && active.Kind == kind && active.ExpiresAt.After(now)
	if isActive {
		remaining = int(active.ExpiresAt.Sub(now).Seconds())
	}
	return map[string]any{"active": isActive, "remaining": remaining, "duration": duration, "intensity": intensity}
}

func timedModeServiceStatus(status *contracts.TimedModeStatus, clock contracts.ClockStatus, kind domain.TimedModeKind, duration uint16, intensity uint8) map[string]any {
	state := contracts.TimedModeInactive
	fault := ""
	if status != nil && status.Kind == kind {
		state = status.State
		fault = status.Fault
	}
	if clock.Validity != contracts.ClockValid && state != contracts.TimedModeInactive {
		state = contracts.TimedModeSuspended
		fault = clock.Fault
	}
	active := state == contracts.TimedModeActive
	var activeValue any = active
	remaining := any(0)
	remainingAvailable := state == contracts.TimedModeInactive
	if active {
		remaining = nil
	}
	if state == contracts.TimedModeSuspended {
		remaining = nil
		activeValue = nil
	}
	return map[string]any{
		"state": state, "active": activeValue, "remaining": remaining,
		"remaining_available": remainingAvailable, "countdown_available": remainingAvailable,
		"status_available": state != contracts.TimedModeSuspended,
		"clock_valid":      clock.Validity == contracts.ClockValid, "clock_fault": fault,
		"duration": duration, "intensity": intensity,
	}
}

func acclimationStatus(settings domain.AcclimationSettings, now time.Time) (int, int) {
	if !settings.Enabled || settings.DurationDays == 0 || settings.StartEpoch == 0 {
		return 100, 0
	}
	elapsed := int((now.Unix() - int64(settings.StartEpoch)) / 86400)
	if elapsed < 0 {
		elapsed = 0
	}
	remaining := int(settings.DurationDays) - elapsed
	if remaining < 0 {
		remaining = 0
	}
	pct := int(settings.StartPercent) + (100-int(settings.StartPercent))*elapsed/int(settings.DurationDays)
	if pct > 100 {
		pct = 100
	}
	return pct, remaining
}

func lunarResponse(settings domain.LunarSettings, runtime domain.RuntimeState, status automation.LunarStatusSnapshot, active bool) map[string]any {
	return map[string]any{
		"enabled": settings.Enabled, "active": active,
		"phase": status.Phase, "illumination": status.Illumination, "phase_name": status.PhaseName,
		"start": settings.Start, "end": settings.End, "clamp_start": settings.ClampStart, "clamp_end": settings.ClampEnd,
		"effective_start": status.EffectiveStart, "effective_end": status.EffectiveEnd, "shift_minutes": status.ShiftMinutes,
		"max_intensity": settings.MaxIntensity, "day_threshold": settings.DayThreshold, "track_moonrise": settings.TrackMoonrise,
		"stopped": runtime.LunarStopped,
	}
}

func (a *Application) backup(snapshot domain.Snapshot, lampName string) map[string]any {
	return map[string]any{
		"kind": "k7controller_backup", "schema": 1, "exported_at": a.clock.Now().UnixMilli(),
		"controller": map[string]any{"device": snapshot.Config.Model, "lamp_name": lampName},
		"config":     map[string]any{"host": a.cfg.LampHost, "port": a.cfg.LampPort, "device": snapshot.Config.Model},
		"state": map[string]any{
			"name": lampName, "mode": modeOf(snapshot.Runtime), "auto_mode": snapshot.Runtime.ManualOutput == nil,
			"active_preset": snapshot.Config.ActivePreset, "schedule_shift_minutes": snapshot.Config.ScheduleShiftMinutes,
			"master_brightness": snapshot.Config.MasterBrightness, "schedule": scheduleRows(snapshot.Config.BaseSchedule),
			"manual": snapshot.ManualChannels, "first_run": a.firstRun,
			"ramp": snapshot.Runtime.SmoothRampActive, "ramp_consent": snapshot.Runtime.RampConsent,
			"lunar":         snapshot.Runtime.LunarActive && !snapshot.Runtime.LunarStopped,
			"feed_duration": snapshot.Config.TimedModes.FeedDurationMinutes, "feed_intensity": snapshot.Config.TimedModes.FeedIntensity,
			"maintenance_duration": snapshot.Config.TimedModes.MaintenanceDurationMinutes, "maintenance_intensity": snapshot.Config.TimedModes.MaintenanceIntensity,
		},
		"lunar": snapshot.Config.Lunar, "siesta": snapshot.Config.Siesta, "acclimation": snapshot.Config.Acclimation, "seasonal": snapshot.Config.Seasonal,
		"profiles": mustProfiles(snapshot.Profiles), "schedule_known": snapshot.ScheduleKnown, "runtime": snapshot.Runtime,
	}
}

func mustProfiles(values map[string]json.RawMessage) map[string]any {
	out, err := decodeProfiles(values)
	if err != nil {
		return map[string]any{}
	}
	return out
}

func (a *Application) restoreBackup(ctx context.Context, body map[string]json.RawMessage) (any, error) {
	var lunarOneShot *bool
	backup := body
	if raw, ok := body["backup"]; ok {
		var decoded map[string]json.RawMessage
		if err := json.Unmarshal(raw, &decoded); err != nil {
			return nil, apiInvalid(err)
		}
		backup = decoded
	}
	var kind string
	_ = decodeObject(backup, "kind", &kind)
	var schema int
	_ = decodeObject(backup, "schema", &schema)
	if (kind != "k7controller_backup" && kind != "k7_pc_bridge_backup") || schema != 1 {
		return nil, apiInvalid(fmt.Errorf("unsupported backup format"))
	}
	var state map[string]json.RawMessage
	if err := decodeObject(backup, "state", &state); err != nil {
		return nil, apiInvalid(err)
	}
	var rows [][]int
	if err := decodeObject(state, "schedule", &rows); err != nil {
		return nil, apiInvalid(err)
	}
	schedule, err := parseSchedule(rows)
	if err != nil {
		return nil, apiInvalid(err)
	}
	manual, err := channelArray(state, "manual")
	if err != nil {
		return nil, apiInvalid(err)
	}
	var mode string
	_ = decodeObject(state, "mode", &mode)
	var controller map[string]json.RawMessage
	_ = decodeObject(backup, "controller", &controller)
	var backupConfig map[string]json.RawMessage
	_ = decodeObject(backup, "config", &backupConfig)
	var modelName string
	if controller != nil {
		_ = decodeObject(controller, "device", &modelName)
	}
	if modelName == "" {
		_ = decodeObject(backupConfig, "device", &modelName)
	}
	var model domain.DeviceModel
	if modelName != "" {
		model = domain.DeviceModel(strings.ToLower(strings.TrimSpace(modelName)))
		if err := model.Validate(); err != nil {
			return nil, apiInvalid(fmt.Errorf("backup device: %w", err))
		}
	}
	a.mu.RLock()
	configuredModel := a.snapshot.Config.Model
	a.mu.RUnlock()
	if model != "" && model != configuredModel {
		return nil, apiInvalid(fmt.Errorf("backup model %s does not match configured model %s; explicitly reconcile the model before restoring this backup", model, configuredModel))
	}
	err = a.saveServiceSnapshot(ctx, func(s *domain.Snapshot) error {
		s.Config.BaseSchedule = schedule
		s.ManualChannels = manual
		s.ScheduleKnown = true
		if model != "" {
			s.Config.Model = model
		}
		if mode == "manual" {
			value := manual
			s.Runtime.ManualOutput = &value
		} else {
			s.Runtime.ManualOutput = nil
		}
		if autoMode, ok := boolValue(state["auto_mode"]); ok {
			if autoMode {
				s.Runtime.ManualOutput = nil
			} else {
				value := manual
				s.Runtime.ManualOutput = &value
			}
		}
		if value, e := integer(state, "schedule_shift_minutes"); e == nil {
			s.Config.ScheduleShiftMinutes = value
		}
		if value, e := integer(state, "master_brightness"); e == nil {
			if value < 0 || value > domain.MaxMasterBrightness {
				return fmt.Errorf("backup master brightness is outside supported range")
			}
			s.Config.MasterBrightness = uint8(value)
		}
		for key, target := range map[string]any{
			"feed_duration":         &s.Config.TimedModes.FeedDurationMinutes,
			"feed_intensity":        &s.Config.TimedModes.FeedIntensity,
			"maintenance_duration":  &s.Config.TimedModes.MaintenanceDurationMinutes,
			"maintenance_intensity": &s.Config.TimedModes.MaintenanceIntensity,
		} {
			if value, e := integer(state, key); e == nil {
				if e := json.Unmarshal([]byte(strconv.Itoa(value)), target); e != nil {
					return e
				}
			}
		}
		if value, ok := state["active_preset"]; ok {
			_ = json.Unmarshal(value, &s.Config.ActivePreset)
		}
		for key, target := range map[string]any{"lunar": &s.Config.Lunar, "siesta": &s.Config.Siesta, "acclimation": &s.Config.Acclimation, "seasonal": &s.Config.Seasonal} {
			raw := backup[key]
			if len(raw) == 0 && isJSONObject(state[key]) {
				raw = state[key]
			}
			if len(raw) > 0 {
				if key == "lunar" && isJSONObject(raw) {
					var lunarState map[string]json.RawMessage
					if json.Unmarshal(raw, &lunarState) == nil {
						if active, ok := boolValue(lunarState["active"]); ok {
							s.Runtime.LunarActive = active
							s.Runtime.LunarStopped = !active
						}
					}
				}
				if e := json.Unmarshal(raw, target); e != nil {
					return e
				}
			}
		}
		if active, ok := boolValue(state["lunar"]); ok {
			s.Runtime.LunarActive = active
			s.Runtime.LunarStopped = !active
			lunarOneShot = &active
		}
		if ramp, ok := boolValue(state["ramp"]); ok {
			s.Runtime.SmoothRampActive = ramp
		}
		if consent, ok := boolValue(state["ramp_consent"]); ok {
			s.Runtime.RampConsent = consent
		}
		if raw := backup["profiles"]; len(raw) > 0 {
			var profiles map[string]json.RawMessage
			if e := json.Unmarshal(raw, &profiles); e != nil {
				return e
			}
			s.Profiles = profiles
		}
		if raw := backup["runtime"]; len(raw) > 0 {
			var runtime domain.RuntimeState
			if e := json.Unmarshal(raw, &runtime); e != nil {
				return e
			}
			s.Runtime.LunarActive = runtime.LunarActive
			s.Runtime.LunarStopped = runtime.LunarStopped
			s.Runtime.SmoothRampActive = runtime.SmoothRampActive
			s.Runtime.RampConsent = runtime.RampConsent
			s.Runtime.TimedMode = runtime.TimedMode
		}
		return nil
	})
	if err != nil {
		return nil, apiSaveFailure(err)
	}
	a.mu.Lock()
	a.firstRun = false
	a.mu.Unlock()
	if lunarOneShot == nil {
		a.schedulePush()
	} else {
		input := a.automationInput(a.clock.Now())
		if input.Clock.Validity != contracts.ClockValid {
			return map[string]any{"ok": true, "reboot_recommended": false, "output_deferred": true, "clock_fault": input.Clock.Fault}, nil
		}
		engine, ok := a.engine.(lunarActions)
		if !ok {
			return nil, apiUnavailable(fmt.Errorf("automation engine does not support Lunar transitions"))
		}
		var result automation.LunarActionResult
		if *lunarOneShot {
			result, err = engine.StartLunar(input)
		} else {
			result, err = engine.StopLunar(input)
		}
		if err != nil {
			return nil, apiInvalid(err)
		}
		a.setEvaluation(result.Output, input.At)
		if result.Apply {
			a.queue(result.Output.Desired, result.Output.Source)
		}
	}
	return map[string]any{"ok": true, "reboot_recommended": false}, nil
}

func boolValue(raw json.RawMessage) (bool, bool) {
	if len(raw) == 0 {
		return false, false
	}
	var value bool
	if err := json.Unmarshal(raw, &value); err != nil {
		return false, false
	}
	return value, true
}

func isJSONObject(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var value map[string]json.RawMessage
	return json.Unmarshal(raw, &value) == nil && value != nil
}
