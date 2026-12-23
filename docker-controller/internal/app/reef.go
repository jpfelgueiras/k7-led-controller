package app

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/automation"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

func reefStatus(c domain.ControllerConfig) map[string]any {
	r, _ := c.Reef.Resolve()
	daylight := c.Daylight
	if c.Reef == (domain.ReefSettings{}) {
		daylight.LimitMinutes = 120
	}
	return map[string]any{"reef": r, "daylight": daylight, "sites": domain.ReefSites(), "timezone": c.Timezone, "shift": c.ScheduleShiftMinutes, "fixed": c.Seasonal.Enabled}
}

// Decode full replacements so missing or null coordinates cannot become
// zero or silently inherit fields from the previous location.
func decodeReef(body map[string]json.RawMessage) (domain.ReefSettings, domain.DaylightSettings, error) {
	var r domain.ReefSettings
	var d domain.DaylightSettings
	for key, fields := range map[string][]string{
		"reef":     {"site", "latitude", "longitude", "timezone", "alignment", "noon_minutes"},
		"daylight": {"enabled", "limit_minutes", "compensate"},
	} {
		var obj map[string]json.RawMessage
		if err := decodeObject(body, key, &obj); err != nil {
			return r, d, err
		}
		if len(obj) != len(fields) {
			return r, d, errors.New("incomplete reef settings")
		}
		for _, field := range fields {
			if obj[field] == nil || string(obj[field]) == "null" {
				return r, d, errors.New("missing reef setting")
			}
		}
	}
	if err := decodeObject(body, "reef", &r); err != nil {
		return r, d, err
	}
	if err := decodeObject(body, "daylight", &d); err != nil {
		return r, d, err
	}
	return r, d, nil
}

func (a *Application) updateReef(ctx context.Context, body map[string]json.RawMessage, preview bool) (any, error) {
	r, d, err := decodeReef(body)
	if err != nil {
		return nil, apiInvalid(err)
	}
	if r.Site == "" {
		return nil, apiInvalid(errors.New("missing site"))
	}
	r, err = r.Resolve()
	if err != nil {
		return nil, apiInvalid(err)
	}
	apply := func(s *domain.Snapshot) error {
		s.Config.Reef, s.Config.Daylight = r, d
		if d.Enabled && s.NativeRamp != nil {
			return errors.New("stop native ramp first")
		}
		return s.Config.Validate()
	}
	now := a.clock.Now()
	trusted := a.currentClockStatus(now).Validity == contracts.ClockValid
	if !preview {
		if d.Enabled && !trusted {
			return nil, apiUnavailable(automation.ErrClockUntrusted)
		}
		if err := a.saveServiceSnapshot(ctx, apply); err != nil {
			return nil, apiSaveFailure(err)
		}
		a.schedulePush()
		return a.Get(ctx, "reef")
	}
	a.mu.RLock()
	s := a.snapshot
	a.mu.RUnlock()
	if err := apply(&s); err != nil {
		return nil, apiInvalid(err)
	}
	loc, err := time.LoadLocation(s.Config.Timezone)
	if err != nil {
		return nil, apiInvalid(err)
	}
	now = now.In(loc)
	if !trusted {
		now = time.Date(2024, 1, 21, 12, 0, 0, 0, loc)
	}
	rows := make([]automation.DaylightPlan, 12)
	for i := range rows {
		rows[i] = automation.PlanDaylight(s.Config, time.Date(now.Year(), time.Month(i+1), 21, 12, 0, 0, 0, loc))
	}
	return map[string]any{"clock_valid": trusted, "year": now.Year(), "months": rows, "today": automation.PlanDaylight(s.Config, now)}, nil
}
