package automation

import (
	"context"
	"fmt"
	"math"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

type lunarSky struct {
	site   domain.ReefSettings
	offset time.Duration
}

func skyFor(cfg domain.ControllerConfig, at time.Time) (lunarSky, error) {
	site, err := cfg.Reef.Resolve()
	if err != nil {
		return lunarSky{}, err
	}
	reef, err := ReefTime(site, at)
	return lunarSky{site, reef.Sub(at) - time.Duration(cfg.ScheduleShiftMinutes)*time.Minute}, err
}

func (s lunarSky) position(at time.Time) moonPosition {
	return moonAt(at.Add(s.offset), s.site.Latitude, s.site.Longitude)
}

func (s lunarSky) target(l domain.LunarSettings, scheduled domain.Channels, at time.Time) int {
	return moonTarget(l, scheduled, at, s.position(at))
}

func darkStart(at time.Time, minute, day int) time.Time {
	y, m, d := at.Date()
	return time.Date(y, m, d+day, minute/60, minute%60, 0, 0, at.Location())
}

func moonTarget(l domain.LunarSettings, scheduled domain.Channels, at time.Time, m moonPosition) int {
	if m.altitude <= 0 || !scheduleAllowsLunar(scheduled, l.DayThreshold) {
		return 0
	}
	start, _ := parseMinute(l.Start)
	end, _ := parseMinute(l.End)
	dark, _ := parseMinute(l.DarkStart)
	now := at.Hour()*60 + at.Minute()
	elapsed, length := wrap(now-start), wrap(end-start)
	if elapsed >= length {
		return 0
	}
	edge := min(elapsed, length-elapsed)
	fade, darkNow := darkBoundary(l, at, dark)
	if darkNow {
		return 0
	}
	edge = min(edge, fade)
	scale := min(1.0, float64(edge)/15, m.altitude/3)
	if l.ScaleElevation {
		scale *= math.Sin(m.altitude * math.Pi / 180)
	}
	return round(float64(l.MaxIntensity) * m.fraction * scale)
}

func darkBoundary(l domain.LunarSettings, at time.Time, dark int) (int, bool) {
	if l.DarkMinutes == 1440 {
		return 0, true
	}
	edge := 1440
	if l.DarkMinutes > 0 {
		for day := -1; day <= 1; day++ {
			begin := darkStart(at, dark, day)
			endDark := begin.Add(time.Duration(l.DarkMinutes) * time.Minute)
			if at.Before(begin) {
				edge = min(edge, int(begin.Sub(at)/time.Minute))
			} else if at.Before(endDark) {
				return 0, true
			} else {
				edge = min(edge, int(at.Sub(endDark)/time.Minute))
			}
		}
	}
	return edge, false
}

func AstronomicalStatus(cfg domain.ControllerConfig, at time.Time) (LunarStatusSnapshot, error) {
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return LunarStatusSnapshot{}, err
	}
	sky, err := skyFor(cfg, at.In(loc))
	if err != nil {
		return LunarStatusSnapshot{}, err
	}
	m := sky.position(at)
	return LunarStatusSnapshot{Phase: m.phase, Illumination: round(m.fraction * 100), PhaseName: lunarPhaseName(float32(m.phase)), EffectiveStart: cfg.Lunar.Start, EffectiveEnd: cfg.Lunar.End}, nil
}

type LunarDay struct {
	Date         string   `json:"date"`
	Phase        string   `json:"phase"`
	Illumination int      `json:"illumination"`
	Rise         string   `json:"rise"`
	Set          string   `json:"set"`
	Windows      []string `json:"windows"`
	Darkness     string   `json:"darkness"`
	Peak         int      `json:"peak"`
}

func LunarCalendar(ctx context.Context, in contracts.AutomationInput) ([]LunarDay, error) {
	loc, err := inputLocation(in)
	if err != nil {
		return nil, err
	}
	y, m, d := in.At.In(loc).Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, loc)
	l := in.Config.Lunar
	if !l.Astronomical {
		return nil, fmt.Errorf("select astronomical Lunar first")
	}
	days := make([]LunarDay, 0, 30)
	dark, _ := parseMinute(l.DarkStart)
	for i := 0; i < 30; i++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		end := day.AddDate(0, 0, 1)
		in.At = day
		result, err := New().Evaluate(in)
		if err != nil {
			return nil, err
		}
		sky, err := skyFor(in.Config, day)
		if err != nil {
			return nil, err
		}
		noon := sky.position(day.Add(end.Sub(day) / 2))
		row := LunarDay{Date: day.Format("2006-01-02"), Phase: lunarPhaseName(float32(noon.phase)), Illumination: round(noon.fraction * 100), Windows: []string{}}
		if l.DarkMinutes > 0 {
			begin := darkStart(day, dark, 0)
			row.Darkness = begin.Format("15:04") + "–" + begin.Add(time.Duration(l.DarkMinutes)*time.Minute).Format("15:04")
			if l.DarkMinutes == 1440 {
				row.Darkness = "All day"
			}
		}
		above := sky.position(day.Add(-time.Minute)).altitude > 0
		label := "15:04"
		if end.Sub(day) != 24*time.Hour {
			label = "15:04 MST"
		}
		open := ""
		var plan DaylightPlan
		var reefZone *time.Location
		if in.Config.Daylight.Enabled {
			plan = PlanDaylight(in.Config, day)
			if sky.site.Alignment == "realtime" {
				reefZone, err = time.LoadLocation(sky.site.Timezone)
				if err != nil {
					return nil, err
				}
			}
		}

		for t := day; t.Before(end); t = t.Add(time.Minute) {
			pos := sky.position(t)
			if visible := pos.altitude > 0; above != visible {
				if visible {
					row.Rise = t.Format(label)
				} else {
					row.Set = t.Format(label)
				}
				above = visible
			}
			scheduled := interpolateAt(result.EffectiveSchedule, t)
			if in.Config.Daylight.Enabled {
				if reefZone != nil && t.In(reefZone).Day() != t.Add(-time.Minute).In(reefZone).Day() {
					plan = PlanDaylight(in.Config, t)
				}
				if plan.Duration > 0 {
					scheduled = plan.sample(in.Config.BaseSchedule, t, acclimationPercent(in.Config.Acclimation, t))
				}
			}
			pct := moonTarget(l, scheduled, t, pos)
			row.Peak = max(row.Peak, pct)
			if pct > 0 && open == "" {
				open = t.Format(label)
			}
			if pct == 0 && open != "" {
				row.Windows = append(row.Windows, open+"–"+t.Format(label))
				open = ""
			}
		}
		if open != "" {
			row.Windows = append(row.Windows, open+"–24:00")
		}
		days = append(days, row)
		day = end
	}
	return days, nil
}
