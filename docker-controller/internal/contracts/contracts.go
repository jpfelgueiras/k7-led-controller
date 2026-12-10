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

// Lamp is implemented by the serialized TCP transport. Write methods report
// transport operation errors only; they do not imply lamp acknowledgement.
type Lamp interface {
	ReadState(context.Context) (domain.LampSnapshot, error)
	SetManual(context.Context, domain.Channels) error
	Preview(context.Context, domain.Channels) error
	SetMode(context.Context, LampMode) error
	SyncClock(context.Context, time.Time) error
	PushSchedule(context.Context, domain.Schedule, domain.Channels, LampMode) error
	Status() TransportStatus
}

type AutomationEngine interface {
	Evaluate(AutomationInput) (AutomationResult, error)
}

type Store interface {
	Load(context.Context) (domain.Snapshot, error)
	Save(context.Context, domain.Snapshot) error
}

// Clock is injected into runtime components and tests. Pure calculations take
// an explicit instant rather than reading a clock themselves.
type Clock interface {
	Now() time.Time
}

type ControllerStatus struct {
	Version    string                `json:"version"`
	Uptime     time.Duration         `json:"uptime"`
	Lamp       TransportStatus       `json:"lamp"`
	Automation AutomationStatus      `json:"automation"`
	Output     domain.OutputSnapshot `json:"output"`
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
	Preview(context.Context, domain.Channels) error
	SetManual(context.Context, domain.Channels) error
	PushSchedule(context.Context) error
	GetStatus(context.Context) (ControllerStatus, error)
}
