package automation

import (
	"math"
	"time"
)

type moonPosition struct {
	phase, fraction, altitude float64
}

// Truncated Meeus lunar series (Astronomical Algorithms, chapters 25 and 47).
// The horizon is the geometric topocentric center, without refraction.
func moonAt(at time.Time, latitude, longitude float64) moonPosition {
	const rad = math.Pi / 180
	d := float64(at.Unix())/86400 - 10957.5
	t := d / 36525
	l := 218.3164477 + 13.17639648*d - .0015786*t*t
	D := (297.8501921 + 12.19074912*d - .0018819*t*t) * rad
	m := (357.5291092 + .98560028*d) * rad
	p := (134.9633964 + 13.06499295*d + .0087414*t*t) * rad
	f := (93.272095 + 13.22935024*d - .0036539*t*t) * rad
	sin, cos := math.Sin, math.Cos
	lon := rad * (l + 6.289*sin(p) + 1.274*sin(2*D-p) + .658*sin(2*D) +
		.214*sin(2*p) - .186*sin(m) - .114*sin(2*f) + .059*sin(2*D-2*p) +
		.057*sin(2*D-m-p) + .053*sin(2*D+p) + .046*sin(2*D-m) +
		.041*sin(p-m) - .035*sin(D) - .030*sin(m+p) + .015*sin(2*D-2*f) + .011*sin(4*D-p) + .010*sin(3*p))
	lat := rad * (5.128*sin(f) + .281*sin(p+f) + .278*sin(p-f) + .173*sin(2*D-f) +
		.055*sin(2*D-p+f) + .046*sin(2*D-p-f) + .033*sin(2*D+f) + .017*sin(2*p+f))
	distance := 385000.56 - 20905*cos(p) - 3699*cos(2*D-p) - 2956*cos(2*D) - 570*cos(2*p)
	eps := (23.43929 - .013*t) * rad
	ra := math.Atan2(sin(lon)*cos(eps)-math.Tan(lat)*sin(eps), cos(lon))
	dec := math.Asin(sin(lat)*cos(eps) + cos(lat)*sin(eps)*sin(lon))
	ha := (280.46061837+360.98564736629*d+longitude)*rad - ra
	h := math.Asin(sin(latitude*rad)*sin(dec) + cos(latitude*rad)*cos(dec)*cos(ha))
	altitude := math.Atan2(sin(h)-6378.14/distance, cos(h)) / rad
	sun := (280.46646 + .98564736*d + 1.9146*sin(m) + .020*sin(2*m)) * rad
	phase := (lon - sun) / (2 * math.Pi)
	return moonPosition{phase - math.Floor(phase), (1 - cos(lat)*cos(lon-sun)) / 2, altitude}
}
