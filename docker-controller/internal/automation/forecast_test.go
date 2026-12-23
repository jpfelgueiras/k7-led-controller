package automation

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

func reefChartInput() contracts.AutomationInput {
	in := astroInput()
	in.At = time.Date(2026, 12, 23, 10, 15, 0, 0, time.UTC)
	in.Config.Timezone = "Europe/Lisbon"
	in.Zone = in.Config.Timezone
	in.Config.Reef = domain.ReefSites()[0]
	in.Config.Daylight = domain.DaylightSettings{Enabled: true, LimitMinutes: 120}
	in.Config.Lunar = domain.LunarSettings{Astronomical: true, ScaleElevation: true, Enabled: true, Start: "18:30", End: "06:30", DarkStart: "01:00", DarkMinutes: 240, MaxIntensity: 3, DayThreshold: 1}
	for i := 9; i <= 20; i++ {
		row := &in.Config.BaseSchedule[i]
		switch i {
		case 9, 20:
			row.Channels = domain.Channels{3, 11, 11, 11, 11, 0}
		case 10, 19:
			row.Channels = domain.Channels{6, 22, 22, 22, 22, 3}
		default:
			row.Channels = domain.Channels{17, 50, 50, 39, 50, 11}
		}
	}
	return in
}

func TestForecastMatchesController(t *testing.T) {
	in := reefChartInput()
	f, err := Forecast(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Points) != 1440 || f.Now != 615 || !reflect.DeepEqual(f.Darkness, [][2]int{{60, 300}}) {
		t.Fatal(len(f.Points), f.Now, f.Darkness)
	}
	want := []ForecastEvent{{"Moonset", 386}, {"Sunrise", 475}, {"Moonrise", 1226}, {"Sunset", 1264}}
	if !reflect.DeepEqual(f.Events, want) {
		t.Fatalf("events %+v", f.Events)
	}
	for i, p := range f.Points {
		in.At = f.Start.Add(time.Duration(i) * time.Minute)
		result, err := New().Evaluate(in)
		if err != nil || p != result.Desired {
			t.Fatalf("%v got %v want %v (%v)", in.At, p, result.Desired, err)
		}
		if i >= 60 && i < 300 && p != (domain.Channels{}) {
			t.Fatal("light in dark window", i, p)
		}
		if p[1] > 50 {
			t.Fatal("overshoot", i, p)
		}
	}
	if f.Points[1274][1] != 0 || f.Points[1275][1] == 0 {
		t.Fatal("moonlight onset")
	}
}

func TestForecastTransitions(t *testing.T) {
	for _, tc := range []struct {
		month      time.Month
		day, count int
	}{{3, 29, 1380}, {10, 25, 1500}, {1, 8, 1440}} {
		in := reefChartInput()
		in.At = time.Date(2026, tc.month, tc.day, 12, 0, 0, 0, time.UTC)
		if tc.month == 1 {
			in.At = in.At.AddDate(1, 0, 0)
		} else {
			in.Config.Reef.Alignment = "realtime"
		}
		f, err := Forecast(context.Background(), in)
		if err != nil || len(f.Points) != tc.count {
			t.Fatal(tc, len(f.Points), err)
		}
		for i := 0; i < len(f.Points); i += 13 {
			in.At = f.Start.Add(time.Duration(i) * time.Minute)
			r, err := New().Evaluate(in)
			if err != nil || r.Desired != f.Points[i] {
				t.Fatal(tc, i, err)
			}
			if tc.month == 1 && r.Source == "lunar" {
				t.Fatal("unexpected new moon contribution")
			}
		}
	}
}

func TestForecastDarknessPreservesBase(t *testing.T) {
	in := reefChartInput()
	in.Config.Daylight.Enabled = false
	in.Config.BaseSchedule[2].Channels[0] = 1
	in.Runtime.ManualOutput = &domain.Channels{9}
	f, err := Forecast(context.Background(), in)
	if err != nil || f.Override != "manual" || f.Points[120] != (domain.Channels{1}) {
		t.Fatal(err, f.Override)
	}
	in.Clock.Validity = contracts.ClockInvalid
	if _, err := Forecast(context.Background(), in); err == nil {
		t.Fatal("untrusted clock")
	}
}
