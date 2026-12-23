package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func (f *fixture) reefResponse(w http.ResponseWriter, r *http.Request) bool {
	switch r.URL.Path {
	case "/api/reef/preview":
		var body map[string]json.RawMessage
		var site location
		var settings daylight
		if r.Method != "POST" || r.Header.Get("X-CSRF-Token") != "secret-token" ||
			json.NewDecoder(r.Body).Decode(&body) != nil || len(body) != 2 ||
			json.Unmarshal(body["reef"], &site) != nil || site.Site != "Hawaii" ||
			json.Unmarshal(body["daylight"], &settings) != nil || !settings.Enabled || settings.Limit != 90 {
			w.WriteHeader(403)
		} else if f.previews.Add(1) == 1 {
			w.WriteHeader(401)
		} else {
			var months [12]solarDay
			today := solarDay{Sunrise: "07:30", Sunset: "20:30", Duration: 780, Limited: true, Dose: 102.3}
			for i := range months {
				months[i] = today
			}
			json.NewEncoder(w).Encode(map[string]any{"clock_valid": !f.untrusted.Load(), "year": 2026, "today": today, "months": months})
		}
		return true
	}
	if r.Method != "GET" {
		return false
	}
	switch r.URL.Path {
	case "/api/reef/status":
		fmt.Fprint(w, `{"reef":{"site":"Hawaii","latitude":21.31,"longitude":-157.86,"timezone":"Pacific/Honolulu","alignment":"local","noon_minutes":870},"daylight":{"enabled":true,"limit_minutes":90,"compensate":true},"timezone":"Europe/Lisbon","shift":10,"fixed":false,"debug":"secret-cookie"}`)
	case "/api/lunar/status":
		fmt.Fprintf(w, `{"enabled":true,"stopped":false,"active":false,"astronomical":true,"scale_elevation":true,"dark_start":"01:00","dark_minutes":240,"max_intensity":3,"day_threshold":1,"start":"18:00","end":"06:00","clock_valid":%t,"status_available":%t,"phase":0,"illumination":0,"phase_name":"New Moon","extra":"secret-token"}`, !f.untrusted.Load(), !f.untrusted.Load())
	case "/api/lunar/calendar":
		if f.untrusted.Load() {
			http.Error(w, "secret-cookie", 503)
			return true
		}
		var days []moonDay
		for i := 0; i < 30; i++ {
			day := moonDay{Date: time.Date(2026, 1, 25+i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly), Phase: "New Moon", Windows: []string{}, Darkness: "01:00–05:00"}
			if i == 0 {
				day.Windows = []string{"21:15–24:00"}
				day.Peak = 2
			}
			days = append(days, day)
		}
		json.NewEncoder(w).Encode(moonCalendar{Timezone: "Europe/Lisbon", Days: days})
	default:
		return false
	}
	return true
}

func TestReefTools(t *testing.T) {
	s, f, _ := launch(t, "")
	invoke(t, s, "reef_daylight", nil, false, "Pacific/Honolulu", "Europe/Lisbon", `"limit_minutes":90`, `"compensate":true`, `"fixed":false`)
	invoke(t, s, "daylight_preview", nil, false, `"today":`, `"sunrise":"07:30"`, `"dose":102.3`, `"limited":true`)
	invoke(t, s, "lunar_status", nil, false, `"active":false`, `"enabled":true`, `"illumination":0`, `"dark_minutes":240`, `"scale_elevation":true`)
	invoke(t, s, "lunar_calendar", nil, false, "2026-01-25", "2026-02-23", "21:15–24:00", `"windows":[]`, `"peak":2`)
	if f.previews.Load() != 2 || f.logins.Load() != 2 || f.writes.Load() != 0 {
		t.Fatal("unexpected preview, login or write count")
	}
	f.untrusted.Store(true)
	invoke(t, s, "lunar_calendar", nil, true, "503")
	for name, key := range map[string]string{"daylight_preview": "today", "lunar_status": "active"} {
		result, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: name})
		if err != nil || result.IsError {
			t.Fatal(name, err)
		}
		data := result.StructuredContent.(map[string]any)
		if _, ok := data[key]; ok || data["clock_valid"] != false {
			t.Fatalf("%s exposed time-dependent output", name)
		}
	}
}
