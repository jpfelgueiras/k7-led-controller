package domain

import (
	"errors"
	"math"
	"strings"
	"time"
)

type ReefSettings struct {
	Site        string  `json:"site"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	Timezone    string  `json:"timezone"`
	Alignment   string  `json:"alignment"`
	NoonMinutes int     `json:"noon_minutes"`
}

type DaylightSettings struct {
	Enabled      bool `json:"enabled"`
	LimitMinutes int  `json:"limit_minutes"`
	Compensate   bool `json:"compensate"`
}

func ReefSites() []ReefSettings {
	return []ReefSettings{
		{"Great Barrier Reef", -16.92, 145.78, "Australia/Brisbane", "local", 870},
		{"Raja Ampat", -.23, 130.51, "Asia/Jayapura", "local", 870},
		{"Maldives", 4.18, 73.51, "Indian/Maldives", "local", 870},
		{"Red Sea", 27.26, 33.81, "Africa/Cairo", "local", 870},
		{"Fiji", -17.78, 177.38, "Pacific/Fiji", "local", 870},
		{"Bali", -8.41, 115.59, "Asia/Makassar", "local", 870},
		{"Hawaii", 21.31, -157.86, "Pacific/Honolulu", "local", 870},
	}
}

func (r ReefSettings) Resolve() (ReefSettings, error) {
	if r == (ReefSettings{}) {
		return ReefSites()[0], nil
	}
	if r.Alignment == "" {
		r.Alignment = "local"
	}
	if (r.Alignment != "local" && r.Alignment != "realtime") || r.NoonMinutes < 0 || r.NoonMinutes >= MinutesPerDay {
		return r, errors.New("invalid reef alignment or solar noon")
	}
	for _, p := range ReefSites() {
		if r.Site == p.Site {
			r.Latitude, r.Longitude, r.Timezone = p.Latitude, p.Longitude, p.Timezone
			return r, nil
		}
	}
	if r.Site != "custom" || math.IsNaN(r.Latitude) || math.IsNaN(r.Longitude) || math.Abs(r.Latitude) > 90 || math.Abs(r.Longitude) > 180 {
		return r, errors.New("invalid reef site or coordinates")
	}
	if r.Timezone == "" || r.Timezone == "Local" || strings.HasPrefix(r.Timezone, "right/") {
		return r, errors.New("reef requires an IANA time zone")
	}
	_, err := time.LoadLocation(r.Timezone)
	return r, err
}
