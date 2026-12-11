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
	firstRun, lampName, lastRead, lastPushed := a.firstRun, a.lampName, a.lastReadAt, a.lastPushedAt
	warnings := append([]string(nil), a.lastWarnings...)
	a.mu.RUnlock()
	now := a.clock.Now()
	switch resource {
	case "config":
		return map[string]any{"host": a.cfg.LampHost, "port": a.cfg.LampPort, "device": snapshot.Config.Model}, nil
	case "state":
		return map[string]any{"name": lampName, "mode": modeOf(snapshot.Runtime), "active_preset": snapshot.Config.ActivePreset, "first_run": firstRun, "schedule_shift_minutes": snapshot.Config.ScheduleShiftMinutes, "schedule": scheduleRows(snapshot.Config.BaseSchedule), "manual": snapshot.ManualChannels, "clock_set": now.Unix() > 1700000000, "schedule_known": snapshot.ScheduleKnown, "last_read_at": optionalTime(lastRead), "last_pushed_at": optionalTime(lastPushed)}, nil
	case "master":
		return map[string]any{"value": snapshot.Config.MasterBrightness}, nil
	case "lunar":
		lunarStatus, err := automation.LunarStatus(snapshot.Config.Lunar, now, snapshot.Config.Timezone)
		if err != nil {
			return nil, err
		}
		active := snapshot.Runtime.LunarActive
		if snapshot.ScheduleKnown && snapshot.Config.Lunar.Enabled && !snapshot.Runtime.LunarStopped {
			if result, evalErr := a.evaluate(now); evalErr == nil && result.Source == "lunar" {
				active = true
			}
		}
		return lunarResponse(snapshot.Config.Lunar, snapshot.Runtime, lunarStatus, active), nil
	case "siesta":
		active := siestaActive(snapshot.Config.Siesta, now, snapshot.Config.ScheduleShiftMinutes)
		return map[string]any{"enabled": snapshot.Config.Siesta.Enabled, "active": active, "start": snapshot.Config.Siesta.Start, "duration": snapshot.Config.Siesta.DurationMins, "duration_mins": snapshot.Config.Siesta.DurationMins, "intensity": snapshot.Config.Siesta.Intensity}, nil
	case "acclimation":
		pct, remaining := acclimationStatus(snapshot.Config.Acclimation, now)
		return map[string]any{"enabled": snapshot.Config.Acclimation.Enabled, "start_percent": snapshot.Config.Acclimation.StartPercent, "duration_days": snapshot.Config.Acclimation.DurationDays, "start_epoch": snapshot.Config.Acclimation.StartEpoch, "current_percent": pct, "days_remaining": remaining}, nil
	case "seasonal":
		return map[string]any{"enabled": snapshot.Config.Seasonal.Enabled, "max_shift_minutes": snapshot.Config.Seasonal.MaxShiftMinutes, "current_shift_minutes": 0}, nil
	case "ramp":
		return map[string]any{"active": snapshot.Runtime.SmoothRampActive, "consent": snapshot.Runtime.RampConsent}, nil
	case "feed":
		return timedStatus(snapshot.Runtime.TimedMode, domain.ModeFeed, snapshot.Config.TimedModes.FeedDurationMinutes, snapshot.Config.TimedModes.FeedIntensity, now), nil
	case "maintenance":
		return timedStatus(snapshot.Runtime.TimedMode, domain.ModeMaintenance, snapshot.Config.TimedModes.MaintenanceDurationMinutes, snapshot.Config.TimedModes.MaintenanceIntensity, now), nil
	case "warnings":
		items := make([]map[string]string, 0, len(warnings))
		for _, warning := range warnings {
			items = append(items, map[string]string{"level": "warning", "message": warning})
		}
		return map[string]any{"items": items}, nil
	case "output":
		status := a.ControllerStatus()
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
		return map[string]any{
			"source": status.Automation.CurrentMode, "last_write_ok": status.Output.LastAttempted != nil && status.Output.LastError == "" && status.Lamp.Connection == contracts.ConnectionConnected,
			"has_target": snapshot.ScheduleKnown, "has_sent": status.Output.LastAttempted != nil,
			"target_age_ms": targetAge, "sent_age_ms": sentAge, "target": status.Output.Desired, "sent": sent,
			"unknown": true, "last_error": status.Output.LastError,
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
	case "config":
		var host string
		if decodeObject(body, "host", &host) == nil && host != a.cfg.LampHost {
			return nil, apiInvalid(fmt.Errorf("lamp host is controlled by K7_HOST; update the environment and restart"))
		}
		var device string
		if decodeObject(body, "device", &device) == nil {
			candidate := domain.DeviceModel(strings.ToLower(strings.TrimSpace(device)))
			if err := candidate.Validate(); err != nil {
				return nil, apiInvalid(err)
			}
			if err := a.saveSnapshot(ctx, func(s *domain.Snapshot) error { s.Config.Model = candidate; return nil }); err != nil {
				return nil, err
			}
		}
		return a.Get(ctx, "config")
	case "master":
		value, err := integer(body, "value")
		if err != nil || value < 0 || value > domain.MaxMasterBrightness {
			return nil, apiInvalid(fmt.Errorf("master brightness must be 0–%d", domain.MaxMasterBrightness))
		}
		if err := a.saveSnapshot(ctx, func(s *domain.Snapshot) error { s.Config.MasterBrightness = uint8(value); return nil }); err != nil {
			return nil, err
		}
		a.schedulePush()
		return map[string]any{"value": value}, nil
	case "lunar":
		if err := a.saveSnapshot(ctx, func(s *domain.Snapshot) error { return mergeJSON(body, &s.Config.Lunar) }); err != nil {
			return nil, apiInvalid(err)
		}
		a.schedulePush()
		return a.Get(ctx, "lunar")
	case "siesta":
		if err := a.saveSnapshot(ctx, func(s *domain.Snapshot) error { return mergeJSON(body, &s.Config.Siesta) }); err != nil {
			return nil, apiInvalid(err)
		}
		a.schedulePush()
		return a.Get(ctx, "siesta")
	case "acclimation":
		if err := a.saveSnapshot(ctx, func(s *domain.Snapshot) error {
			wasEnabled := s.Config.Acclimation.Enabled
			if err := mergeJSON(body, &s.Config.Acclimation); err != nil {
				return err
			}
			if s.Config.Acclimation.Enabled && !wasEnabled && s.Config.Acclimation.StartEpoch == 0 {
				s.Config.Acclimation.StartEpoch = uint32(a.clock.Now().Unix())
			}
			return nil
		}); err != nil {
			return nil, apiInvalid(err)
		}
		a.schedulePush()
		return a.Get(ctx, "acclimation")
	case "seasonal":
		if err := a.saveSnapshot(ctx, func(s *domain.Snapshot) error { return mergeJSON(body, &s.Config.Seasonal) }); err != nil {
			return nil, apiInvalid(err)
		}
		a.schedulePush()
		return a.Get(ctx, "seasonal")
	default:
		return nil, apiNotFound(resource)
	}
}

func (a *Application) Command(ctx context.Context, action string, body map[string]json.RawMessage) (any, error) {
	switch action {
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
		a.mu.RUnlock()
		for i := range channels {
			value := (int(channels[i])*int(master) + 50) / 100
			if value > 100 {
				value = 100
			}
			channels[i] = uint8(value)
		}
		if err := a.lamp.Preview(ctx, channels); err != nil {
			a.recordLampError(err)
			return nil, apiUnavailable(err)
		}
		a.refreshTransportStatus()
		return map[string]bool{"ok": true}, nil
	case "hand":
		channels, err := channelArray(body, "channels")
		if err != nil {
			return nil, apiInvalid(err)
		}
		if err := a.saveSnapshot(ctx, func(s *domain.Snapshot) error {
			s.ManualChannels = channels
			manual := channels
			s.Runtime.ManualOutput = &manual
			return nil
		}); err != nil {
			return nil, err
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
		if err := a.saveSnapshot(ctx, func(s *domain.Snapshot) error {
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
			return nil, apiInvalid(err)
		}
		a.mu.Lock()
		a.firstRun = false
		a.lastPushedAt = a.clock.Now()
		a.mu.Unlock()
		a.schedulePush()
		return map[string]bool{"ok": true}, nil
	case "time":
		if err := a.lamp.SyncClock(ctx, a.clock.Now()); err != nil {
			a.recordLampError(err)
			return nil, apiUnavailable(err)
		}
		a.refreshTransportStatus()
		return map[string]bool{"ok": true}, nil
	case "profiles.save":
		var name string
		if err := decodeObject(body, "name", &name); err != nil || strings.TrimSpace(name) == "" {
			return nil, apiInvalid(fmt.Errorf("profile name required"))
		}
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		if err := a.saveSnapshot(ctx, func(s *domain.Snapshot) error {
			if s.Profiles == nil {
				s.Profiles = make(map[string]json.RawMessage)
			}
			s.Profiles[strings.TrimSpace(name)] = encoded
			return nil
		}); err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, nil
	case "profiles.delete":
		var name string
		if err := decodeObject(body, "name", &name); err != nil || name == "" {
			return nil, apiInvalid(fmt.Errorf("profile name required"))
		}
		if err := a.saveSnapshot(ctx, func(s *domain.Snapshot) error { delete(s.Profiles, name); return nil }); err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, nil
	case "ramp.start", "ramp.stop", "ramp.tick":
		if err := a.saveSnapshot(ctx, func(s *domain.Snapshot) error {
			s.Runtime.SmoothRampActive = action != "ramp.stop"
			s.Runtime.RampConsent = action != "ramp.stop"
			return nil
		}); err != nil {
			return nil, err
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
		if err := a.saveSnapshot(ctx, func(s *domain.Snapshot) error {
			s.Runtime.TimedMode = timed
			if kind == domain.ModeFeed {
				s.Config.TimedModes.FeedDurationMinutes = uint16(duration)
				s.Config.TimedModes.FeedIntensity = uint8(intensity)
			} else {
				s.Config.TimedModes.MaintenanceDurationMinutes = uint16(duration)
				s.Config.TimedModes.MaintenanceIntensity = uint8(intensity)
			}
			return nil
		}); err != nil {
			return nil, err
		}
		a.schedulePush()
		return map[string]bool{"ok": true}, nil
	case "feed.stop", "maintenance.stop":
		kind := domain.ModeFeed
		if action == "maintenance.stop" {
			kind = domain.ModeMaintenance
		}
		if err := a.saveSnapshot(ctx, func(s *domain.Snapshot) error {
			if s.Runtime.TimedMode != nil && s.Runtime.TimedMode.Kind == kind {
				s.Runtime.TimedMode = nil
			}
			return nil
		}); err != nil {
			return nil, err
		}
		a.schedulePush()
		return map[string]bool{"ok": true}, nil
	case "lunar.start", "lunar.stop":
		engine, ok := a.engine.(lunarActions)
		if !ok {
			return nil, apiUnavailable(fmt.Errorf("automation engine does not support Lunar transitions"))
		}
		if err := a.saveSnapshot(ctx, func(s *domain.Snapshot) error {
			if action == "lunar.start" {
				s.Runtime.LunarActive = true
				s.Runtime.LunarStopped = false
			} else {
				s.Runtime.LunarActive = false
				s.Runtime.LunarStopped = true
			}
			return nil
		}); err != nil {
			return nil, err
		}
		input := a.automationInput(a.clock.Now())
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
			a.queue(result.Output.Desired, result.Output.Source)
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
		"tracked_lunar": true, "acclimation": true, "seasonal_daylength": true,
		"feed_mode": true, "maintenance_mode": true, "setup_portal": false, "logs": false,
		"persistent_controller_clock": true,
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
	snapshot := a.snapshot
	a.mu.RUnlock()
	return contracts.AutomationInput{Config: snapshot.Config, Runtime: snapshot.Runtime, At: at, Zone: snapshot.Config.Timezone}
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
func apiNotFound(resource string) error {
	return fmt.Errorf("%w: unknown resource %q", api.ErrNotFound, resource)
}
