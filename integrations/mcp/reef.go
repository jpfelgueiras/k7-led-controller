package main

import (
	"context"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type location struct {
	Site        string  `json:"site"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	Timezone    string  `json:"timezone"`
	Alignment   string  `json:"alignment"`
	NoonMinutes int     `json:"noon_minutes"`
}

type daylight struct {
	Enabled    bool `json:"enabled"`
	Limit      int  `json:"limit_minutes"`
	Compensate bool `json:"compensate"`
}

type reefSettings struct {
	Reef     location `json:"reef"`
	Daylight daylight `json:"daylight"`
	Timezone string   `json:"timezone"`
	Shift    int      `json:"shift"`
	Fixed    bool     `json:"fixed"`
}

func (c *controller) reef(ctx context.Context) (reefSettings, error) {
	var v reefSettings
	if err := c.call(ctx, "/api/reef/status", nil, &v); err != nil {
		return reefSettings{}, err
	}
	r := v.Reef
	if v.Timezone == "" || r.Site == "" || r.Timezone == "" || (r.Alignment != "local" && r.Alignment != "realtime") ||
		r.Latitude < -90 || r.Latitude > 90 || r.Longitude < -180 || r.Longitude > 180 || r.NoonMinutes < 0 || r.NoonMinutes >= 1440 ||
		v.Daylight.Limit < 0 || v.Daylight.Limit > 1440 || v.Fixed && v.Daylight.Enabled {
		return reefSettings{}, errInvalid
	}
	return v, nil
}

type solarDay struct {
	Sunrise  string  `json:"sunrise"`
	Noon     string  `json:"noon"`
	Sunset   string  `json:"sunset"`
	Natural  int     `json:"natural"`
	Original int     `json:"original"`
	Duration int     `json:"duration"`
	Limited  bool    `json:"limited"`
	Dose     float64 `json:"dose"`
	Capped   bool    `json:"capped"`
	Fallback string  `json:"fallback"`
}

type solarPreview struct {
	Timezone   string     `json:"timezone"`
	Enabled    bool       `json:"enabled"`
	ClockValid bool       `json:"clock_valid"`
	Year       int        `json:"year"`
	Today      *solarDay  `json:"today,omitempty"`
	Months     []solarDay `json:"months"`
}

func (c *controller) preview(ctx context.Context) (solarPreview, error) {
	cfg, err := c.reef(ctx)
	if err != nil {
		return solarPreview{}, err
	}
	var v solarPreview
	body := map[string]any{"reef": cfg.Reef, "daylight": cfg.Daylight}
	if err = c.call(ctx, "/api/reef/preview", body, &v); err != nil {
		return solarPreview{}, err
	}
	if len(v.Months) != 12 || v.Year <= 0 || v.ClockValid && v.Today == nil {
		return solarPreview{}, errInvalid
	}
	v.Timezone, v.Enabled = cfg.Timezone, cfg.Daylight.Enabled
	if !v.ClockValid {
		v.Today = nil
	}
	return v, nil
}

type lunarStatus struct {
	Enabled        bool     `json:"enabled"`
	Stopped        bool     `json:"stopped"`
	Active         *bool    `json:"active,omitempty"`
	Astronomical   bool     `json:"astronomical"`
	Track          bool     `json:"track_moonrise"`
	Scale          bool     `json:"scale_elevation"`
	Start          string   `json:"start"`
	End            string   `json:"end"`
	ClampStart     string   `json:"clamp_start"`
	ClampEnd       string   `json:"clamp_end"`
	DarkStart      string   `json:"dark_start"`
	DarkMinutes    int      `json:"dark_minutes"`
	Maximum        int      `json:"max_intensity"`
	Threshold      int      `json:"day_threshold"`
	ClockValid     bool     `json:"clock_valid"`
	Available      bool     `json:"status_available"`
	Phase          *float64 `json:"phase,omitempty"`
	PhaseName      string   `json:"phase_name,omitempty"`
	Illumination   *int     `json:"illumination,omitempty"`
	EffectiveStart string   `json:"effective_start,omitempty"`
	EffectiveEnd   string   `json:"effective_end,omitempty"`
	Shift          *int     `json:"shift_minutes,omitempty"`
}

func (c *controller) lunar(ctx context.Context) (lunarStatus, error) {
	var v lunarStatus
	if err := c.call(ctx, "/api/lunar/status", nil, &v); err != nil {
		return lunarStatus{}, err
	}
	if v.Start == "" || v.End == "" || v.Maximum < 0 || v.Maximum > 100 || v.DarkMinutes < 0 || v.DarkMinutes > 1440 ||
		v.Threshold < 0 || v.Threshold > 100 || v.Track && v.Astronomical {
		return lunarStatus{}, errInvalid
	}
	if !v.ClockValid || !v.Available {
		v.Available = false
		v.Active, v.Phase, v.Illumination, v.Shift = nil, nil, nil, nil
		v.PhaseName, v.EffectiveStart, v.EffectiveEnd = "", "", ""
	} else if v.Active == nil || v.Phase == nil || *v.Phase < 0 || *v.Phase > 1 || v.Illumination == nil || *v.Illumination < 0 || *v.Illumination > 100 {
		return lunarStatus{}, errInvalid
	}
	return v, nil
}

type moonDay struct {
	Date         string   `json:"date"`
	Phase        string   `json:"phase"`
	Illumination int      `json:"illumination"`
	Rise         string   `json:"rise"`
	Set          string   `json:"set"`
	Windows      []string `json:"windows"`
	Darkness     string   `json:"darkness"`
	Peak         int      `json:"peak"`
}

type moonCalendar struct {
	Timezone string    `json:"timezone"`
	Days     []moonDay `json:"days"`
}

func (c *controller) calendar(ctx context.Context) (moonCalendar, error) {
	var v moonCalendar
	if err := c.call(ctx, "/api/lunar/calendar", nil, &v); err != nil {
		return moonCalendar{}, fmt.Errorf("lunar calendar requires astronomical timing, a trusted clock and a known schedule: %w", err)
	}
	if v.Timezone == "" || len(v.Days) != 30 {
		return moonCalendar{}, errInvalid
	}
	var prev time.Time
	for i, d := range v.Days {
		date, err := time.Parse(time.DateOnly, d.Date)
		if err != nil || i > 0 && !date.Equal(prev.AddDate(0, 0, 1)) || d.Windows == nil || d.Phase == "" || d.Peak < 0 || d.Peak > 100 || d.Illumination < 0 || d.Illumination > 100 {
			return moonCalendar{}, errInvalid
		}
		prev = date
	}
	return v, nil
}

func registerReefTools(s *mcp.Server, c *controller) {
	readTool(s, "reef_daylight", "Saved reef site and coordinates, alignment, aquarium timezone, noon and manual shift in minutes, daylight limit and relative dose compensation. Fixed seasonal shift and reef daylight are mutually exclusive.", c.reef)
	readTool(s, "daylight_preview", "Calculated aquarium daylight today and the 21st of each month from January through December. Original, natural and adjusted duration in minutes, dose as percent of base. Check fallback and enabled. Invalid clock gives reference year only. No settings are saved.", c.preview)
	readTool(s, "lunar_status", "Lunar configuration, stop override, clock, phase and current controller activity. Distinguish astronomical, approximate tracking and fixed timing. Effective start/end bound the allowed window. Use lunar_calendar for calculated windows. Physical output is unknown.", c.lunar)
	readTool(s, "lunar_calendar", "30 aquarium dates with rise, set, illumination, potential moonlight windows, lunar darkness and peak percent. Join adjacent dates for overnight windows. Requires astronomical timing, a trusted clock and a known schedule. Overrides and outages can change output.", c.calendar)
}
