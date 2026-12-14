package audit

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/automation"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

type parityFixture struct {
	ID                      string             `json:"id"`
	Source                  string             `json:"source"`
	Model                   domain.DeviceModel `json:"model"`
	InstantLocal            string             `json:"instant_local"`
	ScheduleChannels        domain.Channels    `json:"schedule_channels"`
	ExpectedChannels        *domain.Channels   `json:"expected_channels"`
	ExpectedEffective       *domain.Channels   `json:"expected_effective_channels"`
	ScheduleShiftMinutes    int                `json:"schedule_shift_minutes"`
	SampledBaseHour         int                `json:"sampled_base_hour"`
	AcclimationPercent      int                `json:"acclimation_percent"`
	SiestaDepthPercent      int                `json:"siesta_depth_percent"`
	MasterBrightnessPercent int                `json:"master_brightness_percent"`
	LunarMaxIntensity       uint8              `json:"lunar_max_intensity"`
}

// TestProductionEvaluatorConsumesAuditParityCorpus makes the expanded,
// source-cited corpus a permanent consumer of the same production evaluator
// used by the assembled controller. Fixture edits are therefore executable.
func TestProductionEvaluatorConsumesAuditParityCorpus(t *testing.T) {
	b, err := os.ReadFile("../../testdata/audit/automation-parity.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []parityFixture
	if err := json.Unmarshal(b, &fixtures); err != nil {
		t.Fatal(err)
	}
	if len(fixtures) < 6 {
		t.Fatalf("fixture corpus has %d cases; want >= 6", len(fixtures))
	}
	seen := map[string]bool{}
	for _, f := range fixtures {
		f := f
		t.Run(f.ID, func(t *testing.T) {
			if f.ID == "" || f.Source == "" || seen[f.ID] {
				t.Fatalf("fixture missing unique id/source: %+v", f)
			}
			seen[f.ID] = true
			atTime, err := time.Parse("15:04", f.InstantLocal)
			if err != nil {
				t.Fatal(err)
			}
			at := time.Date(2026, 1, 15, atTime.Hour(), atTime.Minute(), 0, 0, time.UTC)
			zone := "UTC"
			if f.LunarMaxIntensity > 0 {
				// The cited lunar sample is full moon at 21:00 in Tokyo.
				at = time.Date(2025, 3, 14, 12, 0, 0, 0, time.UTC)
				zone = "Asia/Tokyo"
			}
			cfg := domain.ControllerConfig{Model: f.Model, Timezone: "UTC", MasterBrightness: 100}
			for hour := range cfg.BaseSchedule {
				cfg.BaseSchedule[hour] = domain.ScheduleRow{MinuteOfDay: uint16(hour * 60), Channels: f.ScheduleChannels}
			}
			if f.ExpectedEffective != nil {
				cfg.ScheduleShiftMinutes = f.ScheduleShiftMinutes
				for hour := range cfg.BaseSchedule {
					cfg.BaseSchedule[hour].Channels = domain.Channels{}
				}
				cfg.BaseSchedule[f.SampledBaseHour].Channels = f.ScheduleChannels
				cfg.Acclimation = domain.AcclimationSettings{Enabled: true, StartPercent: uint8(f.AcclimationPercent), DurationDays: 1, StartEpoch: uint32(at.Unix())}
			}
			if f.LunarMaxIntensity > 0 {
				cfg.MasterBrightness = uint8(f.MasterBrightnessPercent)
				cfg.Siesta = domain.SiestaSettings{Enabled: true, Start: "21:00", DurationMins: 90, Intensity: uint8(f.SiestaDepthPercent)}
				cfg.Lunar = domain.LunarSettings{Enabled: true, Start: "18:00", End: "23:00", MaxIntensity: f.LunarMaxIntensity, DayThreshold: 100}
			}
			result, err := automation.New().Evaluate(contracts.AutomationInput{Config: cfg, At: at, Zone: zone, Clock: contracts.ClockStatus{Validity: contracts.ClockValid}})
			if err != nil {
				t.Fatal(err)
			}
			if f.ExpectedChannels != nil && result.Desired != *f.ExpectedChannels {
				t.Errorf("desired %v, fixture expects %v", result.Desired, *f.ExpectedChannels)
			}
			if f.ExpectedEffective != nil && result.EffectiveSchedule[12].Channels != *f.ExpectedEffective {
				t.Errorf("effective noon %v, fixture expects %v", result.EffectiveSchedule[12].Channels, *f.ExpectedEffective)
			}
		})
	}
}
