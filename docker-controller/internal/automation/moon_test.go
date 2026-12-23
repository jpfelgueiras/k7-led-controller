package automation

import (
	"math"
	"testing"
	"time"
)

// PyEphem 4.2.1, observer pressure 0, use_center=True, UTC January 2026.
// Site, day, midnight elevation and illumination, rise and set in UTC minutes.
func TestMoonEphemeris(t *testing.T) {
	for _, tc := range []struct {
		lat, lon                float64
		day                     int
		elevation, illumination float64
		rise, set               int
	}{
		{-18.3, 147.7, 3, -63.65, 99.59, 537, 1199},
		{3.2, 73.2, 18, -11.26, .80, 52, 777},
		{27.2, 33.9, 26, -25.17, 47.87, 546, 1373},
		{21.3, -157.8, 10, -32.68, 56.52, 631, 1328},
	} {
		day := time.Date(2026, 1, tc.day, 0, 0, 0, 0, time.UTC)
		moon := moonAt(day, tc.lat, tc.lon)
		if math.Abs(moon.altitude-tc.elevation) > .3 || math.Abs(moon.fraction*100-tc.illumination) > 1 {
			t.Errorf("%v: %+v", day, moon)
		}
		for i := 1; i < 1440; i++ {
			next := moonAt(day.Add(time.Duration(i)*time.Minute), tc.lat, tc.lon)
			if next.altitude > 0 && moon.altitude <= 0 {
				if abs := i - tc.rise; abs < -3 || abs > 3 {
					t.Errorf("%v rise %d", day, i)
				}
				tc.rise = 0
			}
			if next.altitude <= 0 && moon.altitude > 0 {
				if abs := i - tc.set; abs < -3 || abs > 3 {
					t.Errorf("%v set %d", day, i)
				}
				tc.set = 0
			}
			moon = next
		}
		if tc.rise != 0 || tc.set != 0 {
			t.Errorf("%v missing events", day)
		}
	}
}
