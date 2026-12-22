package automation

import (
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

func testInput(at time.Time) contracts.AutomationInput {
	cfg := domain.ControllerConfig{Model: domain.ModelPro, Timezone: "UTC", MasterBrightness: 100}
	for i := range cfg.BaseSchedule {
		cfg.BaseSchedule[i].MinuteOfDay = uint16(i * 60)
		cfg.BaseSchedule[i].Channels = domain.Channels{uint8(i * 4), uint8(i * 3), uint8(i * 2), 0, 0, 0}
	}
	return contracts.AutomationInput{
		Config: cfg, At: at, Zone: "UTC",
		Clock: contracts.ClockStatus{Validity: contracts.ClockValid},
	}
}

func TestInterpolationHourlyWrapAndRounding(t *testing.T) {
	var s domain.Schedule
	for i := range s {
		s[i].Channels = domain.Channels{}
	}
	s[0].Channels[0], s[1].Channels[0] = 0, 3
	if got := interpolate(s, 30)[0]; got != 2 {
		t.Fatalf("halfway interpolation = %d, want rounded 2", got)
	}
	s[23].Channels[0], s[0].Channels[0] = 80, 20
	if got := interpolate(s, 23*60+30)[0]; got != 50 {
		t.Fatalf("midnight wrap interpolation = %d, want 50", got)
	}
}

func TestInterpolationIncludesSeconds(t *testing.T) {
	var schedule domain.Schedule
	for i := range schedule {
		schedule[i].Channels[0] = 0
	}
	schedule[0].Channels[0], schedule[1].Channels[0] = 0, 60
	at := time.Date(2025, 1, 1, 0, 30, 30, 0, time.UTC)
	if got := interpolateAt(schedule, at)[0]; got != 31 {
		t.Fatalf("second-aware interpolation=%d, want 31", got)
	}
}

func TestEvaluateScheduleShiftAcclimationSiestaMasterAndLunarOrder(t *testing.T) {
	at := time.Date(2025, 1, 1, 12, 30, 0, 0, time.UTC)
	in := testInput(at)
	in.Config.ScheduleShiftMinutes = 60
	in.Config.Acclimation = domain.AcclimationSettings{Enabled: true, StartPercent: 50, DurationDays: 10, StartEpoch: uint32(at.Add(-5 * 24 * time.Hour).Unix())}
	in.Config.Siesta = domain.SiestaSettings{Enabled: true, Start: "11:00", DurationMins: 120, Intensity: 50}
	in.Config.MasterBrightness = 50
	in.Config.Lunar = domain.LunarSettings{Enabled: true, Start: "00:00", End: "23:59", DayThreshold: 100, MaxIntensity: 80}
	out, err := New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	// Shift -60 samples 11:30, acclimation 75%, then siesta 50%, then master 50%.
	want := uint8(9) // 46*75%=34.5, then 17.25, then 8.625.
	if out.Desired[0] != want {
		t.Fatalf("white = %d, want %d (full result %+v)", out.Desired[0], want, out.Desired)
	}
	if out.Source != "lunar" {
		t.Fatalf("source = %q, want lunar", out.Source)
	}
	// Moon overlay follows master scaling and raises Royal Blue when active.
	if out.Desired[1] < 1 {
		t.Fatalf("lunar overlay was not applied: %+v", out.Desired)
	}
}

func TestFeedAndMaintenanceProfilesAndMaster(t *testing.T) {
	at := time.Date(2025, 5, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		kind      domain.TimedModeKind
		model     domain.DeviceModel
		intensity uint8
		want      domain.Channels
	}{
		{domain.ModeFeed, domain.ModelMini, 60, domain.Channels{30, 5, 5, 0, 0, 0}},
		{domain.ModeFeed, domain.ModelPro, 60, domain.Channels{40, 5, 20, 30, 5, 0}},
		{domain.ModeMaintenance, domain.ModelMini, 50, domain.Channels{25, 10, 13, 0, 0, 0}},
		{domain.ModeMaintenance, domain.ModelPro, 50, domain.Channels{25, 8, 14, 4, 10, 2}},
	} {
		in := testInput(at)
		in.Config.Model = tc.model
		in.Config.MasterBrightness = 50
		in.Runtime.TimedMode = &domain.TimedMode{Kind: tc.kind, StartedAt: at.Add(-time.Minute), ExpiresAt: at.Add(time.Minute), Intensity: tc.intensity}
		out, err := New().Evaluate(in)
		if err != nil {
			t.Fatal(err)
		}
		if out.Desired != tc.want {
			t.Errorf("%s/%s output %v, want %v", tc.kind, tc.model, out.Desired, tc.want)
		}
	}
}

func TestManualOutputUsesMasterBrightness(t *testing.T) {
	in := testInput(time.Date(2025, 5, 1, 12, 0, 0, 0, time.UTC))
	in.Config.MasterBrightness = 50
	manual := domain.Channels{80, 40, 20, 0, 0, 0}
	in.Runtime.ManualOutput = &manual
	out, err := New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Source != "manual" || out.Desired != (domain.Channels{40, 20, 10, 0, 0, 0}) {
		t.Fatalf("manual output source=%s channels=%v", out.Source, out.Desired)
	}
}

func TestTimedModeExpiryRestoresScheduleAndSetsNextEvaluation(t *testing.T) {
	at := time.Date(2025, 5, 1, 12, 0, 30, 0, time.UTC)
	in := testInput(at)
	in.Runtime.TimedMode = &domain.TimedMode{Kind: domain.ModeFeed, StartedAt: at.Add(-time.Minute), ExpiresAt: at.Add(15 * time.Second), Intensity: 80}
	out, err := New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Source != "feed" || !out.NextEvaluationAt.Equal(at.Add(15*time.Second)) {
		t.Fatalf("unexpected result: source=%s next=%s", out.Source, out.NextEvaluationAt)
	}
	at = at.Add(15 * time.Second)
	in.At = at
	out, err = New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Source != "auto" {
		t.Fatalf("expired mode source=%q", out.Source)
	}
}

func TestFutureTimedModeAndSiestaBoundaryScheduleEvaluation(t *testing.T) {
	at := time.Date(2025, 5, 1, 11, 59, 30, 0, time.UTC)
	in := testInput(at)
	in.Config.Siesta = domain.SiestaSettings{Enabled: true, Start: "12:00", DurationMins: 60, Intensity: 50}
	in.Runtime.TimedMode = &domain.TimedMode{Kind: domain.ModeFeed, StartedAt: at.Add(30 * time.Second), ExpiresAt: at.Add(5 * time.Minute), Intensity: 80}
	out, err := New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Source != "auto" || !out.NextEvaluationAt.Equal(at.Add(30*time.Second)) {
		t.Fatalf("future timed mode result source=%s next=%s", out.Source, out.NextEvaluationAt)
	}
	in.Runtime.TimedMode = nil
	out, err = New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	if !out.NextEvaluationAt.Equal(time.Date(2025, 5, 1, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("siesta boundary next evaluation=%s", out.NextEvaluationAt)
	}
}

func TestSiestaAllowedWindowUsesFirmware15MinuteScan(t *testing.T) {
	var s domain.Schedule
	for i := range s {
		s[i].MinuteOfDay = uint16(i * 60)
		if i >= 10 && i <= 14 {
			s[i].Channels = domain.Channels{20, 20, 20, 0, 0, 0}
		}
	}
	start, end, ok := SiestaTimeAllowed(s, 11*60, 60, 0)
	if !ok || start >= 11*60 || end <= 12*60 {
		t.Fatalf("expected midday siesta to be allowed, got %d..%d %v", start, end, ok)
	}
	if _, _, ok = SiestaTimeAllowed(s, 3*60, 60, 0); ok {
		t.Fatal("night siesta should be rejected")
	}
}

func TestLunarPhaseAndOverlay(t *testing.T) {
	newMoon := time.Unix(refNewMoon, 0)
	if got := moonPhase(newMoon); got != 0 {
		t.Fatalf("new moon phase=%v", got)
	}
	full := newMoon.Add(time.Duration(synodicDays * 86400 / 2 * float64(time.Second)))
	phase := moonPhase(full)
	if phase < .499 || phase > .501 {
		t.Fatalf("full moon phase=%v", phase)
	}
	ch := domain.Channels{}
	applyLunar(&ch, domain.ModelPro, 20, full)
	if ch[1] != 20 || ch[4] != 14 {
		t.Fatalf("pro lunar overlay=%v, want blue 20/cyan 14", ch)
	}
}

func TestLunarStatusMatchesESP32PhaseAndEffectiveWindow(t *testing.T) {
	full := time.Unix(refNewMoon, 0).Add(time.Duration(synodicDays * 86400 / 2 * float64(time.Second)))
	settings := domain.LunarSettings{Enabled: true, TrackMoonrise: true, Start: "18:00", End: "06:00", ClampStart: "19:00", ClampEnd: "05:00", MaxIntensity: 15}
	status, err := LunarStatus(settings, full, "Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	if status.PhaseName != "Full Moon" || status.Illumination != 100 {
		t.Fatalf("phase status = %+v, want full moon at 100%% illumination", status)
	}
	if status.EffectiveStart != "19:00" || status.EffectiveEnd != "05:00" || status.ShiftMinutes != 0 {
		t.Fatalf("tracked window status = %+v, want 19:00–05:00", status)
	}
	if _, err := LunarStatus(settings, full, "Not/A-Timezone"); err == nil {
		t.Fatal("invalid timezone was accepted")
	}
}

func TestTrackedLunarWindowClampsToNightAndWraps(t *testing.T) {
	full := time.Unix(refNewMoon, 0).Add(time.Duration(synodicDays * 86400 / 2 * float64(time.Second)))
	settings := domain.LunarSettings{TrackMoonrise: true, Start: "18:00", End: "06:00", ClampStart: "19:00", ClampEnd: "05:00"}
	inside := time.Date(full.Year(), full.Month(), full.Day(), 20, 0, 0, 0, time.UTC)
	if !lunarWindowActive(settings, inside) {
		t.Fatal("tracked full-moon window should be active inside clamped night")
	}
	outside := time.Date(full.Year(), full.Month(), full.Day(), 18, 30, 0, 0, time.UTC)
	if lunarWindowActive(settings, outside) {
		t.Fatal("tracked full-moon window should exclude the pre-clamp interval")
	}
	settings.TrackMoonrise = false
	settings.Start = "22:00"
	settings.End = "02:00"
	if !lunarWindowActive(settings, time.Date(2025, 1, 1, 1, 0, 0, 0, time.UTC)) {
		t.Fatal("overnight lunar window did not wrap")
	}
}

func TestSeasonalAcclimationTimezoneAndDST(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Lisbon")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2025, 3, 30, 0, 30, 0, 0, time.UTC)
	in := testInput(at)
	in.Zone = "Europe/Lisbon"
	in.Config.Timezone = in.Zone
	in.Config.Seasonal = domain.SeasonalSettings{Enabled: true, MaxShiftMinutes: 60}
	in.Config.Acclimation = domain.AcclimationSettings{Enabled: true, StartPercent: 50, DurationDays: 20, StartEpoch: uint32(at.Add(-10 * 24 * time.Hour).Unix())}
	out, err := New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	if out.NextEvaluationAt.In(loc).Hour() != 2 {
		t.Fatalf("DST next wall-clock hour=%s, want 02:00", out.NextEvaluationAt.In(loc))
	}
	if shift := seasonalShift(in.Config.Seasonal, at, loc); shift < -60 || shift > 60 {
		t.Fatal("seasonal shift outside configured range")
	}
	if p := acclimationPercent(in.Config.Acclimation, at); p != 75 {
		t.Fatalf("acclimation=%d, want 75", p)
	}
}

func TestSeasonalShiftMatchesESP32LocalDayAcrossCalendarBoundaries(t *testing.T) {
	settings := domain.SeasonalSettings{Enabled: true, MaxShiftMinutes: 60}
	cases := []struct {
		name     string
		at       time.Time
		timezone string
		want     int
	}{
		{name: "summer anchor", at: time.Date(2025, time.June, 21, 12, 0, 0, 0, time.UTC), timezone: "UTC", want: 60},
		{name: "leap day", at: time.Date(2024, time.February, 29, 12, 0, 0, 0, time.UTC), timezone: "UTC", want: -21},
		{name: "day after leap day", at: time.Date(2024, time.March, 1, 12, 0, 0, 0, time.UTC), timezone: "UTC", want: -20},
		{name: "leap year end", at: time.Date(2024, time.December, 31, 12, 0, 0, 0, time.UTC), timezone: "UTC", want: -59},
		{name: "non leap year end", at: time.Date(2025, time.December, 31, 12, 0, 0, 0, time.UTC), timezone: "UTC", want: -59},
		{name: "Lisbon daylight-saving local date", at: time.Date(2025, time.March, 30, 23, 30, 0, 0, time.UTC), timezone: "Europe/Lisbon", want: 10},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := SeasonalShift(settings, tc.at, tc.timezone)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("SeasonalShift=%d, want ESP32 source-derived %d", got, tc.want)
			}
		})
	}
}

func TestSeasonalShiftStatusUsesEvaluationCalculation(t *testing.T) {
	at := time.Date(2025, time.March, 30, 23, 30, 0, 0, time.UTC)
	in := testInput(at)
	in.Config.Timezone = "Europe/Lisbon"
	in.Zone = in.Config.Timezone
	in.Config.Seasonal = domain.SeasonalSettings{Enabled: true, MaxShiftMinutes: 60}
	out, err := New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	shift, err := SeasonalShift(in.Config.Seasonal, at, in.Config.Timezone)
	if err != nil {
		t.Fatal(err)
	}
	want := interpolate(in.Config.BaseSchedule, wrap(-shift))
	if out.EffectiveSchedule[0].Channels != want {
		t.Fatalf("effective schedule row zero=%v, status shift %d predicts %v", out.EffectiveSchedule[0].Channels, shift, want)
	}
}

func TestSeasonalShiftRequiresSaneInstantAndReturnsNoFallback(t *testing.T) {
	settings := domain.SeasonalSettings{Enabled: true, MaxShiftMinutes: 60}
	got, err := SeasonalShift(settings, time.Unix(1, 0), "UTC")
	if !errors.Is(err, ErrClockUntrusted) || got != 0 {
		t.Fatalf("invalid-time SeasonalShift=(%d, %v), want no result with ErrClockUntrusted", got, err)
	}
}

func TestESP32ScheduleWarningsAreDeterministicAndSourceDerived(t *testing.T) {
	at := time.Date(2025, time.May, 1, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		edit func(*contracts.AutomationInput)
		want []string
	}{
		{
			name: "no obvious issue",
			want: []string{"No obvious schedule issues detected."},
		},
		{
			name: "no true darkness and long day",
			edit: func(in *contracts.AutomationInput) {
				for i := range in.Config.BaseSchedule {
					in.Config.BaseSchedule[i].Channels[0] = 20
				}
			},
			want: []string{
				"Main schedule has less than 4 hours of true darkness after ignoring low twilight levels relative to peak output. Lunar is ignored for this check.",
				"Effective daylight period is longer than 14 hours, excluding low twilight levels.",
			},
		},
		{
			name: "short day",
			edit: func(in *contracts.AutomationInput) { setWarningHours(in, 10, 13, domain.Channels{50, 0, 0, 0, 0, 0}) },
			want: []string{"Effective daylight period is shorter than 6 hours, excluding low twilight levels."},
		},
		{
			name: "long peak",
			edit: func(in *contracts.AutomationInput) { setWarningHours(in, 8, 14, domain.Channels{100, 0, 0, 0, 0, 0}) },
			want: []string{"At least one channel stays at 90%+ for 4 hours or more."},
		},
		{
			name: "reduced output before siesta and lunar",
			edit: func(in *contracts.AutomationInput) {
				in.Config.Acclimation = domain.AcclimationSettings{Enabled: true, StartPercent: 50, DurationDays: 30}
			},
			want: []string{"Acclimation and master brightness currently cap the schedule to about 50% of base output before Siesta/Lunar."},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := testInput(at)
			for i := range in.Config.BaseSchedule {
				in.Config.BaseSchedule[i].Channels = domain.Channels{}
			}
			if tc.edit != nil {
				tc.edit(&in)
			}
			first, err := New().Evaluate(in)
			if err != nil {
				t.Fatal(err)
			}
			second, err := New().Evaluate(in)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(first.Warnings, tc.want) {
				t.Fatalf("warnings=%q, want source-derived %q", first.Warnings, tc.want)
			}
			if !reflect.DeepEqual(first.Warnings, second.Warnings) {
				t.Fatalf("same explicit input produced different warnings: %q vs %q", first.Warnings, second.Warnings)
			}
		})
	}
}

func setWarningHours(in *contracts.AutomationInput, start, end int, channels domain.Channels) {
	for hour := start; hour < end; hour++ {
		in.Config.BaseSchedule[hour].Channels = channels
	}
}

func TestNextEvaluationUsesLocalHourForFractionalTimezone(t *testing.T) {
	in := testInput(time.Date(2025, 1, 1, 12, 5, 0, 0, time.UTC))
	in.Zone = "Asia/Kathmandu"
	in.Config.Timezone = in.Zone
	out, err := New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	want := time.Date(2025, 1, 1, 12, 15, 0, 0, time.UTC)
	if !out.NextEvaluationAt.Equal(want) {
		t.Fatalf("next evaluation=%s, want local top of hour %s", out.NextEvaluationAt, want)
	}
}

func TestEvaluateRejectsInvalidRuntimeAndIsDeterministic(t *testing.T) {
	at := time.Date(2025, 6, 1, 12, 1, 15, 0, time.UTC)
	in := testInput(at)
	a, err := New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	b, err := New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("same input produced different outputs")
	}
	bad := domain.Channels{101, 0, 0, 0, 0, 0}
	in.Runtime.ManualOutput = &bad
	if _, err = New().Evaluate(in); err == nil {
		t.Fatal("invalid manual output accepted")
	}
	in = testInput(at)
	in.Config.Model = domain.ModelMini
	in.Config.BaseSchedule[0].Channels[3] = 1
	if _, err = New().Evaluate(in); err == nil {
		t.Fatal("mini schedule with nonzero unused channel accepted")
	}
	in = testInput(at)
	in.Runtime.SmoothRampActive = true
	if _, err = New().Evaluate(in); err == nil {
		t.Fatal("smooth ramp without consent accepted")
	}
}

func TestEvaluateWithholdsOutputForUnknownAndInvalidClock(t *testing.T) {
	at := time.Date(2025, 6, 1, 12, 1, 15, 0, time.UTC)
	for _, validity := range []contracts.ClockValidity{contracts.ClockUnknown, contracts.ClockInvalid} {
		t.Run(string(validity), func(t *testing.T) {
			in := testInput(at)
			in.Config.Acclimation = domain.AcclimationSettings{Enabled: true, StartPercent: 35, DurationDays: 30, StartEpoch: uint32(at.Unix())}
			in.Clock = contracts.ClockStatus{Validity: validity, Fault: "time source has not validated the clock"}

			out, err := New().Evaluate(in)
			if !errors.Is(err, ErrClockUntrusted) {
				t.Fatalf("clock validity %q error=%v, want ErrClockUntrusted", validity, err)
			}
			var clockErr *ClockValidityError
			if !errors.As(err, &clockErr) || clockErr.Validity != validity || clockErr.Fault == "" {
				t.Fatalf("typed clock error=%#v, validity=%q", err, validity)
			}
			if !reflect.DeepEqual(out, contracts.AutomationResult{}) {
				t.Fatalf("untrusted clock returned a usable result: %+v", out)
			}
		})
	}
}

func TestEvaluateRejectsNonsensicalInstantEvenWhenClockClaimsValid(t *testing.T) {
	in := testInput(time.Unix(1700000000, 0))
	in.Config.Acclimation = domain.AcclimationSettings{Enabled: true, StartPercent: 35, DurationDays: 30}
	out, err := New().Evaluate(in)
	if !errors.Is(err, ErrClockUntrusted) {
		t.Fatalf("below-threshold instant error=%v, want ErrClockUntrusted", err)
	}
	if !reflect.DeepEqual(out, contracts.AutomationResult{}) {
		t.Fatalf("nonsensical instant returned a usable result: %+v", out)
	}
}

func TestEvaluateResumesCurrentOutputWhenClockBecomesValid(t *testing.T) {
	at := time.Date(2025, 6, 1, 12, 1, 15, 0, time.UTC)
	in := testInput(at)
	in.Config.Acclimation = domain.AcclimationSettings{Enabled: true, StartPercent: 35, DurationDays: 30}
	in.Clock = contracts.ClockStatus{Validity: contracts.ClockUnknown}
	if _, err := New().Evaluate(in); !errors.Is(err, ErrClockUntrusted) {
		t.Fatalf("unknown startup clock error=%v, want ErrClockUntrusted", err)
	}

	in.Clock = contracts.ClockStatus{Validity: contracts.ClockValid}
	out, err := New().Evaluate(in)
	if err != nil {
		t.Fatalf("valid clock did not resume current-state evaluation: %v", err)
	}
	if out.Source != "auto" || out.Desired == (domain.Channels{}) {
		t.Fatalf("newly validated clock returned no usable current output: %+v", out)
	}
	if out.Desired[0] >= 100 {
		t.Fatalf("newly validated clock bypassed acclimation start level: %+v", out.Desired)
	}
}

func TestManualAutomaticLunarSchedulesMinuteEntryAndExitChecks(t *testing.T) {
	at := fullMoonAfterSaneClock()
	at = time.Date(at.Year(), at.Month(), at.Day(), at.Hour(), at.Minute(), 30, 0, time.UTC)
	entry := at.Truncate(time.Minute).Add(time.Minute)
	exit := entry.Add(30 * time.Minute)
	in := testInput(at)
	in.Config.Lunar = domain.LunarSettings{
		Enabled: true, Start: entry.Format("15:04"), End: exit.Format("15:04"),
		DayThreshold: 100, MaxIntensity: 80,
	}
	manual := domain.Channels{20, 15, 10, 0, 0, 0}
	in.Runtime.ManualOutput = &manual

	beforeEntry, err := New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	if beforeEntry.Source != "manual" || !beforeEntry.NextEvaluationAt.Equal(entry) {
		t.Fatalf("manual pre-entry result source=%s next=%s, want manual and %s", beforeEntry.Source, beforeEntry.NextEvaluationAt, entry)
	}

	// The application-owned 60-second scheduler reflects eligible automatic
	// state into LunarActive; this evaluator then preserves Manual precedence.
	in.At = entry
	in.Runtime.LunarActive = true
	inside, err := New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	if inside.Source != "lunar" || !inside.NextEvaluationAt.Equal(entry.Add(time.Minute)) {
		t.Fatalf("manual Lunar entry result source=%s next=%s, want lunar and minute cadence", inside.Source, inside.NextEvaluationAt)
	}

	in.At = exit.Add(-30 * time.Second)
	beforeExit, err := New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	if beforeExit.Source != "lunar" || !beforeExit.NextEvaluationAt.Equal(exit) {
		t.Fatalf("manual pre-exit result source=%s next=%s, want lunar and %s", beforeExit.Source, beforeExit.NextEvaluationAt, exit)
	}

	in.At = exit
	in.Runtime.LunarActive = false
	afterExit, err := New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	if afterExit.Source != "manual" || !afterExit.NextEvaluationAt.Equal(exit.Add(time.Minute)) {
		t.Fatalf("manual post-exit result source=%s next=%s, want manual and minute cadence", afterExit.Source, afterExit.NextEvaluationAt)
	}
}

func TestManualAutomaticLunarStopOverrideSuppressesMinuteChecks(t *testing.T) {
	at := time.Date(2025, 5, 1, 22, 10, 30, 0, time.UTC)
	in := testInput(at)
	in.Config.Lunar = domain.LunarSettings{Enabled: true, Start: "00:00", End: "23:59", DayThreshold: 100, MaxIntensity: 80}
	manual := domain.Channels{20, 15, 10, 0, 0, 0}
	in.Runtime.ManualOutput = &manual
	in.Runtime.LunarStopped = true

	out, err := New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	wantNext := time.Date(2025, 5, 1, 23, 0, 0, 0, time.UTC)
	if out.Source != "manual" || out.Desired != manual || !out.NextEvaluationAt.Equal(wantNext) {
		t.Fatalf("stopped Manual Lunar result=%+v, want manual output and next hour %s", out, wantNext)
	}
}

func TestRampIntervalAndHourBoundary(t *testing.T) {
	at := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	input := testInput(at)
	input.Runtime.SmoothRampActive = true
	input.Runtime.RampConsent = true
	for _, minutes := range []int{2, 5, 10, 15} {
		input.Config.RampIntervalMinutes = minutes
		result, err := New().Evaluate(input)
		if err != nil || !result.NextEvaluationAt.Equal(at.Add(time.Duration(minutes)*time.Minute)) {
			t.Fatalf("interval %d: next=%v err=%v", minutes, result.NextEvaluationAt, err)
		}
	}
	input.At = at.Add(57 * time.Minute)
	result, err := New().Evaluate(input)
	if err != nil || !result.NextEvaluationAt.Equal(at.Add(time.Hour)) {
		t.Fatalf("missed hourly transition: next=%v err=%v", result.NextEvaluationAt, err)
	}
}

func TestSmoothRampAndLunarNextEvaluation(t *testing.T) {
	at := time.Date(2025, 6, 1, 12, 1, 15, 0, time.UTC)
	in := testInput(at)
	in.Runtime.SmoothRampActive = true
	in.Runtime.RampConsent = true
	manual := domain.Channels{100, 100, 100, 0, 0, 0}
	in.Runtime.ManualOutput = &manual // Ramp task follows the schedule even when manual values are stored.
	out, err := New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Source != "ramp" || out.Desired == manual || !out.NextEvaluationAt.Equal(at.Add(2*time.Minute)) {
		t.Fatalf("ramp result source=%s next=%s", out.Source, out.NextEvaluationAt)
	}
	in.Config.Lunar.Enabled = true
	in.Config.Lunar.Start = "00:00"
	in.Config.Lunar.End = "23:59"
	in.Config.Lunar.DayThreshold = 100
	out, err = New().Evaluate(in)
	if err != nil {
		t.Fatal(err)
	}
	if !out.NextEvaluationAt.Equal(at.Add(2 * time.Minute)) {
		t.Fatalf("lunar next evaluation=%s", out.NextEvaluationAt)
	}
}

func TestActiveTimedModeIntensityBoundaries(t *testing.T) {
	at := time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)
	for _, kind := range []domain.TimedModeKind{domain.ModeFeed, domain.ModeMaintenance} {
		for _, intensity := range []uint8{0, 1, 100, 101} {
			t.Run(string(kind)+"/intensity-"+strconv.Itoa(int(intensity)), func(t *testing.T) {
				in := testInput(at)
				in.Runtime.TimedMode = &domain.TimedMode{Kind: kind, StartedAt: at.Add(-time.Minute), ExpiresAt: at.Add(time.Minute), Intensity: intensity}
				_, firstErr := New().Evaluate(in)
				_, secondErr := New().Evaluate(in)
				if intensity == 0 || intensity == 101 {
					if firstErr == nil || firstErr.Error() != "timed mode intensity must be between 1 and 100" {
						t.Fatalf("intensity %d error=%v", intensity, firstErr)
					}
					if secondErr == nil || secondErr.Error() != firstErr.Error() {
						t.Fatalf("repeated invalid input returned nondeterministic error %v", secondErr)
					}
				} else if firstErr != nil || secondErr != nil {
					t.Fatalf("boundary intensity %d rejected: first=%v second=%v", intensity, firstErr, secondErr)
				}
			})
		}
	}
}

func TestExpiredAndFutureTimedModesRemainBoundaryDriven(t *testing.T) {
	at := time.Date(2025, 6, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name     string
		start    time.Time
		expiry   time.Time
		wantSrc  string
		wantNext time.Time
	}{
		{name: "expired", start: at.Add(-2 * time.Minute), expiry: at, wantSrc: "auto", wantNext: time.Date(2025, 6, 1, 13, 0, 0, 0, time.UTC)},
		{name: "future", start: at.Add(time.Minute), expiry: at.Add(5 * time.Minute), wantSrc: "auto", wantNext: at.Add(time.Minute)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := testInput(at)
			in.Runtime.TimedMode = &domain.TimedMode{Kind: domain.ModeFeed, StartedAt: tc.start, ExpiresAt: tc.expiry, Intensity: 100}
			out, err := New().Evaluate(in)
			if err != nil {
				t.Fatal(err)
			}
			if out.Source != tc.wantSrc || !out.NextEvaluationAt.Equal(tc.wantNext) {
				t.Fatalf("source=%s next=%s, want source=%s next=%s", out.Source, out.NextEvaluationAt, tc.wantSrc, tc.wantNext)
			}
		})
	}
}

func TestLunarActivationGatesAndModePrecedence(t *testing.T) {
	at := fullMoonAfterSaneClock()
	base := lunarInput(at)
	manual := domain.Channels{90, 80, 70, 0, 0, 0}
	cases := []struct {
		name    string
		edit    func(*contracts.AutomationInput)
		wantSrc string
		want    *domain.Channels
	}{
		{name: "automatic enable", edit: func(in *contracts.AutomationInput) { in.Config.Lunar.Enabled = true }, wantSrc: "lunar"},
		{name: "manual activation while config disabled", edit: func(in *contracts.AutomationInput) { in.Runtime.LunarActive = true }, wantSrc: "lunar"},
		{name: "automatic stop override", edit: func(in *contracts.AutomationInput) { in.Config.Lunar.Enabled = true; in.Runtime.LunarStopped = true }, wantSrc: "auto"},
		{name: "outside lunar window", edit: func(in *contracts.AutomationInput) {
			in.Config.Lunar.Enabled = true
			in.Config.Lunar.Start = at.Add(2 * time.Minute).Format("15:04")
			in.Config.Lunar.End = at.Add(4 * time.Minute).Format("15:04")
		}, wantSrc: "auto"},
		{name: "schedule threshold", edit: func(in *contracts.AutomationInput) { in.Config.Lunar.Enabled = true; in.Config.Lunar.DayThreshold = 0 }, wantSrc: "auto"},
		{name: "manual output without lunar activation", edit: func(in *contracts.AutomationInput) { in.Config.Lunar.Enabled = true; in.Runtime.ManualOutput = &manual }, wantSrc: "manual", want: &manual},
		{name: "manual output replaced while lunar active", edit: func(in *contracts.AutomationInput) { in.Runtime.ManualOutput = &manual; in.Runtime.LunarActive = true }, wantSrc: "lunar"},
		{name: "ramp overlay while automatic config disabled", edit: func(in *contracts.AutomationInput) {
			in.Runtime.LunarActive = true
			in.Runtime.SmoothRampActive = true
			in.Runtime.RampConsent = true
		}, wantSrc: "lunar"},
		{name: "feed suppresses steady lunar", edit: func(in *contracts.AutomationInput) {
			in.Runtime.LunarActive = true
			in.Runtime.TimedMode = &domain.TimedMode{Kind: domain.ModeFeed, StartedAt: at.Add(-time.Minute), ExpiresAt: at.Add(time.Minute), Intensity: 80}
		}, wantSrc: "feed", want: channelPtr(domain.Channels{80, 10, 40, 80, 10, 0})},
		{name: "maintenance suppresses steady lunar", edit: func(in *contracts.AutomationInput) {
			in.Runtime.LunarActive = true
			in.Runtime.TimedMode = &domain.TimedMode{Kind: domain.ModeMaintenance, StartedAt: at.Add(-time.Minute), ExpiresAt: at.Add(time.Minute), Intensity: 80}
		}, wantSrc: "maintenance", want: channelPtr(domain.Channels{80, 24, 44, 12, 32, 4})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := base
			tc.edit(&in)
			out, err := New().Evaluate(in)
			if err != nil {
				t.Fatal(err)
			}
			if out.Source != tc.wantSrc {
				t.Fatalf("source=%q, want %q; output=%v", out.Source, tc.wantSrc, out.Desired)
			}
			if tc.want != nil && out.Desired != *tc.want {
				t.Fatalf("output=%v, want %v", out.Desired, *tc.want)
			}
		})
	}
	newMoon := lunarInput(newMoonAfterSaneClock())
	newMoon.Config.Lunar.Enabled = true
	out, err := New().Evaluate(newMoon)
	if err != nil {
		t.Fatal(err)
	}
	if out.Source != "auto" {
		t.Fatalf("zero-illumination source=%q, want auto", out.Source)
	}
}

func TestLunarAPIActionsAreSingleEvaluations(t *testing.T) {
	at := fullMoonAfterSaneClock()
	in := lunarInput(at)
	in.Config.Lunar.Enabled = false
	in.Runtime.LunarStopped = true
	in.Runtime.ManualOutput = channelPtr(domain.Channels{99, 99, 99, 0, 0, 0})
	in.Runtime.TimedMode = &domain.TimedMode{Kind: domain.ModeFeed, StartedAt: at.Add(-time.Minute), ExpiresAt: at.Add(time.Minute), Intensity: 80}

	started, err := New().StartLunar(in)
	if err != nil {
		t.Fatal(err)
	}
	if !started.Runtime.LunarActive || started.Runtime.LunarStopped || started.Runtime.LunarActive == in.Runtime.LunarActive {
		t.Fatalf("start transition did not set active/clear stopped: %+v", started.Runtime)
	}
	if in.Config.Lunar.Enabled {
		t.Fatal("manual Lunar start must not mutate persisted enablement")
	}
	if !started.Apply || started.Output.Source != "lunar" || started.Output.Desired == feedChannels(in.Config.Model, 80) {
		t.Fatalf("explicit start did not calculate its one-shot schedule output: %+v", started)
	}
	steadyInput := in
	steadyInput.Runtime = started.Runtime
	steady, err := New().Evaluate(steadyInput)
	if err != nil {
		t.Fatal(err)
	}
	if steady.Source != "feed" {
		t.Fatalf("steady-state Feed should suppress Lunar after the one-shot start, got %q", steady.Source)
	}

	stopped, err := New().StopLunar(steadyInput)
	if err != nil {
		t.Fatal(err)
	}
	if stopped.Runtime.LunarActive || !stopped.Runtime.LunarStopped {
		t.Fatalf("stop transition did not clear active/set stop override: %+v", stopped.Runtime)
	}
	if !stopped.Apply || stopped.Output.Source != "auto" {
		t.Fatalf("stop restore did not model one scheduled output: %+v", stopped)
	}
	expected := scheduledOutput(in.Config, stopped.Output.EffectiveSchedule, at)
	if stopped.Output.Desired != expected {
		t.Fatalf("stop restore=%v, want scheduled restore %v", stopped.Output.Desired, expected)
	}
	// Each action is a single deterministic calculation. This does not claim a
	// winner for the asynchronous ESP32 task/HTTP interleavings.
}

func TestLegacyRuntimeJSONDefaultsLunarActiveToFalse(t *testing.T) {
	var runtime domain.RuntimeState
	if err := json.Unmarshal([]byte(`{"lunar_stopped":true,"smooth_ramp_active":false}`), &runtime); err != nil {
		t.Fatal(err)
	}
	if runtime.LunarActive || !runtime.LunarStopped {
		t.Fatalf("legacy RuntimeState decoded as %+v", runtime)
	}
}

func lunarInput(at time.Time) contracts.AutomationInput {
	in := testInput(at)
	in.Config.Lunar = domain.LunarSettings{Start: at.Truncate(time.Minute).Format("15:04"), End: at.Truncate(time.Minute).Add(time.Minute).Format("15:04"), DayThreshold: 100, MaxIntensity: 80}
	return in
}

func fullMoonAfterSaneClock() time.Time {
	return time.Unix(refNewMoon, 0).Add(time.Duration(310.5 * synodicDays * 86400 * float64(time.Second)))
}

func newMoonAfterSaneClock() time.Time {
	return time.Unix(refNewMoon, 0).Add(time.Duration(310 * synodicDays * 86400 * float64(time.Second)))
}

func channelPtr(ch domain.Channels) *domain.Channels { return &ch }
