// Package testsupport contains deterministic fakes for controller component
// tests. It deliberately lives outside production packages.
package testsupport

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

type Clock struct{ Instant time.Time }

func (c Clock) Now() time.Time { return c.Instant }

type Store struct {
	mu      sync.Mutex
	Value   domain.Snapshot
	LoadErr error
	SaveErr error
	Saves   int
}

func (s *Store) Load(context.Context) (domain.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.Value, s.LoadErr
}

func (s *Store) Save(_ context.Context, value domain.Snapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Saves++
	if s.SaveErr != nil {
		return s.SaveErr
	}
	s.Value = value
	return nil
}

type Call struct {
	Name     string
	Channels domain.Channels
	Mode     contracts.LampMode
	At       time.Time
}

// RecordingLamp implements the approved transport contract. Errors are
// selectable by operation name (read, manual, preview, mode, clock, schedule).
type RecordingLamp struct {
	mu          sync.Mutex
	Calls       []Call
	Errors      map[string]error
	State       domain.LampSnapshot
	StatusValue contracts.TransportStatus
}

// StaticHealthProvider returns caller-supplied in-memory health snapshots.
// It has no transport dependency, so offline API tests can verify that handler
// reads remain separate from lamp connectivity.
type StaticHealthProvider struct {
	mu     sync.RWMutex
	Live   contracts.LivenessResponse
	Ready  contracts.ReadinessResponse
	Status contracts.ControllerStatus
}

func (p *StaticHealthProvider) Liveness() contracts.LivenessResponse {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.Live
}

func (p *StaticHealthProvider) Readiness() contracts.ReadinessResponse {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.Ready
}

func (p *StaticHealthProvider) ControllerStatus() contracts.ControllerStatus {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.Status
}

func (p *StaticHealthProvider) Set(live contracts.LivenessResponse, ready contracts.ReadinessResponse, status contracts.ControllerStatus) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Live, p.Ready, p.Status = live, ready, status
}

func (l *RecordingLamp) record(call Call) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.Calls = append(l.Calls, call)
	if err := l.Errors[call.Name]; err != nil {
		return err
	}
	return nil
}

func (l *RecordingLamp) ReadState(context.Context) (domain.LampSnapshot, error) {
	err := l.record(Call{Name: "read"})
	return l.State, err
}

func (l *RecordingLamp) SetManual(_ context.Context, ch domain.Channels) error {
	return l.record(Call{Name: "manual", Channels: ch})
}

func (l *RecordingLamp) Preview(_ context.Context, ch domain.Channels) error {
	return l.record(Call{Name: "preview", Channels: ch})
}

func (l *RecordingLamp) SetMode(_ context.Context, mode contracts.LampMode) error {
	return l.record(Call{Name: "mode", Mode: mode})
}

func (l *RecordingLamp) SyncClock(_ context.Context, at time.Time) error {
	return l.record(Call{Name: "clock", At: at})
}

func (l *RecordingLamp) PushSchedule(_ context.Context, _ domain.Schedule, ch domain.Channels, mode contracts.LampMode, at time.Time) error {
	return l.record(Call{Name: "schedule", Channels: ch, Mode: mode, At: at})
}

func (l *RecordingLamp) Status() contracts.TransportStatus { return l.StatusValue }

func (l *RecordingLamp) Recorded() []Call {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Call(nil), l.Calls...)
}

var ErrInjected = errors.New("injected test failure")
