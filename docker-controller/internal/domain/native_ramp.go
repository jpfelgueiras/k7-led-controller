package domain

import (
	"errors"
	"time"
)

type NativeRamp struct {
	Original   NativeRestoreTarget `json:"original"`
	LampName   string              `json:"lamp_name"`
	Expected   Schedule            `json:"expected"`
	Pending    *Schedule           `json:"pending,omitempty"`
	Stopping   bool                `json:"stopping,omitempty"`
	Conflict   string              `json:"conflict,omitempty"`
	AttemptDay string              `json:"attempt_day"`
	Attempts   int                 `json:"attempts"`
}

func (s Snapshot) ValidateNativeRamp() error {
	config, runtime := s.Config, s.Runtime
	if config.OutputPolicy != OutputNative || !s.ScheduleKnown || runtime.ManualOutput != nil ||
		runtime.NativeRestorePending || runtime.NativeRestoreTarget != nil || runtime.SmoothRampActive ||
		runtime.LunarActive || runtime.TimedMode != nil {
		return errors.New("native ramp requires idle native Auto with a known schedule and no pending restore")
	}
	if config.MasterBrightness != 100 || config.ScheduleShiftMinutes != 0 || config.Seasonal.Enabled || config.Daylight.Enabled ||
		config.Siesta.Enabled || config.Acclimation.Enabled || config.Lunar.Enabled {
		return errors.New("native ramp requires an unmodified schedule, 100% master and other effects disabled")
	}
	for hour, row := range config.BaseSchedule {
		if int(row.MinuteOfDay) != hour*60 {
			return errors.New("native ramp requires one row at the start of each hour")
		}
	}
	journal := s.NativeRamp
	if journal == nil {
		return nil
	}
	if _, err := time.Parse(time.DateOnly, journal.AttemptDay); err != nil {
		return errors.New("invalid native ramp attempt day")
	}
	if journal.Original.Model != config.Model || journal.Original.Schedule != config.BaseSchedule ||
		journal.Original.Manual.ValidateForModel(config.Model) != nil || journal.Attempts < 0 {
		return errors.New("invalid native ramp baseline")
	}
	for _, candidate := range []*Schedule{&journal.Expected, journal.Pending} {
		if candidate == nil {
			continue
		}
		changed := false
		for hour, row := range candidate {
			if row == config.BaseSchedule[hour] {
				continue
			}
			if changed || int(row.MinuteOfDay) != hour*60 || row.Channels.ValidateForModel(config.Model) != nil {
				return errors.New("invalid temporary native ramp row")
			}
			changed = true
		}
	}
	return nil
}
