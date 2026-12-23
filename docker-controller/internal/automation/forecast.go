package automation

import (
	"context"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

type ForecastEvent struct {
	Name   string `json:"name"`
	Minute int    `json:"minute"`
}

type DayForecast struct {
	Start    time.Time          `json:"start"`
	Timezone string             `json:"timezone"`
	Device   domain.DeviceModel `json:"device"`
	Managed  bool               `json:"managed"`
	Override string             `json:"override,omitempty"`
	Fallback string             `json:"fallback,omitempty"`
	Now      int                `json:"now"`
	Points   []domain.Channels  `json:"points"`
	Events   []ForecastEvent    `json:"events"`
	Darkness [][2]int           `json:"darkness"`
}

// Forecast projects the saved automatic schedule, excluding temporary overrides.
// Indices count elapsed minutes, so the two occurrences of a repeated hour
// remain distinct and a missing hour does not introduce invented samples.
func Forecast(ctx context.Context, in contracts.AutomationInput) (DayForecast, error) {
	if _, err := New().Evaluate(in); err != nil {
		return DayForecast{}, err
	}
	loc, err := inputLocation(in)
	if err != nil {
		return DayForecast{}, err
	}
	cfg := in.Config
	now := in.At.In(loc)
	y, m, d := now.Date()
	start := time.Date(y, m, d, 0, 0, 0, 0, loc)
	end := time.Date(y, m, d+1, 0, 0, 0, 0, loc)
	f := DayForecast{
		Start: start, Timezone: loc.String(), Device: cfg.Model,
		Managed: cfg.OutputPolicy.Managed(), Now: int(now.Sub(start) / time.Minute),
		Points: make([]domain.Channels, 0, int(end.Sub(start)/time.Minute)),
		Events: []ForecastEvent{}, Darkness: [][2]int{},
	}
	if in.Runtime.ManualOutput != nil && !in.Runtime.SmoothRampActive {
		f.Override = "manual"
	}
	if mode := in.Runtime.TimedMode; mode != nil && !now.Before(mode.StartedAt) && now.Before(mode.ExpiresAt) {
		f.Override = string(mode.Kind)
	}
	in.Runtime.ManualOutput = nil
	in.Runtime.TimedMode = nil
	sky, err := skyFor(cfg, start)
	if err != nil {
		return DayForecast{}, err
	}
	astro := cfg.Lunar.Astronomical
	dark, _ := parseMinute(cfg.Lunar.DarkStart)
	above := sky.position(start.Add(-time.Minute)).altitude > 0
	var plan DaylightPlan
	var reefZone *time.Location
	if cfg.Daylight.Enabled && sky.site.Alignment == "realtime" {
		reefZone, err = time.LoadLocation(sky.site.Timezone)
		if err != nil {
			return DayForecast{}, err
		}
	}
	for t := start; t.Before(end); t = t.Add(time.Minute) {
		if err := ctx.Err(); err != nil {
			return DayForecast{}, err
		}
		index := len(f.Points)
		if cfg.Daylight.Enabled && (index == 0 || reefZone != nil && t.In(reefZone).Day() != t.Add(-time.Minute).In(reefZone).Day()) {
			plan = PlanDaylight(cfg, t)
			if plan.Fallback != "" {
				f.Fallback = plan.Fallback
			}
		}
		if plan.Duration > 0 {
			half := minutes(float64(plan.Duration) / 2)
			if t.Equal(plan.center.Add(-half).Round(time.Minute)) {
				f.Events = append(f.Events, ForecastEvent{"Sunrise", index})
			}
			if t.Equal(plan.center.Add(half).Round(time.Minute)) {
				f.Events = append(f.Events, ForecastEvent{"Sunset", index})
			}
		}
		if astro {
			visible := sky.position(t).altitude > 0
			if visible != above {
				label := "Moonset"
				if visible {
					label = "Moonrise"
				}
				f.Events = append(f.Events, ForecastEvent{label, index})
				above = visible
			}
			if _, off := darkBoundary(cfg.Lunar, t, dark); off {
				n := len(f.Darkness)
				if n == 0 || f.Darkness[n-1][1] != index {
					f.Darkness = append(f.Darkness, [2]int{index, index + 1})
				} else {
					f.Darkness[n-1][1]++
				}
			}
		}
		in.At = t
		result, err := evaluateMinute(in, t, plan, &sky)
		if err != nil {
			return DayForecast{}, err
		}
		f.Points = append(f.Points, result.Desired)
	}
	return f, nil
}
