package automation

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

func astroInput() contracts.AutomationInput {
	in := testInput(time.Date(2026, 1, 3, 14, 0, 0, 0, time.UTC))
	in.Config.Reef = domain.ReefSites()[0]
	in.Config.Reef.Alignment = "realtime"
	in.Config.Lunar = domain.LunarSettings{Enabled: true, Astronomical: true, Start: "10:00", End: "02:00", DarkStart: "17:00", DarkMinutes: 60, MaxIntensity: 12}
	for i := range in.Config.BaseSchedule {
		in.Config.BaseSchedule[i].Channels = domain.Channels{}
	}
	return in
}

func TestAstronomicalGatesAndRecovery(t *testing.T) {
	in := astroInput()
	in.Runtime.SmoothRampActive = true
	in.Runtime.RampConsent = true
	check := func(source string) {
		t.Helper()
		r, err := New().Evaluate(in)
		if err != nil || r.Source != source || r.Desired[1] > 12 || source == "lunar" && r.Desired[1] == 0 {
			t.Fatalf("want %s, got %+v %v", source, r, err)
		}
	}
	check("lunar")
	original := in
	b, _ := json.Marshal(in.Config)
	in.Config = domain.ControllerConfig{}
	if err := json.Unmarshal(b, &in.Config); err != nil {
		t.Fatal(err)
	}
	check("lunar")
	in.At = in.At.Add(3 * time.Hour)
	check("ramp")
	in.At = original.At.Add(-13 * time.Hour)
	check("ramp")
	in = original
	in.Config.BaseSchedule[14].Channels[0] = 50
	check("ramp")
	in = original
	in.Runtime.TimedMode = &domain.TimedMode{Kind: domain.ModeFeed, StartedAt: in.At.Add(-time.Minute), ExpiresAt: in.At.Add(time.Minute), Intensity: 5}
	check("feed")
	if action, err := New().StartLunar(in); err != nil || action.Apply {
		t.Fatalf("overrode feed: %v", err)
	}
	in = original
	in.Runtime.SmoothRampActive = false
	in.Runtime.ManualOutput = &domain.Channels{1}
	in.Runtime.LunarActive = true
	check("manual")
	in = original
	in.Clock.Validity = contracts.ClockInvalid
	if _, err := New().Evaluate(in); err == nil {
		t.Fatal("untrusted clock accepted")
	}
	in.Clock.Validity = contracts.ClockValid
	check("lunar")
	pos := moonPosition{fraction: 1, altitude: 30}
	l := in.Config.Lunar
	l.ScaleElevation = true
	if moonTarget(l, domain.Channels{}, in.At, pos) != 6 || moonTarget(l, domain.Channels{}, in.At.Add(-4*time.Hour), pos) != 0 {
		t.Fatal("elevation or fade")
	}
}

func TestCalendarMatchesRuntime(t *testing.T) {
	for _, alignment := range []string{"local", "realtime"} {
		for _, enabled := range []bool{false, true} {
			in := astroInput()
			in.Config.Reef.Alignment = alignment
			in.Zone = "Europe/Lisbon"
			in.Config.Timezone = in.Zone
			in.Config.Daylight = domain.DaylightSettings{Enabled: enabled, LimitMinutes: 120}
			in.Config.Lunar.Start = "18:00"
			in.Config.Lunar.End = "08:00"
			in.Config.Lunar.DarkStart = "02:00"
			for i := 9; i < 17; i++ {
				in.Config.BaseSchedule[i].Channels[0] = 80
			}
			in.At = time.Date(2026, 3, 24, 12, 0, 0, 0, time.UTC)
			days, err := LunarCalendar(context.Background(), in)
			if err != nil || len(days) != 30 || days[5].Date != "2026-03-29" {
				t.Fatalf("calendar %v %v", days, err)
			}
			loc, _ := time.LoadLocation(in.Zone)
			lit, missing := false, false
			for _, day := range days {
				if day.Set == "" || day.Rise == "" {
					missing = true
				}
				for _, window := range day.Windows {
					start := strings.Split(window, "–")[0]
					layout := "2006-01-02 15:04"
					if strings.Contains(start, " ") {
						layout += " MST"
					}
					in.At, err = time.ParseInLocation(layout, day.Date+" "+start, loc)
					if err != nil {
						t.Fatal(err)
					}
					r, err := New().Evaluate(in)
					if err != nil || r.Source != "lunar" || int(r.Desired[1]) > day.Peak {
						t.Fatalf("%v %v %s %v %v", alignment, enabled, in.At, r.Source, err)
					}
					lit = true
				}
			}
			if !lit || !missing {
				t.Errorf("lit %t missing %t", lit, missing)
			}
		}
	}
}

func TestDarkPeriodSpansClockChange(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Lisbon")
	l := astroInput().Config.Lunar
	l.DarkStart = "23:30"
	l.DarkMinutes = 240
	l.End = "08:00"
	for _, day := range []time.Time{time.Date(2026, 3, 28, 23, 30, 0, 0, loc), time.Date(2026, 10, 24, 23, 30, 0, 0, loc)} {
		for i := 0; i < 240; i++ {
			if moonTarget(l, domain.Channels{}, day.Add(time.Duration(i)*time.Minute), moonPosition{fraction: 1, altitude: 60}) != 0 {
				t.Fatal(day, i)
			}
		}
	}
}
