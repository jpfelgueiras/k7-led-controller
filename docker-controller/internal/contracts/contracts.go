// Package contracts contains the stable boundaries shared by controller
// components. Implementations belong in their owning packages.
package contracts

import (
	"context"
	"errors"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

// ErrIncompleteSchedule marks a valid, bounded lamp state response that
// advertises fewer than the 24 rows required by domain.Schedule. Callers must
// preserve persisted schedule data when this error is returned.
var ErrIncompleteSchedule = errors.New("lamp returned an incomplete schedule")

type LampMode string

const (
	LampAuto   LampMode = "auto"
	LampManual LampMode = "manual"
)

type ConnectionState string

const (
	ConnectionUnknown      ConnectionState = "unknown"
	ConnectionDisconnected ConnectionState = "disconnected"
	ConnectionConnected    ConnectionState = "connected"
)

type TransportStatus struct {
	Connection       ConnectionState `json:"connection"`
	LastExchangeAt   *time.Time      `json:"last_exchange_at,omitempty"`
	LastAttemptAt    *time.Time      `json:"last_attempt_at,omitempty"`
	LastCommand      string          `json:"last_command,omitempty"`
	LastError        string          `json:"last_error,omitempty"`
	Acknowledgements bool            `json:"acknowledgements_verified"`
}

type AutomationInput struct {
	Config  domain.ControllerConfig `json:"config"`
	Runtime domain.RuntimeState     `json:"runtime"`
	At      time.Time               `json:"at"`
	Zone    string                  `json:"timezone"`
	Clock   ClockStatus             `json:"clock"`
}

type AutomationResult struct {
	EffectiveSchedule domain.Schedule `json:"effective_schedule"`
	Desired           domain.Channels `json:"desired"`
	Source            string          `json:"source"`
	Warnings          []string        `json:"warnings,omitempty"`
	NextEvaluationAt  time.Time       `json:"next_evaluation_at"`
}

type AutomationStatus struct {
	Running          bool       `json:"running"`
	CurrentMode      string     `json:"current_mode"`
	NextEvaluationAt *time.Time `json:"next_evaluation_at,omitempty"`
	LastEvaluatedAt  *time.Time `json:"last_evaluated_at,omitempty"`
	LastError        string     `json:"last_error,omitempty"`
}

type ClockValidity string

const (
	ClockUnknown ClockValidity = "unknown"
	ClockValid   ClockValidity = "valid"
	ClockInvalid ClockValidity = "invalid"
)

// ClockStatus reports whether time-dependent automation may calculate output.
// Only ClockValid permits time-dependent output; unknown and invalid states
// withhold new output. Neither state implies replacement or lamp-off output.
type ClockStatus struct {
	Validity      ClockValidity `json:"validity"`
	Fault         string        `json:"fault,omitempty"`
	LastValidated *time.Time    `json:"last_validated_at,omitempty"`
}

type ModelStatus struct {
	Configured             domain.DeviceModel `json:"configured"`
	Detected               domain.DeviceModel `json:"detected,omitempty"`
	Mismatch               bool               `json:"mismatch"`
	ReconciliationRequired bool               `json:"reconciliation_required"`
}

type SecurityMode string

const (
	SecurityStandalone          SecurityMode = "standalone"
	SecurityTrustedProxy        SecurityMode = "trusted-proxy"
	SecurityInsecureDevelopment SecurityMode = "insecure-development"
)

type SecurityStatus struct {
	Mode                  SecurityMode `json:"mode"`
	AuthenticationEnabled bool         `json:"authentication_enabled"`
	TLSActive             bool         `json:"tls_active"`
	Warning               string       `json:"warning,omitempty"`
}

// SecuritySnapshot contains only protected verifier/key material, never a
// plaintext password. PasswordHash uses a self-describing salted hash format.
type SecuritySnapshot struct {
	SchemaVersion uint32    `json:"schema_version"`
	PasswordHash  string    `json:"password_hash"`
	SessionKey    []byte    `json:"session_key"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type TimedModeState string

const (
	TimedModeInactive  TimedModeState = "inactive"
	TimedModeActive    TimedModeState = "active"
	TimedModeSuspended TimedModeState = "suspended"
)

type TimedModeStatus struct {
	State     TimedModeState       `json:"state"`
	Kind      domain.TimedModeKind `json:"kind,omitempty"`
	StartedAt *time.Time           `json:"started_at,omitempty"`
	ExpiresAt *time.Time           `json:"expires_at,omitempty"`
	Fault     string               `json:"fault,omitempty"`
}

// PreviewRequest and PreviewLease define the application-level preview
// boundary. The lease is transient and must never overwrite persisted schedule.
const (
	DefaultPreviewDuration = 10 * time.Second
	MaxPreviewDuration     = 30 * time.Second
)

type PreviewRequest struct {
	Channels domain.Channels `json:"channels"`
	// DurationMS is optional. Zero selects DefaultPreviewDuration; values above
	// MaxPreviewDuration are rejected.
	DurationMS uint32 `json:"duration_ms,omitempty"`
}

type PreviewLease struct {
	Generation uint64    `json:"generation"`
	ExpiresAt  time.Time `json:"expires_at"`
}

// Lamp is implemented by the serialized TCP transport. Write methods report
// transport operation errors only; they do not imply lamp acknowledgement.
type Lamp interface {
	ReadState(context.Context) (domain.LampSnapshot, error)
	SetManual(context.Context, domain.Channels) error
	Preview(context.Context, domain.Channels) error
	SetMode(context.Context, LampMode) error
	SyncClock(context.Context, time.Time) error
	PushSchedule(context.Context, domain.Schedule, domain.Channels, LampMode, time.Time) error
	Status() TransportStatus
}

type AutomationEngine interface {
	Evaluate(AutomationInput) (AutomationResult, error)
}

type Store interface {
	Load(context.Context) (domain.Snapshot, error)
	Save(context.Context, domain.Snapshot) error
}

// AuthStateStore persists credential verifier and session-signing state using
// the same atomicity, permissions, migration and integrity guarantees as the
// controller snapshot. Implementations must never accept or persist passwords.
type AuthStateStore interface {
	LoadAuthState(context.Context) (SecuritySnapshot, error)
	SaveAuthState(context.Context, SecuritySnapshot) error
}

// Clock is injected into runtime components and tests. Pure calculations take
// an explicit instant rather than reading a clock themselves.
type Clock interface {
	Now() time.Time
}

// ClockStatusProvider supplements wall time with an explicit trust decision.
// A timestamp alone cannot establish that time-dependent output is safe.
type ClockStatusProvider interface {
	Clock
	Status() ClockStatus
}

type OperationStatus struct {
	Policy             domain.OutputPolicy `json:"policy"`
	IntendedMode       LampMode            `json:"intended_mode"`
	PhysicalMode       LampMode            `json:"physical_mode,omitempty"`
	PhysicalObservedAt *time.Time          `json:"physical_observed_at,omitempty"`
	Synchronization    string              `json:"configuration_sync"`
	Fallback           string              `json:"autonomous_fallback"`
	Restoration        string              `json:"restoration"`
	Override           string              `json:"override,omitempty"`
	Remaining          *int                `json:"remaining_seconds,omitempty"`
}

type ControllerStatus struct {
	Operation  *OperationStatus      `json:"operation,omitempty"`
	Version    string                `json:"version"`
	Uptime     time.Duration         `json:"uptime"`
	Lamp       TransportStatus       `json:"lamp"`
	Automation AutomationStatus      `json:"automation"`
	Output     domain.OutputSnapshot `json:"output"`
	Clock      *ClockStatus          `json:"clock,omitempty"`
	Model      *ModelStatus          `json:"model,omitempty"`
	Security   *SecurityStatus       `json:"security,omitempty"`
	TimedMode  *TimedModeStatus      `json:"timed_mode,omitempty"`
}

// LivenessResponse describes whether the process can respond to health probes.
// It must never depend on lamp transport connectivity.
type LivenessResponse struct {
	Status        string `json:"status"`
	Version       string `json:"version"`
	UptimeSeconds int64  `json:"uptime_seconds"`
}

type ReadinessChecks struct {
	Configuration string `json:"configuration"`
	Persistence   string `json:"persistence"`
	Automation    string `json:"automation"`
}

// ReadinessResponse reports local prerequisites for serving controller work.
// Lamp connectivity is intentionally reported by ControllerStatus, not used
// as a readiness condition.
type ReadinessResponse struct {
	Status string          `json:"status"`
	Checks ReadinessChecks `json:"checks"`
}

// HealthProvider supplies local runtime snapshots to HTTP handlers. Methods
// must be fast, in-memory reads that do not wait on transport locks or perform
// lamp I/O. Implementations must not hold snapshot locks during network I/O.
type HealthProvider interface {
	Liveness() LivenessResponse
	Readiness() ReadinessResponse
	ControllerStatus() ControllerStatus
}

// Application is the API-facing use-case boundary. Feature-specific methods
// may be added after endpoint schemas are traced from the canonical UI/API.
type Application interface {
	GetConfig(context.Context) (domain.ControllerConfig, error)
	UpdateConfig(context.Context, domain.ControllerConfig) error
	GetSnapshot(context.Context) (domain.Snapshot, error)
	ReadLamp(context.Context) (domain.LampSnapshot, error)
	Preview(context.Context, PreviewRequest) (PreviewLease, error)
	CancelPreview(context.Context, PreviewLease) (bool, error)
	SetManual(context.Context, domain.Channels) error
	PushSchedule(context.Context) error
	GetStatus(context.Context) (ControllerStatus, error)
}
