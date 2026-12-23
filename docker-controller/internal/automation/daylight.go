package automation

import (
	"math"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

type DaylightPlan struct {
	Sunrise  string  `json:"sunrise"`
	Sunset   string  `json:"sunset"`
	Noon     string  `json:"noon"`
	Natural  int     `json:"natural"`
	Duration int     `json:"duration"`
	Original int     `json:"original"`
	Limited  bool    `json:"limited"`
	Dose     float64 `json:"dose"`
	Capped   bool    `json:"capped"`
	Fallback string  `json:"fallback"`
	start    int
	center   time.Time
	gain     float64
}

// The longest uninterrupted dark interval separates one day from the
// next. Keep both zero endpoints of the lit curve, including overnight days.
func daylightSpan(s domain.Schedule) (start, length, peak int) {
	longest := 0
	for i, row := range s {
		for _, v := range row.Channels {
			peak = max(peak, int(v))
		}
		if row.Channels != (domain.Channels{}) {
			continue
		}
		for j := 1; j < len(s); j++ {
			next := s[(i+j)%len(s)]
			if next.Channels != (domain.Channels{}) {
				break
			}
			gap := wrap(int(next.MinuteOfDay) - int(row.MinuteOfDay))
			if gap > longest {
				longest = gap
				start = int(next.MinuteOfDay)
			}
		}
	}
	return start, 1440 - longest, peak
}

// PlanDaylight is shared by the read-only preview and managed output.
// at is in the aquarium zone. Config has already passed validation.
func PlanDaylight(cfg domain.ControllerConfig, at time.Time) DaylightPlan {
	day, shift, _, err := reefFrame(cfg.Reef, at)
	if err != nil {
		return DaylightPlan{Fallback: "Invalid reef location"}
	}
	shift += time.Duration(cfg.ScheduleShiftMinutes) * time.Minute
	center := day.noon.Add(shift).In(at.Location())
	start, original, peak := daylightSpan(cfg.BaseSchedule)
	p := DaylightPlan{Original: original, start: start, center: center, gain: 1, Noon: center.Round(time.Minute).Format("15:04")}
	if day.rise.IsZero() || day.set.IsZero() || day.set.Sub(day.rise) < time.Minute {
		p.Fallback = "No sunrise or sunset"
		return p
	}
	p.Natural = round(day.set.Sub(day.rise).Minutes())
	if peak == 0 || original == 1440 {
		p.Sunrise = day.rise.Add(shift).In(at.Location()).Round(time.Minute).Format("15:04")
		p.Sunset = day.set.Add(shift).In(at.Location()).Round(time.Minute).Format("15:04")
		p.Fallback = "Schedule needs light and two consecutive dark points"
		return p
	}
	limit := cfg.Daylight.LimitMinutes
	p.Duration = max(original-limit, min(original+limit, p.Natural))
	p.Limited = p.Duration != p.Natural
	if cfg.Daylight.Compensate {
		target := float64(original) / float64(p.Duration)
		// Channel caps are already baked into the saved curve. Never
		// boost a shorter day above those peaks.
		p.gain = min(target, 1)
		p.Capped = p.gain < target
	}
	p.Dose = 100 * p.gain * float64(p.Duration) / float64(original)
	// Keep transit fixed, scaling the very small dawn/dusk asymmetry too.
	before := day.noon.Sub(day.rise).Seconds() / day.set.Sub(day.rise).Seconds()
	p.Sunrise = center.Add(-minutes(before * float64(p.Duration))).Round(time.Minute).Format("15:04")
	p.Sunset = center.Add(minutes((1 - before) * float64(p.Duration))).Round(time.Minute).Format("15:04")
	p.center = center.Add(minutes((.5 - before) * float64(p.Duration)))
	return p
}

func (p DaylightPlan) sample(s domain.Schedule, at time.Time, acclimation int) domain.Channels {
	delta := at.Sub(p.center).Minutes()
	delta -= 1440 * math.Round(delta/1440)
	fraction := delta/float64(p.Duration) + .5
	if fraction <= 0 || fraction >= 1 {
		return domain.Channels{}
	}
	minute := math.Mod(float64(p.start)+fraction*float64(p.Original), 1440)
	for i, a := range s {
		b := s[(i+1)%len(s)]
		span := wrap(int(b.MinuteOfDay) - int(a.MinuteOfDay))
		elapsed := math.Mod(minute-float64(a.MinuteOfDay)+1440, 1440)
		if elapsed >= float64(span) {
			continue
		}
		var out domain.Channels
		for c, v := range a.Channels {
			value := float64(v) + float64(int(b.Channels[c])-int(v))*elapsed/float64(span)
			out[c] = uint8(min(100, round(value*p.gain*float64(acclimation)/100)))
		}
		return out
	}
	return domain.Channels{}
}

func scheduledAt(cfg domain.ControllerConfig, s domain.Schedule, at time.Time) domain.Channels {
	if cfg.Daylight.Enabled {
		if p := PlanDaylight(cfg, at); p.Fallback == "" {
			return p.sample(cfg.BaseSchedule, at, acclimationPercent(cfg.Acclimation, at))
		}
	}
	return interpolateAt(s, at)
}
