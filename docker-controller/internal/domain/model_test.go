package domain

import (
	"encoding/json"
	"errors"
	"strconv"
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

func TestModelSpecificValidationRejectsMiniUnusedScheduleAndManualChannels(t *testing.T) {
	for channel := 3; channel < ChannelCount; channel++ {
		t.Run("schedule-channel-"+strconv.Itoa(channel+1), func(t *testing.T) {
			config := validConfig()
			config.Model = ModelMini
			config.BaseSchedule[12].Channels[channel] = 1
			if err := config.Validate(); !errors.Is(err, ErrUnsupportedChannelForModel) {
				t.Fatalf("Mini schedule channel %d error=%v, want unsupported-channel error", channel+1, err)
			}
		})

		t.Run("manual-channel-"+strconv.Itoa(channel+1), func(t *testing.T) {
			config := validConfig()
			config.Model = ModelMini
			manual := Channels{}
			manual[channel] = 1
			snapshot := Snapshot{Config: config, ManualChannels: manual}
			if err := snapshot.Validate(); !errors.Is(err, ErrUnsupportedChannelForModel) {
				t.Fatalf("Mini manual channel %d error=%v, want unsupported-channel error", channel+1, err)
			}
			snapshot.ManualChannels = Channels{}
			snapshot.Runtime.ManualOutput = &manual
			if err := snapshot.Validate(); !errors.Is(err, ErrUnsupportedChannelForModel) {
				t.Fatalf("Mini runtime manual channel %d error=%v, want unsupported-channel error", channel+1, err)
			}
		})
	}
}

func TestModelSpecificValidationPreservesAllProChannels(t *testing.T) {
	channels := Channels{10, 20, 30, 40, 50, 60}
	if err := channels.ValidateForModel(ModelPro); err != nil {
		t.Fatalf("Pro six-channel output rejected: %v", err)
	}

	config := validConfig()
	for row := range config.BaseSchedule {
		config.BaseSchedule[row].Channels = channels
	}
	config.ChannelLimits = channels
	if err := config.Validate(); err != nil {
		t.Fatalf("Pro six-channel schedule and limits rejected: %v", err)
	}

	manual := channels
	snapshot := Snapshot{Config: config, ManualChannels: channels}
	snapshot.Runtime.ManualOutput = &manual
	if err := snapshot.Validate(); err != nil {
		t.Fatalf("Pro six-channel snapshot rejected: %v", err)
	}
}

func TestMiniLegacyChannelLimitsRemainRangeValidAndCompatible(t *testing.T) {
	config := validConfig()
	config.Model = ModelMini
	for i := range config.ChannelLimits {
		config.ChannelLimits[i] = 100
		config.ChannelVisibility[i] = true
	}
	snapshot := Snapshot{Config: config}
	if err := snapshot.Validate(); err != nil {
		t.Fatalf("legacy Mini snapshot with six range-valid UI limit/visibility entries rejected: %v", err)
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
