package automation

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	l, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// US Naval Observatory, Complete Sun and Moon Data for One Day.
// https://aa.usno.navy.mil/api/rstt/oneday?date=2024-06-20&coords=-16.92,145.78&tz=10
// Substitute each listed date and preset coordinates. Civil offsets +10, -10 and +5.
func TestSolarUSNO(t *testing.T) {
	for _, tc := range []struct {
		site int
		want [4][3]string
	}{
		{0, [4][3]string{{"06:21", "12:24", "18:28"}, {"06:45", "12:18", "17:52"}, {"06:06", "12:10", "18:13"}, {"05:41", "12:15", "18:49"}}},
		{6, [4][3]string{{"06:35", "12:39", "18:43"}, {"05:50", "12:33", "19:16"}, {"06:20", "12:24", "18:27"}, {"07:05", "12:30", "17:55"}}},
		{2, [4][3]string{{"06:10", "12:13", "18:17"}, {"05:57", "12:08", "18:19"}, {"05:55", "11:59", "18:02"}, {"06:08", "12:04", "18:01"}}},
	} {
		r := domain.ReefSites()[tc.site]
		loc := zone(t, r.Timezone)
		for i, date := range []string{"2024-03-20", "2024-06-20", "2024-09-22", "2024-12-21"} {
			noon, _ := time.ParseInLocation("2006-01-02 15:04", date+" 12:00", loc)
			day := events(r, noon)
			for j, got := range []time.Time{day.rise, day.noon, day.set} {
				want, _ := time.ParseInLocation("2006-01-02 15:04", date+" "+tc.want[i][j], loc)
				if got.Sub(want).Abs() > 2*time.Minute {
					t.Errorf("%s got %v want %v", r.Site, got.In(loc), want)
				}
			}
		}
	}
}

func daylightInput(at time.Time) contracts.AutomationInput {
	in := testInput(at)
	in.Zone = at.Location().String()
	in.Config.Timezone = in.Zone
	in.Config.Reef = domain.ReefSites()[0]
	in.Config.Daylight = domain.DaylightSettings{Enabled: true, LimitMinutes: 180}
	for i := range in.Config.BaseSchedule {
		v := max(0, 6-int(math.Abs(float64(i-12))))
		in.Config.BaseSchedule[i].Channels = domain.Channels{uint8(v * 16), uint8(v * 8)}
	}
	return in
}

func TestReefAlignment(t *testing.T) {
	lisbon := zone(t, "Europe/Lisbon")
	for _, date := range []string{"2024-02-29", "2024-03-31", "2024-10-27", "2024-12-31"} {
		at, _ := time.ParseInLocation("2006-01-02 15:04", date+" 14:30", lisbon)
		in := daylightInput(at)
		mapped, err := ReefTime(in.Config.Reef, at)
		if err != nil || mapped.Format(time.DateOnly) != date || mapped.Location().String() != "Australia/Brisbane" || !mapped.Equal(events(in.Config.Reef, mapped).noon) {
			t.Fatalf("mapping %v %v", mapped, err)
		}
		later, _ := ReefTime(in.Config.Reef, at.Add(3*time.Hour))
		if later.Sub(mapped) != 3*time.Hour {
			t.Fatal("lunar offset differs")
		}
		p := PlanDaylight(in.Config, at)
		if p.Noon != "14:30" {
			t.Fatal(p)
		}
		in.Config.Reef.Alignment = "realtime"
		real, err := ReefTime(in.Config.Reef, at.Add(8*time.Hour))
		if err != nil || !real.Equal(at.Add(8*time.Hour)) || real.Day() == at.Day() {
			t.Fatal(real, err)
		}
	}
	at := time.Date(2024, 6, 20, 3, 18, 0, 0, lisbon)
	in := daylightInput(at)
	in.Config.Reef.Alignment = "realtime"
	p := PlanDaylight(in.Config, at)
	if p.Sunrise != "21:45" || p.Sunset != "08:52" || p.Duration != 667 {
		t.Fatalf("%+v", p)
	}
	out, err := New().Evaluate(in)
	if err != nil || out.Desired[0] != 96 {
		t.Fatal(out.Desired, err)
	}
}

func TestDaylightCurveAndEffects(t *testing.T) {
	in := daylightInput(time.Date(2024, 12, 21, 15, 0, 0, 0, time.UTC))
	in.Config.ScheduleShiftMinutes = 30
	in.Config.Daylight.LimitMinutes = 30
	base := in.Config.BaseSchedule
	p := PlanDaylight(in.Config, in.At)
	if !p.Limited || p.Duration != 750 || p.Original != 720 || p.Dose <= 100 || p.Noon != "15:00" {
		t.Fatal(p)
	}
	evaluate := func() contracts.AutomationResult {
		out, err := New().Evaluate(in)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := evaluate().Desired; got != (domain.Channels{96, 48}) {
		t.Fatal(got)
	}
	in.At = in.At.Add(-375 * time.Minute)
	if got := evaluate().Desired; got != (domain.Channels{}) {
		t.Fatal(got)
	}
	in.At = in.At.Add(375 * time.Minute)
	in.Config.Daylight.Compensate = true
	if got := evaluate().Desired; got != (domain.Channels{92, 46}) {
		t.Fatal(got)
	}
	in.Config.Daylight.Compensate = false
	in.Runtime.SmoothRampActive, in.Runtime.RampConsent = true, true
	in.Config.Acclimation = domain.AcclimationSettings{Enabled: true, StartPercent: 50, DurationDays: 10}
	in.Config.Siesta = domain.SiestaSettings{Enabled: true, Start: "14:30", Intensity: 50, DurationMins: 60}
	if got := evaluate(); got.Source != "ramp" || got.Desired != (domain.Channels{24, 12}) {
		t.Fatal(got)
	}
	in.Config.Daylight.Enabled = false
	normal := evaluate()
	in.Config.Reef = domain.ReefSettings{}
	if normal.Desired != evaluate().Desired || normal.EffectiveSchedule != evaluate().EffectiveSchedule || in.Config.BaseSchedule != base {
		t.Fatal("base curve changed")
	}
	in = daylightInput(fullMoonAfterSaneClock())
	in.Config.Lunar = lunarInput(in.At).Config.Lunar
	in.Config.Lunar.Enabled = true
	if evaluate().Source != "lunar" {
		t.Fatal("lunar inactive")
	}
	in.Config.Lunar.Enabled = false
	restored, err := New().StopLunar(in)
	if err != nil || restored.Output.Desired != evaluate().Desired {
		t.Fatal(restored, err)
	}
}

func TestDaylightFallbackAndBounds(t *testing.T) {
	in := daylightInput(time.Date(2024, 6, 20, 14, 30, 0, 0, time.UTC))
	in.Config.Daylight.Compensate = true
	if p := PlanDaylight(in.Config, in.At); !p.Capped || p.Dose >= 100 || p.sample(in.Config.BaseSchedule, in.At, 100)[0] > 100 {
		t.Fatal(p)
	}
	in.Config.Reef = domain.ReefSettings{Site: "custom", Latitude: 80, Longitude: 15, Timezone: "Arctic/Longyearbyen", NoonMinutes: 720}
	for _, month := range []time.Month{6, 12} {
		in.At = time.Date(2024, month, 21, 12, 0, 0, 0, time.UTC)
		if p := PlanDaylight(in.Config, in.At); p.Fallback == "" {
			t.Fatal(p)
		}
		out, err := New().Evaluate(in)
		if err != nil || out.Desired[0] != 96 {
			t.Fatal(out, err)
		}
	}
	in.Clock.Validity = contracts.ClockUnknown
	if _, err := New().Evaluate(in); !errors.Is(err, ErrClockUntrusted) {
		t.Fatal(err)
	}
	in.Clock.Validity = contracts.ClockValid
	in.Config.Reef.Latitude = 91
	if _, err := New().Evaluate(in); err == nil {
		t.Fatal("accepted invalid latitude")
	}
}

func TestDaylightMidnightAndNativeGuard(t *testing.T) {
	in := daylightInput(time.Date(2024, 12, 31, 23, 30, 0, 0, time.UTC))
	// Rotate the saved curve across midnight and lock its duration.
	original := in.Config.BaseSchedule
	for i := range original {
		in.Config.BaseSchedule[i].Channels = original[(i+12)%24].Channels
	}
	in.Config.Reef.NoonMinutes = 23*60 + 30
	in.Config.Daylight.LimitMinutes = 0
	p := PlanDaylight(in.Config, in.At)
	if p.Duration != 720 || !p.Limited || p.start != 18*60 {
		t.Fatal(p)
	}
	out, err := New().Evaluate(in)
	if err != nil || out.Desired[0] != 96 {
		t.Fatal(out, err)
	}
	in.At = in.At.Add(time.Hour)
	out, err = New().Evaluate(in)
	if err != nil || out.Desired[0] != 80 {
		t.Fatal(out, err)
	}
	in.Config.OutputPolicy = domain.OutputNative
	s := domain.Snapshot{Config: in.Config, ScheduleKnown: true}
	if s.ValidateNativeRamp() == nil {
		t.Fatal("native ramp accepted reef daylight")
	}
	s.Config.Daylight.Enabled = false
	if err := s.ValidateNativeRamp(); err != nil {
		t.Fatal(err)
	}
	in.Config.Seasonal.Enabled = true
	if _, err := New().Evaluate(in); err == nil {
		t.Fatal("conflicting seasonal effects")
	}
}
