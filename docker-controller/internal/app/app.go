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

func (Clock) Status() contracts.ClockStatus {
	return contracts.ClockStatus{Validity: contracts.ClockUnknown, Fault: "trusted host clock validation is not configured"}
}

type Assets struct {
	UI        fs.FS
	Presets   []byte
	Community []byte
}

type Options struct {
	Lamp         contracts.Lamp
	Engine       contracts.AutomationEngine
	Store        contracts.Store
	Clock        contracts.Clock
	ClockStatus  contracts.ClockStatusProvider
	MonotonicNow func() time.Time
	Version      string
	Assets       Assets
	Logger       *slog.Logger
}

type unavailableClockStatus struct{}

func (unavailableClockStatus) Now() time.Time { return time.Now() }

func (unavailableClockStatus) Status() contracts.ClockStatus {
	return contracts.ClockStatus{Validity: contracts.ClockUnknown, Fault: "trusted clock status provider unavailable"}
}

type commandKind uint8

const (
	commandReconcile commandKind = iota
	commandPreview
	commandClockSync
	commandScheduleWrite
)

type queuedOutput struct {
	rampDeadline  time.Time
	generation    uint64
	channels      domain.Channels
	command       string
	kind          commandKind
	lease         uint64
	requestCtx    context.Context
	done          chan error
	scheduleWrite func(context.Context, uint64) error
}

type previewState struct {
	lease    contracts.PreviewLease
	channels domain.Channels
	deadline time.Time
}

var ErrModelMismatch = errors.New("detected lamp model does not match configured model")

type Application struct {
	cfg                 config.Config
	lamp                contracts.Lamp
	engine              contracts.AutomationEngine
	store               contracts.Store
	clock               contracts.Clock
	clockStatusProvider contracts.ClockStatusProvider
	monotonicNow        func() time.Time
	assets              Assets
	version             string
	log                 *slog.Logger
	startedAt           time.Time

	mutationMu     sync.Mutex
	outputPolicyMu sync.Mutex
	mu             sync.RWMutex
	snapshot       domain.Snapshot
	firstRun       bool
	lampName       string
	lastReadAt     time.Time
	physicalState  *domain.LampSnapshot
	physicalStale  bool
	lastPushedAt   time.Time
	lastWarnings   []string

	timedDeadline  time.Time
	timedSuspended bool
	preview        *previewState

	statusMu         sync.RWMutex
	lampStatus       contracts.TransportStatus
	automationStatus contracts.AutomationStatus
	output           domain.OutputSnapshot
	clockStatus      contracts.ClockStatus
	modelStatus      contracts.ModelStatus
	securityStatus   *contracts.SecurityStatus
	ready            contracts.ReadinessResponse
	live             bool
	shuttingDown     bool

	ctx                   context.Context
	cancel                context.CancelFunc
	done                  chan struct{}
	started               bool
	generation            uint64
	commands              chan queuedOutput
	commandsMu            sync.Mutex
	lastAttemptGeneration uint64
	hasAttemptGeneration  bool
	lastObservedWall      time.Time
	lastObservedMono      time.Time
	lastReassertAt        time.Time
	reassertCount         int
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
	if options.ClockStatus == nil {
		if provider, ok := options.Clock.(contracts.ClockStatusProvider); ok {
			options.ClockStatus = provider
		} else {
			options.ClockStatus = unavailableClockStatus{}
		}
	}
	if options.MonotonicNow == nil {
		options.MonotonicNow = time.Now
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
	clockStatus := validatedClockStatus(options.ClockStatus.Status(), now)
	snapshot, loadErr := options.Store.Load(ctx)
	firstRun := false
	persistNormalizedSnapshot := false
	timedSuspended := false
	switch {
	case loadErr == nil:
		// TZ is process configuration, not a value a stale snapshot may
		// silently override. Apply the validated runtime timezone on restart.
		if snapshot.Config.Timezone != cfg.Timezone {
			snapshot.Config.Timezone = cfg.Timezone
			persistNormalizedSnapshot = true
		}
		if snapshot.Runtime.TimedMode != nil {
			if clockStatus.Validity != contracts.ClockValid {
				timedSuspended = true
			} else if !snapshot.Runtime.TimedMode.ExpiresAt.After(now) {
				snapshot.Runtime.TimedMode = nil
				persistNormalizedSnapshot = true
			}
		}
	case errors.Is(loadErr, fs.ErrNotExist):
		snapshot = defaultSnapshot(cfg.Timezone)
		firstRun = true
	default:
		return nil, fmt.Errorf("load persistent controller state: %w", loadErr)
	}
	if err := snapshot.Validate(); err != nil {
		return nil, fmt.Errorf("validate loaded controller state: %w", err)
	}
	if persistNormalizedSnapshot {
		if err := options.Store.Save(ctx, snapshot); err != nil {
			return nil, fmt.Errorf("persist normalized startup recovery: %w", err)
		}
	}

	monoNow := options.MonotonicNow()
	var timedDeadline time.Time
	if snapshot.Runtime.TimedMode != nil && !timedSuspended {
		remaining := snapshot.Runtime.TimedMode.ExpiresAt.Sub(now)
		if remaining > 0 {
			timedDeadline = monoNow.Add(remaining)
		}
	}
	appCtx, cancel := context.WithCancel(context.Background())
	a := &Application{
		cfg: cfg, lamp: options.Lamp, engine: options.Engine, store: options.Store,
		clock: options.Clock, clockStatusProvider: options.ClockStatus, monotonicNow: options.MonotonicNow,
		assets: options.Assets, version: options.Version, log: options.Logger,
		startedAt: options.Clock.Now(), snapshot: snapshot, firstRun: firstRun,
		lampStatus:    contracts.TransportStatus{Connection: contracts.ConnectionUnknown},
		output:        domain.OutputSnapshot{Desired: domain.Channels{}, DesiredAt: options.Clock.Now(), Unknown: true},
		clockStatus:   clockStatus,
		modelStatus:   contracts.ModelStatus{Configured: snapshot.Config.Model},
		timedDeadline: timedDeadline, timedSuspended: timedSuspended,
		ready: contracts.ReadinessResponse{Status: "not_ready", Checks: contracts.ReadinessChecks{Configuration: "ready", Persistence: "starting", Automation: "starting"}},
		ctx:   appCtx, cancel: cancel, done: make(chan struct{}), commands: make(chan queuedOutput, 1),
		lastObservedWall: options.Clock.Now(), lastObservedMono: monoNow,
	}
	_ = ctx // The application lifecycle is owned by Start/Stop, not its constructor caller.
	return a, nil
}

func validatedClockStatus(status contracts.ClockStatus, at time.Time) contracts.ClockStatus {
	if status.Validity == contracts.ClockValid && (at.IsZero() || at.Unix() < 1_700_000_000) {
		status.Validity = contracts.ClockInvalid
		status.Fault = "host clock is outside the accepted time range"
	}
	if status.Validity == "" {
		status.Validity = contracts.ClockUnknown
	}
	if status.Validity != contracts.ClockValid && status.Fault == "" {
		status.Fault = "host clock has not been validated"
	}
	return status
}

func timedStatusFor(mode *domain.TimedMode, suspended bool) contracts.TimedModeStatus {
	if mode == nil {
		return contracts.TimedModeStatus{State: contracts.TimedModeInactive}
	}
	state := contracts.TimedModeActive
	fault := ""
	if suspended {
		state = contracts.TimedModeSuspended
		fault = "clock is untrusted; persisted expiry is retained until time validates"
	}
	started, expires := mode.StartedAt, mode.ExpiresAt
	return contracts.TimedModeStatus{State: state, Kind: mode.Kind, StartedAt: &started, ExpiresAt: &expires, Fault: fault}
}

// runtimeAtLocked projects the live monotonic timer onto the wall time used by
// the automation engine. The persisted timestamps still govern restart recovery.
func (a *Application) runtimeAtLocked(at time.Time) domain.RuntimeState {
	runtime := a.snapshot.Runtime
	if runtime.TimedMode == nil || a.timedSuspended {
		return runtime
	}
	remaining := a.timedDeadline.Sub(a.monotonicNow())
	if remaining <= 0 {
		runtime.TimedMode = nil
		return runtime
	}
	mode := *runtime.TimedMode
	duration := mode.ExpiresAt.Sub(mode.StartedAt)
	mode.ExpiresAt = at.Add(remaining)
	mode.StartedAt = mode.ExpiresAt.Add(-duration)
	runtime.TimedMode = &mode
	return runtime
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
			OutputPolicy: domain.OutputNative, Model: domain.ModelMini, BaseSchedule: schedule, MasterBrightness: 100,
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

	a.statusMu.Lock()
	a.live = true
	mode := "starting"
	if a.clockStatus.Validity != contracts.ClockValid {
		mode = "clock_fault"
	}
	a.automationStatus = contracts.AutomationStatus{Running: true, CurrentMode: mode}
	if a.ready.Checks.Persistence != "failed" {
		a.ready.Checks.Persistence = "ready"
	}
	a.ready.Checks.Automation = "ready"
	a.ready.Status = "ready"
	a.statusMu.Unlock()
	go a.run()
	a.log.Info("controller application started", "version", a.version, "lamp_host", a.cfg.LampHost)
	return nil
}

func (a *Application) BeginShutdown() {
	a.invalidatePreview(false, "application shutdown")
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

// HandlerWithSecurity constructs the production handler only after the API
// security manager has validated its mode and loaded protected auth state.
// The executable must fail startup when this returns an error.
func (a *Application) HandlerWithSecurity(options api.SecurityOptions) (http.Handler, error) {
	handler, err := api.NewWithError(api.Options{Services: a, Health: a, Version: a.version, Assets: a.assets.UI, Security: &options})
	if err != nil {
		return nil, err
	}
	status := &contracts.SecurityStatus{Mode: options.Mode, AuthenticationEnabled: true, TLSActive: options.TLSActive}
	if options.Mode == contracts.SecurityInsecureDevelopment {
		status.Warning = "insecure development mode is active; use only on an isolated loopback interface"
	}
	a.statusMu.Lock()
	a.securityStatus = status
	a.statusMu.Unlock()
	return handler, nil
}

func (a *Application) Now() time.Time { return a.clock.Now() }

func (a *Application) currentClockStatus(at time.Time) contracts.ClockStatus {
	return validatedClockStatus(a.clockStatusProvider.Status(), at)
}
func (a *Application) clockIsValid() bool {
	a.statusMu.RLock()
	defer a.statusMu.RUnlock()
	return a.clockStatus.Validity == contracts.ClockValid
}
func (a *Application) refreshClockStatus(at time.Time) bool {
	next := a.currentClockStatus(at)
	mono := a.monotonicNow()
	a.mu.Lock()
	wallDelta, monoDelta := at.Sub(a.lastObservedWall), mono.Sub(a.lastObservedMono)
	stepped := !a.lastObservedWall.IsZero() && (wallDelta-monoDelta > 2*time.Second || monoDelta-wallDelta > 2*time.Second)
	a.lastObservedWall, a.lastObservedMono = at, mono
	if stepped && a.preview != nil {
		a.preview = nil
		a.generation++
	}
	a.mu.Unlock()
	a.statusMu.Lock()
	prior := a.clockStatus
	a.clockStatus = next
	if next.Validity != contracts.ClockValid {
		a.automationStatus.CurrentMode = "clock_fault"
		a.automationStatus.LastError = next.Fault
		a.output.Unknown = true
	} else if prior.Validity != contracts.ClockValid {
		a.output.Unknown = true
		a.automationStatus.LastError = ""
	}
	a.statusMu.Unlock()
	a.mu.Lock()
	if next.Validity != contracts.ClockValid && a.preview != nil {
		a.preview = nil
		a.generation++
	}
	if next.Validity == contracts.ClockValid && a.timedSuspended {
		mode := a.snapshot.Runtime.TimedMode
		if mode != nil {
			remaining := mode.ExpiresAt.Sub(at)
			if remaining <= 0 {
				a.timedDeadline = a.monotonicNow()
			} else {
				a.timedDeadline = a.monotonicNow().Add(remaining)
			}
			a.timedSuspended = false
		}
	}
	a.mu.Unlock()
	if prior.Validity != next.Validity {
		a.markOutputUnknown()
	}
	if stepped {
		a.markOutputUnknown()
	}
	return stepped || prior.Validity != next.Validity
}

// ReconcileModel is the deliberate operator boundary required after a detected
// model mismatch. It validates the complete persisted snapshot for that model.
func (a *Application) ReconcileModel(model domain.DeviceModel) error {
	if err := model.Validate(); err != nil {
		return err
	}
	a.mu.RLock()
	snapshot := a.snapshot
	detected := a.modelStatusDetected()
	a.mu.RUnlock()
	if detected != "" && detected != model {
		return fmt.Errorf("selected model %s does not match detected model %s", model, detected)
	}
	snapshot.Config.Model = model
	if err := snapshot.Validate(); err != nil {
		return err
	}
	if err := a.saveSnapshot(a.ctx, func(s *domain.Snapshot) error { s.Config.Model = model; return nil }); err != nil {
		a.setPersistenceFailure(err)
		return err
	}
	a.statusMu.Lock()
	a.modelStatus.Configured = model
	a.modelStatus.Mismatch = false
	a.modelStatus.ReconciliationRequired = false
	a.output.Unknown = true
	a.statusMu.Unlock()
	a.schedulePush()
	return nil
}
func (a *Application) modelStatusDetected() domain.DeviceModel {
	a.statusMu.RLock()
	defer a.statusMu.RUnlock()
	return a.modelStatus.Detected
}
func (a *Application) outputEligible() bool {
	if !a.clockIsValid() || !a.scheduleIsKnown() {
		return false
	}
	a.statusMu.RLock()
	blocked := a.modelStatus.Mismatch || a.modelStatus.ReconciliationRequired
	a.statusMu.RUnlock()
	return !blocked
}

func (a *Application) Preview(ctx context.Context, request contracts.PreviewRequest) (contracts.PreviewLease, error) {
	a.mutationMu.Lock()
	defer a.mutationMu.Unlock()
	duration := time.Duration(request.DurationMS) * time.Millisecond
	if request.DurationMS == 0 {
		duration = contracts.DefaultPreviewDuration
	}
	if duration <= 0 || duration > contracts.MaxPreviewDuration {
		return contracts.PreviewLease{}, fmt.Errorf("preview duration exceeds 30 second maximum")
	}
	a.mu.RLock()
	snap := a.snapshot
	a.mu.RUnlock()
	if !snap.Config.OutputPolicy.Managed() {
		return contracts.PreviewLease{}, errManagedOutput
	}
	if !snap.ScheduleKnown || request.Channels.ValidateForModel(snap.Config.Model) != nil || !a.clockIsValid() || !a.transportConnected() || !a.outputEligible() {
		return contracts.PreviewLease{}, errors.New("preview is unavailable until schedule, model, clock, and lamp are ready")
	}
	if snap.Runtime.TimedMode != nil {
		return contracts.PreviewLease{}, errors.New("preview is unavailable during Feed or Maintenance")
	}
	a.mu.Lock()
	a.generation++
	lease := contracts.PreviewLease{Generation: a.generation, ExpiresAt: a.clock.Now().Add(duration)}
	a.preview = &previewState{lease: lease, channels: request.Channels, deadline: a.monotonicNow().Add(duration)}
	gen := a.generation
	a.mu.Unlock()
	a.queueAtKind(gen, request.Channels, "preview", commandPreview, lease.Generation)
	return lease, nil
}
func (a *Application) CancelPreview(ctx context.Context, lease contracts.PreviewLease) (bool, error) {
	a.mu.Lock()
	if a.preview == nil || a.preview.lease.Generation != lease.Generation {
		a.mu.Unlock()
		return false, nil
	}
	a.preview = nil
	a.generation++
	a.mu.Unlock()
	// Restoration is app-owned and uses the application lifetime context. A
	// disconnected HTTP client must not leave the lamp at preview brightness.
	a.schedulePush()
	return true, nil
}
func (a *Application) invalidatePreview(reconcile bool, reason string) {
	a.mu.Lock()
	had := a.preview != nil
	a.preview = nil
	if had {
		a.generation++
	}
	a.mu.Unlock()
	if had {
		a.log.Info("preview lease invalidated", "reason", reason)
		if reconcile {
			a.schedulePush()
		}
	}
}

// Status returns the latest in-memory host clock trust snapshot.
func (a *Application) Status() contracts.ClockStatus {
	a.statusMu.RLock()
	defer a.statusMu.RUnlock()
	return a.clockStatus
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
	a.mu.RLock()
	timedStatus := timedStatusFor(a.snapshot.Runtime.TimedMode, a.timedSuspended)
	operation := a.operationStatusLocked()
	a.mu.RUnlock()
	a.statusMu.RLock()
	defer a.statusMu.RUnlock()
	status := contracts.ControllerStatus{
		Version: a.version, Uptime: a.clock.Now().Sub(a.startedAt), Lamp: a.lampStatus,
		Automation: a.automationStatus, Output: a.output,
	}
	clockStatus, modelStatus, securityStatus := a.clockStatus, a.modelStatus, a.securityStatus
	status.Clock = &clockStatus
	status.Model = &modelStatus
	status.TimedMode = &timedStatus
	if a.lampStatus.Connection != contracts.ConnectionConnected {
		operation.Synchronization = "unknown"
		operation.Fallback = "unknown"
	}
	status.Operation = &operation
	if securityStatus != nil {
		copyStatus := *securityStatus
		status.Security = &copyStatus
	}
	return status
}

func (a *Application) run() {
	defer close(a.done)
	defer a.shutdownNativeRamp()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	nextProbe := time.Time{}
	backoff := time.Second
	nextEval := time.Time{}
	var nextNative time.Time
	var scheduledRamp *queuedOutput
	for {
		select {
		case <-a.ctx.Done():
			a.statusMu.Lock()
			a.live = false
			a.automationStatus.Running = false
			a.statusMu.Unlock()
			return
		case queued := <-a.commands:
			if queued.kind == commandScheduleWrite {
				queued.done <- queued.scheduleWrite(queued.requestCtx, queued.generation)
				if !a.nativeRampEnabled() {
					nextNative = time.Time{}
					nextEval = time.Time{}
				}
				continue
			}
			if queued.kind == commandClockSync {
				err := a.executeClockSync(queued)
				if queued.done != nil {
					queued.done <- err
				}
				continue
			}
			if sent, err := a.dispatchLighting(queued); sent {
				scheduledRamp = nil
				if queued.kind == commandPreview && err == nil {
					continue
				}
				nextEval = time.Time{}
				if err == nil && !queued.rampDeadline.IsZero() {
					scheduledRamp = &queued
					nextEval = queued.rampDeadline
				}
				if err != nil && queued.kind != commandPreview {
					nextEval = a.clock.Now().Add(5 * time.Second)
				}
			}
		case <-ticker.C:
			now := a.clock.Now()
			a.mu.Lock()
			previewExpired := a.preview != nil && !a.monotonicNow().Before(a.preview.deadline)
			if previewExpired {
				a.preview = nil
				a.generation++
			}
			a.mu.Unlock()
			if previewExpired {
				nextEval = time.Time{}
			}
			if a.refreshClockStatus(now) {
				scheduledRamp = nil
				nextEval = time.Time{}
				nextNative = time.Time{}
			}
			if a.clockIsValid() {
				if err := a.expireTimedMode(now); err != nil {
					a.log.Error("could not persist timed-mode expiry", "error", err)
					a.setPersistenceFailure(err)
				}
			}
			if !nextProbe.After(now) {
				wasReady := a.transportConnected() && a.outputEligible()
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
						a.markOutputUnknown()
						// A connection recovery must reconcile immediately even when
						// the next ordinary automation boundary is far in the future.
						if scheduledRamp != nil && (state.AutoMode || state.Manual != scheduledRamp.channels) {
							a.mu.RLock()
							astro := a.snapshot.Config.Lunar.Astronomical
							a.mu.RUnlock()
							if astro {
								scheduledRamp = nil
							}
						}
						if !wasReady || scheduledRamp == nil || !a.outputEligible() {
							nextEval = time.Time{}
						}
					}
				} else {
					scheduledRamp = nil
					nextNative = time.Time{}
					a.recordLampError(err)
					nextProbe = now.Add(backoff)
					backoff = min(backoff*2, time.Minute)
					if errors.Is(err, contracts.ErrIncompleteSchedule) {
						// The transport is alive, but the incomplete response is not a
						// usable schedule. Reconcile from our saved schedule immediately.
						a.markOutputUnknown()
						nextEval = time.Time{}
					}
				}
			}
			a.mu.RLock()
			native := a.snapshot.NativeRamp
			interval := time.Duration(a.snapshot.Config.RampMinutes()) * time.Minute
			a.mu.RUnlock()
			if native != nil {
				nextEval = time.Time{}
				if native.Conflict == "" && !nextNative.After(now) && a.clockIsValid() && a.transportConnected() {
					nextNative = a.runNativeRampTick(interval)
				}
				continue
			}
			nextNative = time.Time{}
			if scheduledRamp != nil && scheduledRamp.generation != a.currentGeneration() {
				nextEval = time.Time{}
			}
			if !nextEval.After(now) {
				previousRamp := scheduledRamp
				scheduledRamp = nil
				result, generation, err := a.evaluateSnapshot(now)
				if err != nil {
					a.statusMu.Lock()
					a.automationStatus.LastError = err.Error()
					a.statusMu.Unlock()
					a.log.Error("automation evaluation failed", "error", err)
				} else {
					nextEval = result.NextEvaluationAt
					a.setEvaluation(result, now)
					if a.sameAstronomicalRamp(previousRamp, generation, result) {
						scheduledRamp = previousRamp
						continue
					}
					needsSend := a.managesOutput() && !a.outputKnownMatches(result.Desired) && a.shouldReassert(now)
					if needsSend {
						if a.scheduleIsKnown() && a.transportConnected() {
							a.queueEvaluation(generation, result)
						}
					}
				}
			}
		}
	}
}

func (a *Application) evaluate(at time.Time) (contracts.AutomationResult, error) {
	r, _, err := a.evaluateSnapshot(at)
	return r, err
}

func (a *Application) evaluateSnapshot(at time.Time) (contracts.AutomationResult, uint64, error) {
	a.mu.RLock()
	snapshot := a.snapshot
	generation := a.generation
	runtime := a.runtimeAtLocked(at)
	a.mu.RUnlock()
	clock := a.currentClockStatus(at)
	if clock.Validity != contracts.ClockValid {
		return contracts.AutomationResult{}, generation, errors.New("time-based output withheld: " + clock.Fault)
	}
	a.statusMu.RLock()
	mismatch := a.modelStatus.Mismatch || a.modelStatus.ReconciliationRequired
	a.statusMu.RUnlock()
	if mismatch {
		return contracts.AutomationResult{}, generation, ErrModelMismatch
	}
	// The ESP32 Lunar scheduler can run in Manual mode. Probe the automatic
	// schedule path for its configured window/schedule gate, then preserve that
	// scheduler-derived active flag in the explicit Manual runtime state.
	if (runtime.ManualOutput != nil && snapshot.Config.Lunar.Enabled || runtime.LunarActive) && !runtime.LunarStopped {
		probe := runtime
		probe.ManualOutput = nil
		probeResult, err := a.engine.Evaluate(contracts.AutomationInput{Config: snapshot.Config, Runtime: probe, At: at, Zone: snapshot.Config.Timezone, Clock: clock})
		if err == nil && probeResult.Source == "lunar" {
			runtime.LunarActive = true
		} else if err == nil && runtime.LunarActive {
			runtime.LunarActive = false
			if saveErr := a.saveSnapshot(a.ctx, func(s *domain.Snapshot) error { s.Runtime.LunarActive = false; return nil }); saveErr != nil {
				return contracts.AutomationResult{}, generation, fmt.Errorf("clear expired Lunar activation: %w", saveErr)
			}
			generation = a.currentGeneration()
		}
	}
	r, err := a.engine.Evaluate(contracts.AutomationInput{Config: snapshot.Config, Runtime: runtime, At: at, Zone: snapshot.Config.Timezone, Clock: clock})
	return r, generation, err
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
	return !a.output.Unknown && a.output.LastAcknowledged != nil && *a.output.LastAcknowledged == channels && a.lampStatus.Connection == contracts.ConnectionConnected
}

func (a *Application) shouldReassert(now time.Time) bool {
	a.statusMu.Lock()
	defer a.statusMu.Unlock()
	if a.reassertCount >= 3 && now.Sub(a.lastReassertAt) < time.Minute {
		return false
	}
	if !a.lastReassertAt.IsZero() && now.Sub(a.lastReassertAt) < 5*time.Second {
		return false
	}
	a.lastReassertAt = now
	a.reassertCount++
	return true
}
func (a *Application) markOutputUnknown() {
	a.statusMu.Lock()
	a.output.Unknown = true
	a.statusMu.Unlock()
}

func (a *Application) scheduleIsKnown() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.snapshot.ScheduleKnown
}

func (a *Application) expireTimedMode(at time.Time) error {
	a.mutationMu.Lock()
	defer a.mutationMu.Unlock()
	a.mu.RLock()
	active := a.snapshot.Runtime.TimedMode
	deadline, suspended := a.timedDeadline, a.timedSuspended
	a.mu.RUnlock()
	if active == nil || suspended || deadline.IsZero() || a.monotonicNow().Before(deadline) {
		return nil
	}
	return a.saveSnapshotLocked(a.ctx, func(snapshot *domain.Snapshot) error {
		snapshot.Runtime.TimedMode = nil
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
	a.recordAttempt(channels)
	err := a.lamp.SetManual(ctx, channels)
	a.recordWriteResult(err, channels, source)
	return err
}

func (a *Application) recordAttempt(channels domain.Channels) {
	a.mu.Lock()
	a.physicalStale = true
	a.mu.Unlock()
	now := a.clock.Now()
	a.statusMu.Lock()
	attempted := channels
	attemptedAt := now
	a.output.LastAttempted = &attempted
	a.output.LastAttemptAt = &attemptedAt
	a.output.Unknown = true
	a.statusMu.Unlock()
}

func (a *Application) recordWriteResult(err error, channels domain.Channels, source string) {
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
	// Transport drain/write is not acknowledgement evidence. Keep actual output unknown.
	a.output.Unknown = true
	a.statusMu.Unlock()
	if err != nil {
		a.log.Warn("lamp output operation failed", "source", source, "error", err)
	}
}

func (a *Application) setOutputError(err error) {
	a.statusMu.Lock()
	a.output.LastError = err.Error()
	a.statusMu.Unlock()
}

func (a *Application) recordLampError(err error) {
	a.invalidatePreview(false, "lamp disconnected")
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
	if err := state.Model.Validate(); err != nil {
		return err
	}
	a.statusMu.Lock()
	a.lampStatus = status
	a.modelStatus.Detected = state.Model
	a.modelStatus.Mismatch = state.Model != a.modelStatus.Configured
	a.modelStatus.ReconciliationRequired = a.modelStatus.Mismatch
	if a.modelStatus.Mismatch {
		a.output.Unknown = true
	}
	a.statusMu.Unlock()
	a.mu.Lock()
	scheduleKnown := a.snapshot.ScheduleKnown
	// Only the untouched, in-memory default is provisional. Even a saved
	// configuration with no schedule requires explicit model reconciliation.
	if !scheduleKnown && (state.Model == a.snapshot.Config.Model || a.firstRun && a.generation == 0) {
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
		if err := next.Validate(); err != nil {
			return fmt.Errorf("invalid lamp snapshot: %w", err)
		}
		if err := a.store.Save(a.ctx, next); err != nil {
			return err
		}
		a.mu.Lock()
		a.snapshot = next
		a.firstRun = false
		a.generation++
		a.statusMu.Lock()
		a.modelStatus.Configured = state.Model
		a.modelStatus.Mismatch = false
		a.modelStatus.ReconciliationRequired = false
		a.statusMu.Unlock()
	}
	a.lampName = state.Name
	a.lastReadAt = state.ObservedAt
	a.physicalState = &state
	a.physicalStale = false
	a.mu.Unlock()
	if !wasConnected {
		// A successful transition from disconnected to connected is a new
		// reconciliation opportunity; earlier offline attempts must not consume
		// its bounded reassertion slot.
		a.statusMu.Lock()
		a.reassertCount = 0
		a.lastReassertAt = time.Time{}
		a.statusMu.Unlock()
		a.log.Info("lamp connection restored", "name", state.Name)
	}
	return nil
}

func (a *Application) saveSnapshot(ctx context.Context, mutate func(*domain.Snapshot) error) error {
	a.mutationMu.Lock()
	defer a.mutationMu.Unlock()
	return a.saveSnapshotLocked(ctx, mutate)
}

func (a *Application) saveSnapshotLocked(ctx context.Context, mutate func(*domain.Snapshot) error) error {
	a.mu.RLock()
	next := a.snapshot
	a.mu.RUnlock()
	if next.NativeRamp != nil {
		return errors.New("invalid controller update: stop and restore native ramp before editing settings")
	}
	if err := mutate(&next); err != nil {
		return err
	}
	return a.persistSnapshotLocked(ctx, next)
}

func (a *Application) persistSnapshotLocked(ctx context.Context, next domain.Snapshot) error {
	if err := next.Validate(); err != nil {
		return fmt.Errorf("invalid controller update: %w", err)
	}
	if err := a.store.Save(ctx, next); err != nil {
		a.setPersistenceFailure(err)
		return err
	}
	a.mu.Lock()
	previousTimed := a.snapshot.Runtime.TimedMode
	a.snapshot = next
	a.generation++
	a.preview = nil
	modeChanged := previousTimed == nil && next.Runtime.TimedMode != nil ||
		previousTimed != nil && next.Runtime.TimedMode == nil ||
		previousTimed != nil && next.Runtime.TimedMode != nil &&
			(previousTimed.Kind != next.Runtime.TimedMode.Kind || !previousTimed.ExpiresAt.Equal(next.Runtime.TimedMode.ExpiresAt))
	if modeChanged && next.Runtime.TimedMode != nil {
		remaining := next.Runtime.TimedMode.ExpiresAt.Sub(a.clock.Now())
		if remaining < 0 {
			remaining = 0
		}
		if a.clockIsValid() {
			a.timedDeadline = a.monotonicNow().Add(remaining)
			a.timedSuspended = false
		} else {
			a.timedDeadline = time.Time{}
			a.timedSuspended = true
		}
	} else if next.Runtime.TimedMode == nil {
		a.timedDeadline = time.Time{}
		a.timedSuspended = false
	}
	a.mu.Unlock()
	a.statusMu.Lock()
	a.ready.Checks.Persistence = "ready"
	if a.live && !a.shuttingDown && a.ready.Checks.Configuration == "ready" && a.ready.Checks.Automation == "ready" {
		a.ready.Status = "ready"
	}
	a.output.Unknown = true
	a.reassertCount = 0
	a.lastReassertAt = time.Time{}
	a.statusMu.Unlock()
	return nil
}

func (a *Application) queue(channels domain.Channels, command string) {
	a.queueAt(a.currentGeneration(), channels, command)
}
func (a *Application) queueAt(generation uint64, channels domain.Channels, command string) {
	a.queueAtKind(generation, channels, command, commandReconcile, 0)
}
func (a *Application) queueAtKind(generation uint64, channels domain.Channels, command string, kind commandKind, lease uint64) {
	a.enqueueOutput(queuedOutput{generation: generation, channels: channels, command: command, kind: kind, lease: lease})
}

func (a *Application) sameAstronomicalRamp(last *queuedOutput, generation uint64, result contracts.AutomationResult) bool {
	if last == nil || last.generation != generation || last.channels != result.Desired || (result.Source != "ramp" && result.Source != "lunar") {
		return false
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.snapshot.Runtime.SmoothRampActive && a.snapshot.Config.Lunar.Astronomical && a.snapshot.Config.Lunar.Enabled && !a.snapshot.Runtime.LunarStopped
}

func (a *Application) queueEvaluation(generation uint64, result contracts.AutomationResult) {
	item := queuedOutput{generation: generation, channels: result.Desired, command: result.Source}
	a.mu.RLock()
	if a.snapshot.Runtime.SmoothRampActive && (result.Source == "ramp" || result.Source == "lunar") {
		item.rampDeadline = result.NextEvaluationAt
	}
	a.mu.RUnlock()
	a.enqueueOutput(item)
}

func (a *Application) enqueueOutput(item queuedOutput) {
	a.commandsMu.Lock()
	defer a.commandsMu.Unlock()
	select {
	case a.commands <- item:
	default:
		var preserve *queuedOutput
		select {
		case old := <-a.commands:
			if old.kind == commandClockSync || old.kind == commandScheduleWrite {
				preserve = &old
			}
		default:
		}
		if preserve != nil {
			a.commands <- *preserve
			return
		}
		select {
		case a.commands <- item:
		default:
		}
	}
}

// SyncClock submits an authenticated clock-sync request through the same
// serialized owner that dispatches lighting commands. Both enqueue and
// dispatch revalidate host-clock trust so a stale request cannot set a bad
// lamp clock after the host becomes uncertain.
func (a *Application) SyncClock(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	a.mu.RLock()
	started := a.started
	a.mu.RUnlock()
	a.statusMu.RLock()
	shuttingDown := a.shuttingDown
	a.statusMu.RUnlock()
	if !started || shuttingDown {
		return errors.New("application is not accepting clock sync requests")
	}
	if a.currentClockStatus(a.clock.Now()).Validity != contracts.ClockValid {
		return errors.New("clock synchronization is unavailable while host time is untrusted")
	}
	if !a.transportConnected() {
		return errors.New("lamp transport is disconnected")
	}
	return a.submitLampCommand(ctx, queuedOutput{generation: a.currentGeneration(), kind: commandClockSync})
}

func (a *Application) submitLampCommand(ctx context.Context, item queuedOutput) error {
	item.requestCtx = ctx
	item.done = make(chan error, 1)
	a.commandsMu.Lock()
	select {
	case a.commands <- item:
		a.commandsMu.Unlock()
	case <-ctx.Done():
		a.commandsMu.Unlock()
		return ctx.Err()
	case <-a.ctx.Done():
		a.commandsMu.Unlock()
		return errors.New("application is shutting down")
	}
	select {
	case err := <-item.done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-a.ctx.Done():
		return errors.New("application is shutting down")
	}
}

func (a *Application) executeClockSync(queued queuedOutput) error {
	if err := a.ctx.Err(); err != nil {
		return err
	}
	if queued.requestCtx != nil && queued.requestCtx.Err() != nil {
		return queued.requestCtx.Err()
	}
	a.statusMu.RLock()
	shuttingDown := a.shuttingDown
	a.statusMu.RUnlock()
	if shuttingDown {
		return errors.New("application is shutting down")
	}
	if queued.generation != a.currentGeneration() {
		return errors.New("clock sync request became stale before dispatch")
	}
	if a.nativeRampEnabled() {
		return errors.New("stop native ramp before synchronizing the clock")
	}
	at := a.clock.Now()
	a.refreshClockStatus(at)
	if !a.clockIsValid() {
		return errors.New("clock synchronization is unavailable while host time is untrusted")
	}
	if !a.transportConnected() {
		return errors.New("lamp transport is disconnected")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	stop := func() bool { return true }
	if queued.requestCtx != nil {
		stop = context.AfterFunc(queued.requestCtx, cancel)
	}
	defer func() {
		stop()
		cancel()
	}()
	if err := a.lamp.SyncClock(ctx, at); err != nil {
		a.recordLampError(err)
		return err
	}
	a.refreshTransportStatus()
	return nil
}

func (a *Application) schedulePush() {
	if !a.managesOutput() {
		return
	}
	result, generation, err := a.evaluateSnapshot(a.clock.Now())
	if err != nil {
		a.statusMu.Lock()
		a.automationStatus.LastError = err.Error()
		a.statusMu.Unlock()
		return
	}
	a.setEvaluation(result, a.clock.Now())
	if a.transportConnected() && a.scheduleIsKnown() {
		a.queueEvaluation(generation, result)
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
