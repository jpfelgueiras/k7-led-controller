package automation

import (
	"math"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

const rad = math.Pi / 180

// NOAA solar calculator equations (Meeus). Returns equation of time in
// minutes and apparent declination in radians at the given UTC instant.
func solarPosition(at time.Time) (float64, float64) {
	t := (float64(at.Unix())/86400 - 10957.5) / 36525
	l := rad * (280.46646 + t*(36000.76983+.0003032*t))
	m := rad * (357.52911 + t*(35999.05029-.0001537*t))
	e := .016708634 - t*(.000042037+.0000001267*t)
	center := math.Sin(m)*(1.914602-t*(.004817+.000014*t)) + math.Sin(2*m)*(.019993-.000101*t) + math.Sin(3*m)*.000289
	omega := rad * (125.04 - 1934.136*t)
	lambda := l + rad*(center-.00569-.00478*math.Sin(omega))
	tilt := rad * (23.439291 - .0130042*t + .00256*math.Cos(omega))
	y := math.Pow(math.Tan(tilt/2), 2)
	eq := y*math.Sin(2*l) - 2*e*math.Sin(m) + 4*e*y*math.Sin(m)*math.Cos(2*l) - .5*y*y*math.Sin(4*l) - 1.25*e*e*math.Sin(2*m)
	return 4 * eq / rad, math.Asin(math.Sin(tilt) * math.Sin(lambda))
}

type solarDay struct{ rise, noon, set time.Time }

func minutes(n float64) time.Duration { return time.Duration(n * float64(time.Minute)) }

// Select the solar transit nearest the requested civil noon, including
// zones on the other side of the international date line.
func events(r domain.ReefSettings, near time.Time) solarDay {
	y, m, d := near.UTC().Date()
	mean := time.Date(y, m, d, 12, 0, 0, 0, time.UTC).Add(minutes(-4 * r.Longitude))
	mean = mean.Add(near.Sub(mean).Round(24 * time.Hour))
	transit := mean
	for i := 0; i < 2; i++ {
		eq, _ := solarPosition(transit)
		transit = mean.Add(minutes(-eq))
	}
	event := func(sign float64) time.Time {
		at := transit.Add(minutes(sign * 360))
		lat := r.Latitude * rad
		for i := 0; i < 4; i++ {
			eq, dec := solarPosition(at)
			cosH := (math.Cos(90.833*rad) - math.Sin(lat)*math.Sin(dec)) / (math.Cos(lat) * math.Cos(dec))
			if math.Abs(cosH) > 1 {
				return time.Time{}
			}
			at = mean.Add(minutes(sign*4*math.Acos(cosH)/rad - eq))
		}
		return at
	}
	return solarDay{event(-1), transit, event(1)}
}

// reefFrame returns the events for this reef day and the translation
// from real instants to aquarium instants, before any manual day shift.
func reefFrame(r domain.ReefSettings, at time.Time) (solarDay, time.Duration, *time.Location, error) {
	r, err := r.Resolve()
	if err != nil {
		return solarDay{}, 0, nil, err
	}
	zone, err := time.LoadLocation(r.Timezone)
	if err != nil {
		return solarDay{}, 0, nil, err
	}
	date := at
	if r.Alignment == "realtime" {
		date = at.In(zone)
	}
	y, m, d := date.Date()
	day := events(r, time.Date(y, m, d, 12, 0, 0, 0, zone))
	if r.Alignment == "realtime" {
		return day, 0, zone, nil
	}
	anchor := time.Date(y, m, d, r.NoonMinutes/60, r.NoonMinutes%60, 0, 0, at.Location())
	return day, anchor.Sub(day.noon), zone, nil
}

// ReefTime maps an aquarium instant to the reef clock. Use the same
// translation for lunar calculations, even with daylight adaptation off.
func ReefTime(r domain.ReefSettings, at time.Time) (time.Time, error) {
	_, shift, zone, err := reefFrame(r, at)
	if err != nil {
		return time.Time{}, err
	}
	return at.Add(-shift).In(zone), nil
}
