package domain

import (
	"encoding/json"
	"errors"
	"testing"
)

func validConfig() ControllerConfig {
	config := ControllerConfig{Model: ModelPro, Timezone: "Europe/Lisbon"}
	for i := range config.BaseSchedule {
		config.BaseSchedule[i].MinuteOfDay = uint16(i * 60)
	}
	return config
}

func TestChannelsValidateSupportedRange(t *testing.T) {
	valid := Channels{0, 100, 1, 2, 3, 4}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid channels rejected: %v", err)
	}

	invalid := Channels{0, 1, 2, 3, 4, 101}
	if err := invalid.Validate(); !errors.Is(err, ErrInvalidChannels) {
		t.Fatalf("expected ErrInvalidChannels, got %v", err)
	}
}

func TestScheduleValidateRequiresOrderedPoints(t *testing.T) {
	var schedule Schedule
	for i := range schedule {
		schedule[i].MinuteOfDay = uint16(i * 60)
	}
	if err := schedule.Validate(); err != nil {
		t.Fatalf("valid schedule rejected: %v", err)
	}

	schedule[12].MinuteOfDay = schedule[11].MinuteOfDay
	if err := schedule.Validate(); !errors.Is(err, ErrInvalidSchedule) {
		t.Fatalf("expected ErrInvalidSchedule, got %v", err)
	}
}

func TestDeviceModelValidate(t *testing.T) {
	for _, model := range []DeviceModel{ModelMini, ModelPro} {
		if err := model.Validate(); err != nil {
			t.Errorf("%q rejected: %v", model, err)
		}
	}
	if err := DeviceModel("unknown").Validate(); !errors.Is(err, ErrInvalidModel) {
		t.Fatalf("expected ErrInvalidModel, got %v", err)
	}
}

func TestControllerConfigValidateSupportsFirmwareMasterRange(t *testing.T) {
	config := validConfig()
	config.MasterBrightness = MaxMasterBrightness
	if err := config.Validate(); err != nil {
		t.Fatalf("maximum firmware master brightness rejected: %v", err)
	}

	config.MasterBrightness = MaxMasterBrightness + 1
	if err := config.Validate(); err == nil {
		t.Fatal("master brightness above firmware maximum was accepted")
	}
}

func TestControllerConfigValidateEnforcesFirmwareModeRanges(t *testing.T) {
	config := validConfig()
	config.TimedModes.FeedDurationMinutes = 60
	config.TimedModes.FeedIntensity = 100
	config.TimedModes.MaintenanceDurationMinutes = 180
	config.TimedModes.MaintenanceIntensity = 100
	if err := config.Validate(); err != nil {
		t.Fatalf("maximum firmware timed mode settings rejected: %v", err)
	}

	config.TimedModes.FeedDurationMinutes = 61
	if err := config.Validate(); err == nil {
		t.Fatal("feed duration above firmware maximum was accepted")
	}
}

func TestRuntimeStateLunarActiveIsAdditiveAndIndependent(t *testing.T) {
	// Older persisted snapshots omit lunar_active; the zero value keeps them
	// readable and leaves LunarStopped as the automatic schedule override.
	var old RuntimeState
	if err := json.Unmarshal([]byte(`{"lunar_stopped":true}`), &old); err != nil {
		t.Fatalf("decode prior runtime state: %v", err)
	}
	if old.LunarActive || !old.LunarStopped {
		t.Fatalf("prior state mapped incorrectly: %+v", old)
	}

	want := RuntimeState{LunarActive: true, LunarStopped: false}
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatalf("encode runtime state: %v", err)
	}
	var got RuntimeState
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("decode runtime state: %v", err)
	}
	if got != want {
		t.Fatalf("runtime Lunar flags changed in round trip: got %+v, want %+v", got, want)
	}
}
