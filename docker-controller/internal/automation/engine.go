// Package automation implements deterministic, platform-independent K7 output
// calculations. The formulas and operation order mirror arduino/src/Effects.cpp
// and arduino/src/Moon.cpp.
package automation

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

const (
	synodicDays = 29.530588853
	refNewMoon  = int64(947182440)
)

type Engine struct{}

var ErrClockUntrusted = errors.New("automation clock is not validated")

// ClockValidityError marks an evaluation that cannot safely produce a new
// time-dependent output. It preserves the caller's validity and fault details
// so the application can expose the clock problem without inventing output.
type ClockValidityError struct {
	Validity contracts.ClockValidity
	Fault    string
}

func (e *ClockValidityError) Error() string {
	if e.Fault != "" {
		return fmt.Sprintf("%v (%s): %s", ErrClockUntrusted, e.Validity, e.Fault)
	}
	return fmt.Sprintf("%v (%s)", ErrClockUntrusted, e.Validity)
}

func (e *ClockValidityError) Is(target error) bool { return target == ErrClockUntrusted }

// LunarActionResult describes the state and optional one-shot output produced
// by an explicit Lunar API transition. Apply is false when the corresponding
// firmware helper would not send an output at this instant. It does not imply
// lamp acknowledgement.
type LunarActionResult struct {
	Runtime domain.RuntimeState
	Output  contracts.AutomationResult
	Apply   bool
}

// LunarStatusSnapshot contains the lunar-cycle details consumed by the shared
// UI. Times are expressed in the configured controller timezone.
type LunarStatusSnapshot struct {
	Phase          float64
	Illumination   int
	PhaseName      string
	EffectiveStart string
	EffectiveEnd   string
	ShiftMinutes   int
}

// New returns a stateless evaluator.
func New() Engine { return Engine{} }

// LunarStatus calculates the same phase and tracked window used by the output
// evaluator without performing I/O.
func LunarStatus(settings domain.LunarSettings, at time.Time, timezone string) (LunarStatusSnapshot, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return LunarStatusSnapshot{}, fmt.Errorf("load Lunar timezone: %w", err)
	}
	phase := moonPhase(at)
	illumination := (1 - math.Cos(float64(phase)*2*math.Pi)) / 2
	start, end, shift := effectiveLunarWindow(settings, at.In(loc))
	return LunarStatusSnapshot{
		Phase: float64(phase), Illumination: round(illumination * 100),
		PhaseName: lunarPhaseName(phase), EffectiveStart: formatMinute(start),
		EffectiveEnd: formatMinute(end), ShiftMinutes: shift,
	}, nil
}

// Evaluate calculates the output for one immutable configuration/runtime snapshot.
func (Engine) Evaluate(in contracts.AutomationInput) (contracts.AutomationResult, error) {
	cfg, at := in.Config, in.At
	if err := cfg.Validate(); err != nil {
		return contracts.AutomationResult{}, fmt.Errorf("invalid automation config: %w", err)
	}
	if err := in.Runtime.ValidateForModel(cfg.Model); err != nil {
		return contracts.AutomationResult{}, fmt.Errorf("invalid automation runtime: %w", err)
	}
	if in.Clock.Validity != contracts.ClockValid {
		return contracts.AutomationResult{}, &ClockValidityError{Validity: in.Clock.Validity, Fault: in.Clock.Fault}
	}
	if at.IsZero() || !timeIsSane(at) {
		return contracts.AutomationResult{}, &ClockValidityError{
			Validity: contracts.ClockInvalid,
			Fault:    "evaluation instant is outside the accepted host-clock range",
		}
	}
	if in.Runtime.SmoothRampActive && !in.Runtime.RampConsent {
		return contracts.AutomationResult{}, fmt.Errorf("smooth ramp is active without recorded consent")
	}
	if m := in.Runtime.TimedMode; m != nil {
		if m.Intensity == 0 || m.Intensity > domain.MaxBrightness {
			return contracts.AutomationResult{}, fmt.Errorf("timed mode intensity must be between 1 and 100")
		}
		if m.StartedAt.IsZero() || m.ExpiresAt.IsZero() || m.ExpiresAt.Before(m.StartedAt) {
			return contracts.AutomationResult{}, fmt.Errorf("timed mode requires nonzero instants with expiry at or after start")
		}
	}
	zoneName := in.Zone
	if zoneName == "" {
		zoneName = cfg.Timezone
	}
	loc, err := time.LoadLocation(zoneName)
	if err != nil {
		return contracts.AutomationResult{}, fmt.Errorf("invalid timezone %q: %w", zoneName, err)
	}
	at = at.In(loc)

	var plan DaylightPlan
	if cfg.Daylight.Enabled {
		plan = PlanDaylight(cfg, at)
	}
	return evaluateMinute(in, at, plan, nil)
}

// Both live evaluation and the day forecast use this calculation. A forecast
// can reuse the reef mapping for instants on the same aquarium date.
func evaluateMinute(in contracts.AutomationInput, at time.Time, plan DaylightPlan, sky *lunarSky) (contracts.AutomationResult, error) {
	cfg, loc := in.Config, at.Location()
	shift := seasonalShift(cfg.Seasonal, at, loc) + cfg.ScheduleShiftMinutes
	acclimation := acclimationPercent(cfg.Acclimation, at)
	effective := domain.Schedule{}
	for i := range effective {
		minute := wrap(i*60 - shift)
		channels := interpolate(cfg.BaseSchedule, minute)
		for c := range channels {
			channels[c] = uint8(round(float64(float32(channels[c]) * float32(acclimation) / 100)))
		}
		if plan.Duration > 0 {
			channels = plan.sample(cfg.BaseSchedule, time.Date(at.Year(), at.Month(), at.Day(), i, 0, 0, 0, loc), acclimation)
		}
		effective[i] = domain.ScheduleRow{MinuteOfDay: uint16(i * 60), Channels: channels}
	}

	scheduled := interpolateAt(effective, at)
	if plan.Duration > 0 {
		scheduled = plan.sample(cfg.BaseSchedule, at, acclimation)
	}
	channels := scheduled
	source := "auto"
	if in.Runtime.SmoothRampActive {
		source = "ramp"
	} else if in.Runtime.ManualOutput != nil {
		channels = *in.Runtime.ManualOutput
		source = "manual"
	}

	mode := in.Runtime.TimedMode
	if mode != nil && !at.Before(mode.StartedAt) && at.Before(mode.ExpiresAt) {
		switch mode.Kind {
		case domain.ModeFeed:
			channels = feedChannels(cfg.Model, mode.Intensity)
			source = "feed"
		case domain.ModeMaintenance:
			channels = maintenanceChannels(cfg.Model, mode.Intensity)
			source = "maintenance"
		default:
			return contracts.AutomationResult{}, fmt.Errorf("unsupported timed mode %q", mode.Kind)
		}
	} else if mode != nil && mode.Kind != domain.ModeFeed && mode.Kind != domain.ModeMaintenance {
		return contracts.AutomationResult{}, fmt.Errorf("unsupported timed mode %q", mode.Kind)
	}

	if source == "auto" || source == "ramp" {
		if siestaActive(cfg.Siesta, at, shift) {
			factor := 100 - int(cfg.Siesta.Intensity)
			for c := range channels {
				channels[c] = uint8(round(float64(float32(channels[c]) * float32(factor) / 100)))
			}
		}
	}
	if source == "auto" || source == "ramp" || source == "manual" || source == "feed" || source == "maintenance" {
		applyMaster(&channels, cfg.MasterBrightness)
	}

	// The firmware's active Lunar task can replace a manual output with a
	// schedule-derived Lunar output. Automatic eligibility remains independent:
	// persisted enablement plus no stop override controls scheduled/Ramp output.
	if cfg.Lunar.Astronomical {
		if (source == "auto" || source == "ramp") && (in.Runtime.LunarActive || (cfg.Lunar.Enabled && !in.Runtime.LunarStopped)) {
			if sky == nil {
				current, err := skyFor(cfg, at)
				if err != nil {
					return contracts.AutomationResult{}, err
				}
				sky = &current
			}
			if pct := sky.target(cfg.Lunar, scheduled, at); pct > 0 {
				applyMoonlight(&channels, cfg.Model, pct)
				source = "lunar"
			}
		}
	} else {
		switch source {
		case "auto", "ramp":
			lunarEnabled := in.Runtime.LunarActive || (cfg.Lunar.Enabled && !in.Runtime.LunarStopped)
			if lunarEnabled && lunarEligible(cfg.Lunar, scheduled, at) {
				applyLunar(&channels, cfg.Model, cfg.Lunar.MaxIntensity, at)
				source = "lunar"
			}
		case "manual":
			if in.Runtime.LunarActive && lunarEligible(cfg.Lunar, scheduled, at) {
				channels = scheduled
				if siestaActive(cfg.Siesta, at, shift) {
					applySiesta(&channels, cfg.Siesta.Intensity)
				}
				applyMaster(&channels, cfg.MasterBrightness)
				applyLunar(&channels, cfg.Model, cfg.Lunar.MaxIntensity, at)
				source = "lunar"
			}
		}
	}
	next := nextEvaluation(in, at, loc, source)
	warnings := analyzeScheduleWarnings(effective, cfg.MasterBrightness, acclimation)
	if plan.Fallback != "" {
		warnings = append(warnings, "Reef daylight inactive: "+plan.Fallback)
	}
	return contracts.AutomationResult{EffectiveSchedule: effective, Desired: channels, Source: source, Warnings: warnings, NextEvaluationAt: next}, nil
}

// StartLunar models one explicit API start as a single pure evaluation. The
// source API calls startLunar() and lunarApplyNow() separately; this helper
// represents the immediate output calculation without modeling task races.
func (e Engine) StartLunar(in contracts.AutomationInput) (LunarActionResult, error) {
	in.Runtime.LunarActive = true
	in.Runtime.LunarStopped = false
	output, err := e.Evaluate(in)
	if err != nil {
		return LunarActionResult{}, err
	}
	action := LunarActionResult{Runtime: in.Runtime, Output: output}
	if in.Config.Lunar.Astronomical {
		action.Apply = output.Source == "lunar"
		return action, nil
	}
	loc, err := inputLocation(in)
	if err != nil {
		return LunarActionResult{}, err
	}
	at := in.At.In(loc)
	if !timeIsSane(at) || !lunarEligible(in.Config.Lunar, scheduledAt(in.Config, output.EffectiveSchedule, at), at) {
		return action, nil
	}
	channels := scheduledOutput(in.Config, output.EffectiveSchedule, at)
	applyLunar(&channels, in.Config.Model, in.Config.Lunar.MaxIntensity, at)
	action.Output.Desired = channels
	action.Output.Source = "lunar"
	action.Apply = true
	return action, nil
}

// StopLunar models one explicit API stop plus its immediate schedule restore
// as a single pure evaluation. The restore source ignores manual, Ramp and
// timed-mode flags just as lunarRestoreNow() does; later reconciliation must
// recalculate steady-state output from the returned Runtime state.
func (e Engine) StopLunar(in contracts.AutomationInput) (LunarActionResult, error) {
	in.Runtime.LunarActive = false
	in.Runtime.LunarStopped = true
	output, err := e.Evaluate(in)
	if err != nil {
		return LunarActionResult{}, err
	}
	action := LunarActionResult{Runtime: in.Runtime, Output: output}
	if in.Config.Lunar.Astronomical {
		action.Apply = output.Source == "auto" || output.Source == "ramp"
		return action, nil
	}
	loc, err := inputLocation(in)
	if err != nil {
		return LunarActionResult{}, err
	}
	at := in.At.In(loc)
	channels := scheduledOutput(in.Config, output.EffectiveSchedule, at)
	action.Output.Desired = channels
	action.Output.Source = "auto"
	action.Apply = timeIsSane(at)
	return action, nil
}

func inputLocation(in contracts.AutomationInput) (*time.Location, error) {
	zone := in.Zone
	if zone == "" {
		zone = in.Config.Timezone
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone %q: %w", zone, err)
	}
	return loc, nil
}

func scheduledOutput(cfg domain.ControllerConfig, schedule domain.Schedule, at time.Time) domain.Channels {
	channels := scheduledAt(cfg, schedule, at)
	shift := seasonalShift(cfg.Seasonal, at, at.Location()) + cfg.ScheduleShiftMinutes
	if siestaActive(cfg.Siesta, at, shift) {
		applySiesta(&channels, cfg.Siesta.Intensity)
	}
	applyMaster(&channels, cfg.MasterBrightness)
	return channels
}

func applyMaster(ch *domain.Channels, master uint8) {
	for c := range ch {
		ch[c] = uint8(min(100, round(float64(float32(ch[c])*float32(master)/100))))
	}
}

// analyzeScheduleWarnings mirrors ApiServer.cpp::buildWarningsDoc. The
// schedule is already shifted and acclimated; master brightness is applied to
// each 15-minute sample before the dark, daylight and peak thresholds.
func analyzeScheduleWarnings(schedule domain.Schedule, master uint8, acclimationPercent int) []string {
	const sampleStep = 15
	const sampleCount = domain.MinutesPerDay / sampleStep

	var dark [sampleCount]bool
	litSamples, peakSamples := 0, 0
	peakTotal, peakChannel := 0, 0
	for i := 0; i < sampleCount; i++ {
		channels := interpolate(schedule, i*sampleStep)
		applyMaster(&channels, master)
		total, maximum := 0, 0
		for _, value := range channels {
			total += int(value)
			maximum = max(maximum, int(value))
		}
		peakTotal = max(peakTotal, total)
		peakChannel = max(peakChannel, maximum)
	}

	darkMaxChannel := max(3, round(float64(float32(peakChannel)*float32(0.08))))
	darkMaxTotal := max(8, round(float64(float32(peakTotal)*float32(0.08))))
	daylightMinChannel := max(12, round(float64(float32(peakChannel)*float32(0.18))))
	daylightMinTotal := max(24, round(float64(float32(peakTotal)*float32(0.18))))
	for i := 0; i < sampleCount; i++ {
		channels := interpolate(schedule, i*sampleStep)
		applyMaster(&channels, master)
		total, maximum := 0, 0
		for _, value := range channels {
			total += int(value)
			maximum = max(maximum, int(value))
		}
		if maximum >= daylightMinChannel || total >= daylightMinTotal {
			litSamples++
		}
		dark[i] = maximum <= darkMaxChannel && total <= darkMaxTotal
		if maximum >= 90 {
			peakSamples++
		}
	}

	maxDarkRun, darkRun := 0, 0
	for i := 0; i < sampleCount*2; i++ {
		if dark[i%sampleCount] {
			darkRun += sampleStep
			maxDarkRun = max(maxDarkRun, darkRun)
		} else {
			darkRun = 0
		}
	}

	warnings := make([]string, 0, 5)
	if maxDarkRun < 240 {
		warnings = append(warnings, "Main schedule has less than 4 hours of true darkness after ignoring low twilight levels relative to peak output. Lunar is ignored for this check.")
	}
	photoperiodMins := litSamples * sampleStep
	if photoperiodMins > 14*60 {
		warnings = append(warnings, "Effective daylight period is longer than 14 hours, excluding low twilight levels.")
	} else if photoperiodMins > 0 && photoperiodMins < 6*60 {
		warnings = append(warnings, "Effective daylight period is shorter than 6 hours, excluding low twilight levels.")
	}
	if peakSamples*sampleStep >= 240 {
		warnings = append(warnings, "At least one channel stays at 90%+ for 4 hours or more.")
	}
	combinedPercent := round(float64(float32(acclimationPercent) * float32(master) / 100))
	if combinedPercent < 60 {
		warnings = append(warnings, fmt.Sprintf("Acclimation and master brightness currently cap the schedule to about %d%% of base output before Siesta/Lunar.", combinedPercent))
	}
	if len(warnings) == 0 {
		warnings = append(warnings, "No obvious schedule issues detected.")
	}
	return warnings
}

func applySiesta(ch *domain.Channels, intensity uint8) {
	factor := 100 - int(intensity)
	for c := range ch {
		ch[c] = uint8(round(float64(float32(ch[c]) * float32(factor) / 100)))
	}
}

func timeIsSane(at time.Time) bool { return at.Unix() > 1700000000 }

func interpolate(s domain.Schedule, minute int) domain.Channels {
	minute = wrap(minute)
	h, rem := minute/60, minute%60
	lo, hi := s[h].Channels, s[(h+1)%24].Channels
	var out domain.Channels
	for c := range out {
		frac := float32(rem) / 60
		out[c] = uint8(max(0, min(100, round(float64(float32(lo[c])+frac*float32(int(hi[c])-int(lo[c])))))))
	}
	return out
}

func interpolateAt(s domain.Schedule, at time.Time) domain.Channels {
	h := at.Hour()
	frac := float32(at.Minute()*60+at.Second()) / 3600
	lo, hi := s[h].Channels, s[(h+1)%24].Channels
	var out domain.Channels
	for c := range out {
		out[c] = uint8(max(0, min(100, round(float64(float32(lo[c])+frac*float32(int(hi[c])-int(lo[c])))))))
	}
	return out
}

func acclimationPercent(a domain.AcclimationSettings, at time.Time) int {
	if at.Unix() <= 1700000000 {
		return 100
	}
	if !a.Enabled || a.StartPercent >= 100 || a.DurationDays == 0 {
		return 100
	}
	if a.StartEpoch == 0 {
		return int(a.StartPercent)
	}
	elapsed := int((at.Unix() - int64(a.StartEpoch)) / 86400)
	if elapsed <= 0 {
		return int(a.StartPercent)
	}
	if elapsed >= int(a.DurationDays) {
		return 100
	}
	frac := float32(elapsed) / float32(a.DurationDays)
	value := float32(a.StartPercent) + float32(100-int(a.StartPercent))*frac
	return max(1, min(100, round(float64(value))))
}

func seasonalShift(s domain.SeasonalSettings, at time.Time, loc *time.Location) int {
	if !s.Enabled || at.Unix() <= 1700000000 {
		return 0
	}
	maxShift := min(180, int(s.MaxShiftMinutes))
	if maxShift <= 0 {
		return 0
	}
	doy := at.In(loc).YearDay()
	angle := float32(2) * float32(math.Pi) * float32(doy-172) / float32(365.2422)
	return round(float64(float32(math.Cos(float64(angle))) * float32(maxShift)))
}

// SeasonalShift exposes the calculation used by Evaluate for status adapters.
// Callers must supply the same trusted instant and configured timezone they
// use for output evaluation.
func SeasonalShift(settings domain.SeasonalSettings, at time.Time, timezone string) (int, error) {
	if at.IsZero() || !timeIsSane(at) {
		return 0, &ClockValidityError{Validity: contracts.ClockInvalid, Fault: "seasonal shift requires an accepted host-clock instant"}
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return 0, fmt.Errorf("invalid timezone %q: %w", timezone, err)
	}
	at = at.In(loc)
	return seasonalShift(settings, at, loc), nil
}

func feedChannels(model domain.DeviceModel, intensity uint8) domain.Channels {
	base := domain.Channels{80, 10, 10, 0, 0, 0}
	if model == domain.ModelPro {
		base = domain.Channels{80, 10, 40, 5, 10, 0}
		base[3] = intensity
	} else {
		base[0] = intensity
	}
	return base
}

func maintenanceChannels(model domain.DeviceModel, intensity uint8) domain.Channels {
	base := domain.Channels{100, 40, 50, 0, 0, 0}
	if model == domain.ModelPro {
		base = domain.Channels{100, 30, 55, 15, 40, 5}
	}
	for c := range base {
		base[c] = uint8(round(float64(float32(base[c]) * float32(max(1, int(intensity))) / 100)))
	}
	return base
}

func applyLunar(ch *domain.Channels, model domain.DeviceModel, maximum uint8, at time.Time) {
	applyMoonlight(ch, model, lunarIntensity(maximum, at))
}
func applyMoonlight(ch *domain.Channels, model domain.DeviceModel, pct int) {
	if pct <= 0 {
		return
	}
	ch[1] = uint8(max(int(ch[1]), min(100, pct)))
	if model == domain.ModelPro {
		ch[4] = uint8(max(int(ch[4]), min(100, round(float64(float32(pct)*float32(.7))))))
	}
}

func lunarIntensity(maximum uint8, at time.Time) int {
	phase := moonPhase(at)
	illumination := float32((1 - math.Cos(float64(phase)*2*math.Pi)) / 2)
	return round(float64(float32(maximum) * illumination))
}

func lunarEligible(l domain.LunarSettings, scheduled domain.Channels, at time.Time) bool {
	return timeIsSane(at) && lunarWindowActive(l, at) &&
		scheduleAllowsLunar(scheduled, l.DayThreshold) && lunarIntensity(l.MaxIntensity, at) > 0
}

func moonPhase(at time.Time) float32 {
	cycle := math.Mod(float64(at.Unix()-refNewMoon)/86400, synodicDays)
	if cycle < 0 {
		cycle += synodicDays
	}
	return float32(cycle / synodicDays)
}

func lunarWindowActive(l domain.LunarSettings, at time.Time) bool {
	start, end, _ := effectiveLunarWindow(l, at)
	cur := at.Hour()*60 + at.Minute()
	if start <= end {
		return cur >= start && cur < end
	}
	return cur >= start || cur < end
}

func effectiveLunarWindow(l domain.LunarSettings, at time.Time) (int, int, int) {
	start, ok := parseMinute(l.Start)
	if !ok {
		start = 18*60 + 30
	}
	end, ok := parseMinute(l.End)
	if !ok {
		end = 6*60 + 30
	}
	shift := 0
	if l.TrackMoonrise {
		delta := moonPhase(at) - .5
		if delta < -.5 {
			delta++
		}
		if delta >= .5 {
			delta--
		}
		shift = round(float64(delta * 1440))
		length := end - start
		if length <= 0 {
			length += 1440
		}
		start = wrap(start + shift)
		end = wrap(start + length)
		cs, ok := parseMinute(l.ClampStart)
		if !ok {
			cs = 18 * 60
		}
		ce, ok := parseMinute(l.ClampEnd)
		if !ok {
			ce = 8 * 60
		}
		if a, b, yes := clampWindow(start, end, cs, ce); yes {
			start, end = a, b
		} else {
			end = start
		}
	}
	return start, end, shift
}

func formatMinute(minute int) string {
	minute = wrap(minute)
	return fmt.Sprintf("%02d:%02d", minute/60, minute%60)
}

func lunarPhaseName(phase float32) string {
	switch {
	case phase < .0625 || phase >= .9375:
		return "New Moon"
	case phase < .1875:
		return "Waxing Crescent"
	case phase < .3125:
		return "First Quarter"
	case phase < .4375:
		return "Waxing Gibbous"
	case phase < .5625:
		return "Full Moon"
	case phase < .6875:
		return "Waning Gibbous"
	case phase < .8125:
		return "Last Quarter"
	default:
		return "Waning Crescent"
	}
}

func clampWindow(start, end, cs, ce int) (int, int, bool) {
	length := func(a, b int) int {
		n := b - a
		if n <= 0 {
			n += 1440
		}
		return n
	}
	rl, cl := length(start, end), length(cs, ce)
	best, bs, be := -1, 0, 0
	for rs := -1440; rs <= 1440; rs += 1440 {
		a := start + rs
		b := a + rl
		for c := 0; c <= 1440; c += 1440 {
			x := cs + c
			y := x + cl
			os, oe := max(a, x), min(b, y)
			if oe-os > best {
				best, bs, be = oe-os, os, oe
			}
		}
	}
	if best <= 0 {
		return 0, 0, false
	}
	return wrap(bs), wrap(be), true
}

func scheduleAllowsLunar(ch domain.Channels, threshold uint8) bool {
	for _, v := range ch {
		if v > threshold {
			return false
		}
	}
	return true
}

func siestaActive(s domain.SiestaSettings, at time.Time, shift int) bool {
	if !s.Enabled {
		return false
	}
	start, ok := parseMinute(s.Start)
	if !ok {
		start = 13 * 60
	}
	start = wrap(start + shift)
	end := wrap(start + max(1, int(s.DurationMins)))
	cur := at.Hour()*60 + at.Minute()
	if start <= end {
		return cur >= start && cur < end
	}
	return cur >= start || cur < end
}

// SiestaTimeAllowed mirrors Effects.cpp::siestaHighIntensityWindow and
// siestaTimeAllowed for configuration validation and UI parity.
func SiestaTimeAllowed(schedule domain.Schedule, startMinute, durationMinutes, shiftMinutes int) (allowedStart, allowedEnd int, ok bool) {
	peak, peakAt := 0, -1
	for minute := 0; minute < 1440; minute += 15 {
		ch := interpolate(schedule, minute)
		total := 0
		for _, v := range ch {
			total += int(v)
		}
		if total > peak {
			peak, peakAt = total, minute
		}
	}
	if peak <= 0 || peakAt < 0 || startMinute < 0 || startMinute >= 1440 || durationMinutes <= 0 {
		return 0, 0, false
	}
	threshold := max(30, round(float64(float32(peak)*float32(.7))))
	start, end := peakAt, peakAt+15
	for start-15 >= 0 {
		ch := interpolate(schedule, start-15)
		total := 0
		for _, v := range ch {
			total += int(v)
		}
		if total < threshold {
			break
		}
		start -= 15
	}
	for end < 1440 {
		ch := interpolate(schedule, end)
		total := 0
		for _, v := range ch {
			total += int(v)
		}
		if total < threshold {
			break
		}
		end += 15
	}
	shifted := wrap(startMinute + shiftMinutes)
	return start, min(end, 1440), shifted >= start && shifted+durationMinutes <= end
}

func parseMinute(v string) (int, bool) {
	p := strings.Split(v, ":")
	if len(p) != 2 {
		return 0, false
	}
	h, e1 := strconv.Atoi(p[0])
	m, e2 := strconv.Atoi(p[1])
	if e1 != nil || e2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, false
	}
	return h*60 + m, true
}
func wrap(m int) int {
	m %= 1440
	if m < 0 {
		m += 1440
	}
	return m
}
func round(v float64) int { return int(math.Round(v)) }

func nextEvaluation(in contracts.AutomationInput, at time.Time, loc *time.Location, source string) time.Time {
	local := at.In(loc)
	isRamp := in.Runtime.SmoothRampActive && (source == "ramp" || source == "lunar")
	base := nextLocalHour(local)
	if isRamp || source == "ramp" {
		nextTick := at.Add(time.Duration(in.Config.RampMinutes()) * time.Minute).In(loc)
		if nextTick.Before(base) {
			base = nextTick
		}
	}
	lunarMayChange := in.Runtime.LunarActive || (in.Config.Lunar.Enabled && !in.Runtime.LunarStopped)
	manualLunarMayChange := source == "manual" && !in.Runtime.LunarStopped &&
		(in.Runtime.LunarActive || in.Config.Lunar.Enabled)
	lunarPath := source == "auto" || source == "ramp" || source == "lunar" || manualLunarMayChange
	astroTick := false
	if isRamp && lunarMayChange && in.Config.Lunar.Astronomical {
		for offset := 0; offset <= in.Config.RampMinutes(); offset++ {
			if lunarWindowActive(in.Config.Lunar, local.Add(time.Duration(offset)*time.Minute)) {
				astroTick = true
				break
			}
		}
	}
	if astroTick || ((lunarMayChange && lunarPath || in.Config.Daylight.Enabled && source == "auto") && !isRamp) {
		minute := nextLocalMinute(local)
		if minute.Before(base) {
			base = minute
		}
	}
	if m := in.Runtime.TimedMode; m != nil && m.ExpiresAt.After(at) && m.ExpiresAt.Before(base) {
		base = m.ExpiresAt.In(loc)
	}
	if m := in.Runtime.TimedMode; m != nil && m.StartedAt.After(at) && m.StartedAt.Before(base) {
		base = m.StartedAt.In(loc)
	}
	if (source == "auto" || source == "ramp" || source == "lunar") && in.Config.Siesta.Enabled {
		shift := seasonalShift(in.Config.Seasonal, at, loc) + in.Config.ScheduleShiftMinutes
		wasActive := siestaActive(in.Config.Siesta, at, shift)
		for probe := nextLocalMinute(local); !probe.After(base); probe = probe.Add(time.Minute) {
			if siestaActive(in.Config.Siesta, probe.In(loc), shift) != wasActive {
				base = probe.In(loc)
				break
			}
		}
	}
	midnight := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, loc)
	if (in.Config.Seasonal.Enabled || in.Config.Acclimation.Enabled) && midnight.Before(base) {
		base = midnight
	}
	if a := in.Config.Acclimation; a.Enabled && a.StartPercent < 100 && a.DurationDays > 0 && a.StartEpoch != 0 && at.Unix() > 1700000000 {
		elapsed := int64(0)
		if at.Unix() >= int64(a.StartEpoch) {
			elapsed = (at.Unix() - int64(a.StartEpoch)) / 86400
		}
		next := time.Unix(int64(a.StartEpoch)+(elapsed+1)*86400, 0).In(loc)
		if elapsed < int64(a.DurationDays) && next.After(at) && next.Before(base) {
			base = next
		}
	}
	return base
}

func nextLocalHour(local time.Time) time.Time {
	candidate := time.Date(local.Year(), local.Month(), local.Day(), local.Hour()+1, 0, 0, 0, local.Location())
	for !candidate.After(local) {
		candidate = candidate.Add(time.Hour)
	}
	return candidate
}

func nextLocalMinute(local time.Time) time.Time {
	return local.Truncate(time.Minute).Add(time.Minute)
}
