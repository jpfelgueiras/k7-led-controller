// Package app composes the platform-neutral controller components into the
// long-running Linux application.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/api"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/automation"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/config"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

type Clock struct{}

func (Clock) Now() time.Time { return time.Now() }

type Assets struct {
	UI        fs.FS
	Presets   []byte
	Community []byte
}

type Options struct {
	Lamp    contracts.Lamp
	Engine  contracts.AutomationEngine
	Store   contracts.Store
	Clock   contracts.Clock
	Version string
	Assets  Assets
	Logger  *slog.Logger
}

type queuedOutput struct {
	generation uint64
	channels   domain.Channels
	command    string
}

type Application struct {
	cfg       config.Config
	lamp      contracts.Lamp
	engine    contracts.AutomationEngine
	store     contracts.Store
	clock     contracts.Clock
	assets    Assets
	version   string
	log       *slog.Logger
	startedAt time.Time

	mutationMu   sync.Mutex
	mu           sync.RWMutex
	snapshot     domain.Snapshot
	firstRun     bool
	lampName     string
	lastReadAt   time.Time
	lastPushedAt time.Time
	lastWarnings []string

	statusMu         sync.RWMutex
	lampStatus       contracts.TransportStatus
	automationStatus contracts.AutomationStatus
	output           domain.OutputSnapshot
	ready            contracts.ReadinessResponse
	live             bool
	shuttingDown     bool

	ctx        context.Context
	cancel     context.CancelFunc
	done       chan struct{}
	started    bool
	generation uint64
	commands   chan queuedOutput
}

func New(ctx context.Context, cfg config.Config, options Options) (*Application, error) {
	if options.Lamp == nil || options.Store == nil {
		return nil, fmt.Errorf("lamp transport and persistent store are required")
	}
	if options.Engine == nil {
		options.Engine = automation.New()
	}
	if options.Clock == nil {
		options.Clock = Clock{}
	}
	if options.Logger == nil {
		options.Logger = slog.Default()
	}
	if options.Version == "" {
		options.Version = "dev"
	}
	if err := cfg.PrepareDataDir(); err != nil {
		return nil, err
	}

	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return nil, fmt.Errorf("load controller timezone: %w", err)
	}
	now := options.Clock.Now().In(loc)
	snapshot, loadErr := options.Store.Load(ctx)
	firstRun := false
	persistNormalizedSnapshot := false
	switch {
	case loadErr == nil:
		// TZ is process configuration, not a value a stale snapshot may
		// silently override. Apply the validated runtime timezone on restart.
		if snapshot.Config.Timezone != cfg.Timezone {
			snapshot.Config.Timezone = cfg.Timezone
			persistNormalizedSnapshot = true
		}
		if snapshot.Runtime.TimedMode != nil && !snapshot.Runtime.TimedMode.ExpiresAt.After(now) {
			snapshot.Runtime.TimedMode = nil
			persistNormalizedSnapshot = true
		}
	case errors.Is(loadErr, fs.ErrNotExist):
		snapshot = defaultSnapshot(cfg.Timezone)
		firstRun = true
	default:
		return nil, fmt.Errorf("load persistent controller state: %w", loadErr)
	}
	if err := snapshot.Config.Validate(); err != nil {
		return nil, fmt.Errorf("validate loaded controller state: %w", err)
	}
	if persistNormalizedSnapshot {
		if err := options.Store.Save(ctx, snapshot); err != nil {
			return nil, fmt.Errorf("persist normalized startup recovery: %w", err)
		}
	}

	appCtx, cancel := context.WithCancel(context.Background())
	a := &Application{
		cfg: cfg, lamp: options.Lamp, engine: options.Engine, store: options.Store,
		clock: options.Clock, assets: options.Assets, version: options.Version, log: options.Logger,
		startedAt: options.Clock.Now(), snapshot: snapshot, firstRun: firstRun,
		lampStatus: contracts.TransportStatus{Connection: contracts.ConnectionUnknown},
		output:     domain.OutputSnapshot{Desired: domain.Channels{}, DesiredAt: options.Clock.Now(), Unknown: true},
		ready:      contracts.ReadinessResponse{Status: "not_ready", Checks: contracts.ReadinessChecks{Configuration: "ready", Persistence: "starting", Automation: "starting"}},
		ctx:        appCtx, cancel: cancel, done: make(chan struct{}), commands: make(chan queuedOutput, 1),
	}
	_ = ctx // The application lifecycle is owned by Start/Stop, not its constructor caller.
	return a, nil
}

func defaultSnapshot(timezone string) domain.Snapshot {
	var schedule domain.Schedule
	var limits domain.Channels
	var visible [domain.ChannelCount]bool
	for i := 0; i < domain.ScheduleRows; i++ {
		schedule[i].MinuteOfDay = uint16(i * 60)
	}
	for i := range limits {
		limits[i] = 100
		visible[i] = true
	}
	return domain.Snapshot{
		SchemaVersion: 1,
		ScheduleKnown: false,
		Config: domain.ControllerConfig{
			Model: domain.ModelMini, BaseSchedule: schedule, MasterBrightness: 100,
			ChannelLimits: limits, ChannelVisibility: visible, Timezone: timezone,
			Lunar:       domain.LunarSettings{Start: "18:30", End: "06:30", ClampStart: "18:00", ClampEnd: "08:00", MaxIntensity: 15, DayThreshold: 2},
			Siesta:      domain.SiestaSettings{Start: "13:00", DurationMins: 90, Intensity: 25},
			Acclimation: domain.AcclimationSettings{StartPercent: 70, DurationDays: 21},
			Seasonal:    domain.SeasonalSettings{MaxShiftMinutes: 60},
			TimedModes:  domain.TimedModeSettings{FeedDurationMinutes: 15, FeedIntensity: 80, MaintenanceDurationMinutes: 30, MaintenanceIntensity: 70},
		},
	}
}

func (a *Application) Start() error {
	a.mu.Lock()
	if a.started {
		a.mu.Unlock()
		return fmt.Errorf("application already started")
	}
	a.started = true
	a.mu.Unlock()

	if a.firstRun == false {
		a.statusMu.Lock()
		a.ready.Checks.Persistence = "ready"
		a.statusMu.Unlock()
	}
	a.statusMu.Lock()
	a.live = true
	a.automationStatus = contracts.AutomationStatus{Running: true, CurrentMode: "starting"}
	a.ready.Checks.Persistence = "ready"
	a.ready.Checks.Automation = "ready"
	a.ready.Status = "ready"
	a.statusMu.Unlock()
	go a.run()
	a.log.Info("controller application started", "version", a.version, "lamp_host", a.cfg.LampHost)
	return nil
}

func (a *Application) BeginShutdown() {
	a.statusMu.Lock()
	a.shuttingDown = true
	a.ready.Status = "not_ready"
	a.ready.Checks.Automation = "starting"
	a.statusMu.Unlock()
	a.cancel()
}

func (a *Application) Stop(ctx context.Context) error {
	a.BeginShutdown()
	a.mu.RLock()
	started := a.started
	a.mu.RUnlock()
	if !started {
		return nil
	}
	select {
	case <-a.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (a *Application) Handler() http.Handler {
	return api.New(api.Options{Services: a, Health: a, Version: a.version, Assets: a.assets.UI})
}

func (a *Application) Liveness() contracts.LivenessResponse {
	a.statusMu.RLock()
	defer a.statusMu.RUnlock()
	status := "not_live"
	if a.live && !a.shuttingDown {
		status = "live"
	}
	return contracts.LivenessResponse{Status: status, Version: a.version, UptimeSeconds: int64(a.clock.Now().Sub(a.startedAt).Seconds())}
}

func (a *Application) Readiness() contracts.ReadinessResponse {
	a.statusMu.RLock()
	defer a.statusMu.RUnlock()
	return a.ready
}

func (a *Application) ControllerStatus() contracts.ControllerStatus {
	a.statusMu.RLock()
	defer a.statusMu.RUnlock()
	return contracts.ControllerStatus{Version: a.version, Uptime: a.clock.Now().Sub(a.startedAt), Lamp: a.lampStatus, Automation: a.automationStatus, Output: a.output}
}

func (a *Application) run() {
	defer close(a.done)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	nextProbe := time.Time{}
	backoff := time.Second
	nextEval := time.Time{}
	forceOutput := false
	for {
		select {
		case <-a.ctx.Done():
			a.statusMu.Lock()
			a.live = false
			a.automationStatus.Running = false
			a.statusMu.Unlock()
			return
		case queued := <-a.commands:
			if queued.generation == a.currentGeneration() && a.scheduleIsKnown() && a.transportConnected() {
				if err := a.sendOutput(a.ctx, queued.channels, queued.command); err != nil {
					nextEval = a.clock.Now().Add(5 * time.Second)
				} else {
					nextEval = time.Time{}
				}
			}
		case <-ticker.C:
			now := a.clock.Now()
			if err := a.expireTimedMode(now); err != nil {
				a.log.Error("could not persist timed-mode expiry", "error", err)
				a.setPersistenceFailure(err)
			}
			if !nextProbe.After(now) {
				probeCtx, cancel := context.WithTimeout(a.ctx, 12*time.Second)
				state, err := a.lamp.ReadState(probeCtx)
				cancel()
				if err == nil {
					if applyErr := a.onLampRead(state); applyErr != nil {
						a.log.Error("could not persist lamp state", "error", applyErr)
						a.setPersistenceFailure(applyErr)
						nextProbe = now.Add(backoff)
						backoff = min(backoff*2, time.Minute)
					} else {
						backoff = time.Second
						nextProbe = now.Add(time.Minute)
						forceOutput = true
						// A connection recovery must reconcile immediately even when
						// the next ordinary automation boundary is far in the future.
						nextEval = time.Time{}
					}
				} else {
					a.recordLampError(err)
					nextProbe = now.Add(backoff)
					backoff = min(backoff*2, time.Minute)
				}
			}
			if !nextEval.After(now) {
				result, err := a.evaluate(now)
				if err != nil {
					a.statusMu.Lock()
					a.automationStatus.LastError = err.Error()
					a.statusMu.Unlock()
					a.log.Error("automation evaluation failed", "error", err)
				} else {
					nextEval = result.NextEvaluationAt
					a.setEvaluation(result, now)
					needsSend := forceOutput || !a.outputKnownMatches(result.Desired)
					if needsSend {
						if a.scheduleIsKnown() && a.transportConnected() {
							if err := a.sendOutput(a.ctx, result.Desired, result.Source); err != nil {
								nextEval = now.Add(5 * time.Second)
								forceOutput = true
							} else {
								forceOutput = false
							}
						}
					} else {
						forceOutput = false
					}
				}
			}
		}
	}
}

func (a *Application) evaluate(at time.Time) (contracts.AutomationResult, error) {
	a.mu.RLock()
	snapshot := a.snapshot
	a.mu.RUnlock()
	runtime := snapshot.Runtime
	// The ESP32 Lunar scheduler can run in Manual mode. Probe the automatic
	// schedule path for its configured window/schedule gate, then preserve that
	// scheduler-derived active flag in the explicit Manual runtime state.
	if runtime.ManualOutput != nil && !runtime.LunarStopped && snapshot.Config.Lunar.Enabled {
		probe := runtime
		probe.ManualOutput = nil
		probeResult, err := a.engine.Evaluate(contracts.AutomationInput{Config: snapshot.Config, Runtime: probe, At: at, Zone: snapshot.Config.Timezone})
		if err == nil && probeResult.Source == "lunar" {
			runtime.LunarActive = true
		}
	}
	return a.engine.Evaluate(contracts.AutomationInput{Config: snapshot.Config, Runtime: runtime, At: at, Zone: snapshot.Config.Timezone})
}

func (a *Application) setEvaluation(result contracts.AutomationResult, at time.Time) {
	next, evaluated := result.NextEvaluationAt, at
	a.statusMu.Lock()
	a.automationStatus = contracts.AutomationStatus{Running: true, CurrentMode: result.Source, NextEvaluationAt: &next, LastEvaluatedAt: &evaluated, LastError: ""}
	a.output.Desired = result.Desired
	a.output.DesiredAt = at
	a.output.Unknown = true
	a.statusMu.Unlock()
	a.mu.Lock()
	a.lastWarnings = append([]string(nil), result.Warnings...)
	a.mu.Unlock()
}

func (a *Application) outputKnownMatches(channels domain.Channels) bool {
	a.statusMu.RLock()
	defer a.statusMu.RUnlock()
	return a.output.LastAttempted != nil && *a.output.LastAttempted == channels &&
		a.output.LastError == "" && a.lampStatus.Connection == contracts.ConnectionConnected
}

func (a *Application) scheduleIsKnown() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.snapshot.ScheduleKnown
}

func (a *Application) expireTimedMode(at time.Time) error {
	a.mu.RLock()
	active := a.snapshot.Runtime.TimedMode
	a.mu.RUnlock()
	if active == nil || active.ExpiresAt.After(at) {
		return nil
	}
	return a.saveSnapshot(a.ctx, func(snapshot *domain.Snapshot) error {
		if snapshot.Runtime.TimedMode != nil && !snapshot.Runtime.TimedMode.ExpiresAt.After(at) {
			snapshot.Runtime.TimedMode = nil
		}
		return nil
	})
}
func (a *Application) currentGeneration() uint64 {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.generation
}
func (a *Application) transportConnected() bool {
	a.statusMu.RLock()
	defer a.statusMu.RUnlock()
	return a.lampStatus.Connection == contracts.ConnectionConnected
}

func (a *Application) sendOutput(ctx context.Context, channels domain.Channels, source string) error {
	if err := channels.Validate(); err != nil {
		a.setOutputError(err)
		return err
	}
	now := a.clock.Now()
	a.statusMu.Lock()
	attempted := channels
	attemptedAt := now
	a.output.LastAttempted = &attempted
	a.output.LastAttemptAt = &attemptedAt
	a.output.Unknown = true
	a.statusMu.Unlock()
	err := a.lamp.SetManual(ctx, channels)
	status := a.lamp.Status()
	a.statusMu.Lock()
	a.lampStatus = status
	a.lampStatus.Acknowledgements = false
	if err != nil {
		a.output.LastError = err.Error()
		a.lampStatus.LastError = err.Error()
	} else {
		a.output.LastError = ""
	}
	a.output.Unknown = true
	a.statusMu.Unlock()
	if err != nil {
		a.log.Warn("lamp output operation failed", "source", source, "error", err)
	}
	return err
}

func (a *Application) setOutputError(err error) {
	a.statusMu.Lock()
	a.output.LastError = err.Error()
	a.statusMu.Unlock()
}

func (a *Application) recordLampError(err error) {
	status := a.lamp.Status()
	if errors.Is(err, contracts.ErrIncompleteSchedule) {
		// A bounded but incomplete response proves the lamp replied over TCP;
		// it does not provide a usable schedule or output acknowledgement.
		status.Connection = contracts.ConnectionConnected
	} else {
		status.Connection = contracts.ConnectionDisconnected
	}
	status.Acknowledgements = false
	status.LastError = err.Error()
	a.statusMu.Lock()
	a.lampStatus = status
	a.statusMu.Unlock()
	if !errors.Is(err, contracts.ErrIncompleteSchedule) {
		a.log.Warn("lamp connection unavailable", "error", err)
	}
}

func (a *Application) setPersistenceFailure(err error) {
	a.statusMu.Lock()
	a.ready.Checks.Persistence = "failed"
	a.ready.Status = "not_ready"
	a.statusMu.Unlock()
	a.statusMu.Lock()
	a.automationStatus.LastError = "persistence: " + err.Error()
	a.statusMu.Unlock()
}

func (a *Application) onLampRead(state domain.LampSnapshot) error {
	a.mutationMu.Lock()
	defer a.mutationMu.Unlock()
	wasConnected := a.transportConnected()
	status := a.lamp.Status()
	status.Connection = contracts.ConnectionConnected
	status.Acknowledgements = false
	a.statusMu.Lock()
	a.lampStatus = status
	a.statusMu.Unlock()
	a.mu.Lock()
	scheduleKnown := a.snapshot.ScheduleKnown
	if !scheduleKnown {
		next := a.snapshot
		next.Config.Model = state.Model
		next.Config.BaseSchedule = state.Schedule
		next.ManualChannels = state.Manual
		next.ScheduleKnown = true
		if state.AutoMode {
			next.Runtime.ManualOutput = nil
		} else {
			manual := state.Manual
			next.Runtime.ManualOutput = &manual
		}
		a.mu.Unlock()
		if err := a.store.Save(a.ctx, next); err != nil {
			return err
		}
		a.mu.Lock()
		a.snapshot = next
		a.firstRun = false
		a.generation++
	}
	a.lampName = state.Name
	a.lastReadAt = state.ObservedAt
	a.mu.Unlock()
	if !wasConnected {
		a.log.Info("lamp connection restored", "name", state.Name)
	}
	return nil
}

func (a *Application) saveSnapshot(ctx context.Context, mutate func(*domain.Snapshot) error) error {
	a.mutationMu.Lock()
	defer a.mutationMu.Unlock()
	a.mu.RLock()
	next := a.snapshot
	a.mu.RUnlock()
	if err := mutate(&next); err != nil {
		return err
	}
	if err := next.Config.Validate(); err != nil {
		return fmt.Errorf("invalid controller update: %w", err)
	}
	if err := a.store.Save(ctx, next); err != nil {
		return err
	}
	a.mu.Lock()
	a.snapshot = next
	a.generation++
	a.mu.Unlock()
	return nil
}

func (a *Application) queue(channels domain.Channels, command string) {
	item := queuedOutput{generation: a.currentGeneration(), channels: channels, command: command}
	select {
	case a.commands <- item:
	default:
		select {
		case <-a.commands:
		default:
		}
		select {
		case a.commands <- item:
		default:
		}
	}
}

func (a *Application) schedulePush() {
	result, err := a.evaluate(a.clock.Now())
	if err != nil {
		a.statusMu.Lock()
		a.automationStatus.LastError = err.Error()
		a.statusMu.Unlock()
		return
	}
	a.setEvaluation(result, a.clock.Now())
	if a.transportConnected() && a.scheduleIsKnown() {
		a.queue(result.Desired, result.Source)
	}
}

// JSON helpers used by endpoint services.
func decodeObject(raw map[string]json.RawMessage, key string, dst any) error {
	b, ok := raw[key]
	if !ok {
		return fmt.Errorf("missing %s", key)
	}
	if err := json.Unmarshal(b, dst); err != nil {
		return fmt.Errorf("invalid %s: %w", key, err)
	}
	return nil
}
