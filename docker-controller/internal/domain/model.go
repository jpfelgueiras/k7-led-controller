// Package domain contains the platform-independent data shared by the Linux
// controller components. It intentionally performs no I/O or time reads.
package domain

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

const (
	ChannelCount        = 6
	ScheduleRows        = 24
	MinutesPerDay       = 24 * 60
	MaxBrightness       = 100
	MaxMasterBrightness = 200
)

type DeviceModel string

const (
	ModelMini DeviceModel = "k7mini"
	ModelPro  DeviceModel = "k7pro"
)

type Channel uint8

const (
	ChannelWhite Channel = iota
	ChannelRoyalBlue
	ChannelGreen
	ChannelUV
	ChannelCyan
	ChannelRed
)

// Channels preserves the six byte order used by the lamp protocol.
// Mini lamps use the first three physical channels; the remaining entries are zero.
type Channels [ChannelCount]uint8

type ScheduleRow struct {
	MinuteOfDay uint16   `json:"minute_of_day"`
	Channels    Channels `json:"channels"`
}

// Schedule is exactly 24 ordered points, matching the current firmware contract.
type Schedule [ScheduleRows]ScheduleRow

type LunarSettings struct {
	Astronomical   bool   `json:"astronomical"`
	ScaleElevation bool   `json:"scale_elevation"`
	DarkStart      string `json:"dark_start"`
	DarkMinutes    uint16 `json:"dark_minutes"`
	Enabled        bool   `json:"enabled"`
	Start          string `json:"start"`
	End            string `json:"end"`
	ClampStart     string `json:"clamp_start"`
	ClampEnd       string `json:"clamp_end"`
	MaxIntensity   uint8  `json:"max_intensity"`
	DayThreshold   uint8  `json:"day_threshold"`
	TrackMoonrise  bool   `json:"track_moonrise"`
}

type SiestaSettings struct {
	Enabled      bool   `json:"enabled"`
	Start        string `json:"start"`
	DurationMins uint16 `json:"duration"`
	Intensity    uint8  `json:"intensity"`
}

type AcclimationSettings struct {
	Enabled      bool   `json:"enabled"`
	StartPercent uint8  `json:"start_percent"`
	DurationDays uint16 `json:"duration_days"`
	StartEpoch   uint32 `json:"start_epoch"`
}

type SeasonalSettings struct {
	Enabled         bool   `json:"enabled"`
	MaxShiftMinutes uint16 `json:"max_shift_minutes"`
}

// TimedModeSettings contains the values the ESP32 persists for future Feed
// and Maintenance sessions. Active expiry instants are stored in RuntimeState.
type TimedModeSettings struct {
	FeedDurationMinutes        uint16 `json:"feed_duration"`
	FeedIntensity              uint8  `json:"feed_intensity"`
	MaintenanceDurationMinutes uint16 `json:"maintenance_duration"`
	MaintenanceIntensity       uint8  `json:"maintenance_intensity"`
}

type OutputPolicy string

const (
	OutputNative  OutputPolicy = "native"
	OutputManaged OutputPolicy = "controller"
)

// Managed preserves the behavior of snapshots written before output policy existed.
// Effective treats pre-RC6 snapshots as controller-managed.
func (p OutputPolicy) Effective() OutputPolicy {
	if p == "" {
		return OutputManaged
	}
	return p
}

func (p OutputPolicy) Managed() bool { return p != OutputNative }

type ControllerConfig struct {
	OutputPolicy         OutputPolicy `json:"output_policy,omitempty"`
	Model                DeviceModel  `json:"device"`
	BaseSchedule         Schedule     `json:"schedule"`
	ScheduleShiftMinutes int          `json:"schedule_shift_minutes"`
	RampIntervalMinutes  int          `json:"ramp_interval_minutes,omitempty"`
	MasterBrightness     uint8        `json:"master_brightness"`
	// ChannelLimits and ChannelVisibility are legacy snapshot/profile fields.
	// Active preferences remain UI-local and are applied once before schedule
	// submission; the automation engine must not apply these fields again.
	ChannelLimits     Channels            `json:"channel_limits"`
	ChannelVisibility [ChannelCount]bool  `json:"channel_visibility"`
	ActivePreset      string              `json:"active_preset,omitempty"`
	ActiveProfile     string              `json:"active_profile,omitempty"`
	Timezone          string              `json:"timezone"`
	Lunar             LunarSettings       `json:"lunar"`
	Siesta            SiestaSettings      `json:"siesta"`
	Acclimation       AcclimationSettings `json:"acclimation"`
	Reef              ReefSettings        `json:"reef"`
	Daylight          DaylightSettings    `json:"daylight"`
	Seasonal          SeasonalSettings    `json:"seasonal"`
	TimedModes        TimedModeSettings   `json:"timed_modes"`
}

type TimedModeKind string

const (
	ModeFeed        TimedModeKind = "feed"
	ModeMaintenance TimedModeKind = "maintenance"
)

// TimedMode stores wall-clock instants so a restart can determine whether a
// mode expired while the process was down. Runtime timers must not be persisted.
type TimedMode struct {
	Kind      TimedModeKind `json:"kind"`
	StartedAt time.Time     `json:"started_at"`
	ExpiresAt time.Time     `json:"expires_at"`
	Intensity uint8         `json:"intensity"`
}

// NativeRestoreTarget captures the persisted schedule and manual registers
// before the controller temporarily takes ownership of lamp output.
type NativeRestoreTarget struct {
	Model    DeviceModel `json:"device"`
	Schedule Schedule    `json:"schedule"`
	Manual   Channels    `json:"manual"`
}

type RuntimeState struct {
	ManualOutput         *Channels            `json:"manual_output,omitempty"`
	SmoothRampActive     bool                 `json:"smooth_ramp_active"`
	RampConsent          bool                 `json:"ramp_consent"`
	NativeRestorePending bool                 `json:"native_restore_pending,omitempty"`
	NativeRestoreTarget  *NativeRestoreTarget `json:"native_restore_target,omitempty"`
	// LunarActive preserves the ESP32's explicitly active Lunar task state,
	// independently of the automatic configuration and stop override.
	LunarActive  bool       `json:"lunar_active"`
	LunarStopped bool       `json:"lunar_stopped"`
	TimedMode    *TimedMode `json:"timed_mode,omitempty"`
}

type LampSnapshot struct {
	Model      DeviceModel `json:"device"`
	Name       string      `json:"name"`
	AutoMode   bool        `json:"auto_mode"`
	Manual     Channels    `json:"manual"`
	Schedule   Schedule    `json:"schedule"`
	ObservedAt time.Time   `json:"observed_at"`
}

type OutputSnapshot struct {
	Desired            Channels   `json:"desired"`
	DesiredAt          time.Time  `json:"desired_at"`
	LastAcknowledged   *Channels  `json:"last_acknowledged,omitempty"`
	LastAcknowledgedAt *time.Time `json:"last_acknowledged_at,omitempty"`
	LastAttempted      *Channels  `json:"last_attempted,omitempty"`
	LastAttemptAt      *time.Time `json:"last_attempt_at,omitempty"`
	Unknown            bool       `json:"unknown"`
	LastError          string     `json:"last_error,omitempty"`
}

type Snapshot struct {
	SchemaVersion uint32      `json:"schema_version"`
	NativeRamp    *NativeRamp `json:"native_ramp,omitempty"`
	// ScheduleKnown is false when a fresh installation has not yet read or
	// received a complete schedule. Such a snapshot must never drive output.
	ScheduleKnown  bool                       `json:"schedule_known,omitempty"`
	ManualChannels Channels                   `json:"manual_channels"`
	Config         ControllerConfig           `json:"config"`
	Runtime        RuntimeState               `json:"runtime"`
	Profiles       map[string]json.RawMessage `json:"profiles,omitempty"`
}

// Validate checks the typed configuration, runtime and manual-channel fields
// before a snapshot is persisted or made active. Profiles remain opaque here.
func (s Snapshot) Validate() error {
	if s.NativeRamp != nil {
		if err := s.ValidateNativeRamp(); err != nil {
			return err
		}
	}
	if err := s.Config.Validate(); err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if err := s.ManualChannels.ValidateForModel(s.Config.Model); err != nil {
		return fmt.Errorf("manual channels: %w", err)
	}
	if err := s.Runtime.ValidateForModel(s.Config.Model); err != nil {
		return err
	}
	if s.Runtime.NativeRestorePending {
		target := s.Runtime.NativeRestoreTarget
		if s.Config.OutputPolicy.Effective() != OutputNative || !s.ScheduleKnown || target == nil ||
			target.Model != s.Config.Model || target.Schedule != s.Config.BaseSchedule {
			return errors.New("pending native restoration requires the original model and schedule to remain unchanged")
		}
	}
	return nil
}

var (
	ErrInvalidModel               = errors.New("unsupported device model")
	ErrInvalidChannels            = errors.New("channel value must be between 0 and 100")
	ErrUnsupportedChannelForModel = errors.New("channel is not available on device model")
	ErrInvalidSchedule            = errors.New("schedule must contain 24 strictly ordered points in the day")
)

func (m DeviceModel) Validate() error {
	if m != ModelMini && m != ModelPro {
		return fmt.Errorf("%w: %q", ErrInvalidModel, m)
	}
	return nil
}

func (c Channels) Validate() error {
	for i, value := range c {
		if value > 100 {
			return fmt.Errorf("%w: channel %d is %d", ErrInvalidChannels, i, value)
		}
	}
	return nil
}

// ValidateForModel checks both the supported value range and the physical
// channel layout. Values for channels that do not exist on a Mini are rejected
// instead of being silently dropped or reinterpreted.
func (c Channels) ValidateForModel(model DeviceModel) error {
	if err := model.Validate(); err != nil {
		return err
	}
	if err := c.Validate(); err != nil {
		return err
	}
	if model == ModelMini {
		for i, value := range c[3:] {
			if value != 0 {
				return fmt.Errorf("%w: Mini channel %d (index %d) must be zero", ErrUnsupportedChannelForModel, i+4, i+3)
			}
		}
	}
	return nil
}

func (s Schedule) Validate() error {
	previous := -1
	for i, row := range s {
		minute := int(row.MinuteOfDay)
		if minute >= MinutesPerDay || minute <= previous {
			return fmt.Errorf("%w: row %d has minute %d", ErrInvalidSchedule, i, minute)
		}
		if err := row.Channels.Validate(); err != nil {
			return fmt.Errorf("schedule row %d: %w", i, err)
		}
		previous = minute
	}
	return nil
}

// ValidateForModel applies channel-layout rules to every schedule row.
func (s Schedule) ValidateForModel(model DeviceModel) error {
	if err := model.Validate(); err != nil {
		return err
	}
	if err := s.Validate(); err != nil {
		return err
	}
	for i, row := range s {
		if err := row.Channels.ValidateForModel(model); err != nil {
			return fmt.Errorf("schedule row %d: %w", i, err)
		}
	}
	return nil
}

// ValidateForModel checks persisted manual output against the selected lamp.
func (r RuntimeState) ValidateForModel(model DeviceModel) error {
	if err := model.Validate(); err != nil {
		return err
	}
	if r.ManualOutput != nil {
		if err := r.ManualOutput.ValidateForModel(model); err != nil {
			return fmt.Errorf("manual output: %w", err)
		}
	}
	if r.NativeRestorePending && r.NativeRestoreTarget == nil {
		return errors.New("native restoration cannot be pending without a saved target")
	}
	if target := r.NativeRestoreTarget; target != nil {
		if target.Model != model {
			return errors.New("native restoration target model differs from configured model")
		}
		if err := target.Schedule.ValidateForModel(target.Model); err != nil {
			return fmt.Errorf("native restoration schedule: %w", err)
		}
		if err := target.Manual.ValidateForModel(target.Model); err != nil {
			return fmt.Errorf("native restoration manual channels: %w", err)
		}
	}
	return nil
}

func (c ControllerConfig) RampMinutes() int {
	if c.RampIntervalMinutes == 0 {
		return 2
	}
	return c.RampIntervalMinutes
}

func (c ControllerConfig) Validate() error {
	switch c.RampMinutes() {
	case 2, 5, 10, 15:
	default:
		return fmt.Errorf("Smooth Ramp interval must be 2, 5, 10 or 15 minutes")
	}
	switch c.OutputPolicy {
	case "", OutputNative, OutputManaged:
	default:
		return fmt.Errorf("unsupported output policy %q", c.OutputPolicy)
	}
	if err := c.Model.Validate(); err != nil {
		return err
	}
	if err := c.BaseSchedule.ValidateForModel(c.Model); err != nil {
		return err
	}
	if c.MasterBrightness > MaxMasterBrightness {
		return fmt.Errorf("master brightness must be between 0 and %d", MaxMasterBrightness)
	}
	if err := c.ChannelLimits.Validate(); err != nil {
		return fmt.Errorf("channel limits: %w", err)
	}
	if c.Timezone == "" {
		return fmt.Errorf("timezone is required")
	}
	if _, err := time.LoadLocation(c.Timezone); err != nil {
		return fmt.Errorf("invalid timezone %q: %w", c.Timezone, err)
	}
	if c.ScheduleShiftMinutes < -720 || c.ScheduleShiftMinutes > 720 {
		return fmt.Errorf("schedule shift must be between -720 and 720 minutes")
	}
	if c.Lunar.DarkMinutes > MinutesPerDay {
		return fmt.Errorf("lunar darkness cannot exceed a day")
	}
	if c.Lunar.Astronomical {
		if c.Lunar.TrackMoonrise || c.Lunar.Start == c.Lunar.End {
			return fmt.Errorf("astronomical Lunar needs a distinct night window and tracking off")
		}
		for _, v := range []string{c.Lunar.Start, c.Lunar.End, c.Lunar.DarkStart} {
			if parsed, err := time.Parse("15:04", v); err != nil || parsed.Format("15:04") != v {
				return fmt.Errorf("astronomical Lunar requires HH:MM times")
			}
		}
	}
	if c.Lunar.MaxIntensity > MaxBrightness || c.Lunar.DayThreshold > MaxBrightness {
		return fmt.Errorf("lunar settings are outside supported ranges")
	}
	if c.Siesta.DurationMins > 720 || c.Siesta.Intensity > MaxBrightness {
		return fmt.Errorf("siesta settings are outside supported ranges")
	}
	if c.Acclimation.StartPercent > MaxBrightness || c.Acclimation.DurationDays > 180 {
		return fmt.Errorf("acclimation settings are outside supported ranges")
	}
	if _, err := c.Reef.Resolve(); err != nil {
		return err
	}
	if c.Daylight.LimitMinutes < 0 || c.Daylight.LimitMinutes > MinutesPerDay || c.Daylight.Enabled && (c.Seasonal.Enabled || c.Reef == (ReefSettings{})) {
		return errors.New("invalid daylight limit, missing reef or conflicting seasonal shift")
	}
	if c.Seasonal.MaxShiftMinutes > 180 {
		return fmt.Errorf("seasonal shift must be between 0 and 180 minutes")
	}
	if c.TimedModes.FeedDurationMinutes > 60 || c.TimedModes.FeedIntensity > MaxBrightness ||
		c.TimedModes.MaintenanceDurationMinutes > 180 || c.TimedModes.MaintenanceIntensity > MaxBrightness {
		return fmt.Errorf("timed mode settings are outside supported ranges")
	}
	return nil
}
