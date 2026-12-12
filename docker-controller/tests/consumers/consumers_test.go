package consumers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/api"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/automation"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/transport"
	"github.com/bitbarista/k7-led-controller/docker-controller/tests/simulator"
)

func newTransport(t *testing.T, address string, readTimeout time.Duration) *transport.Transport {
	t.Helper()
	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	client, err := transport.New(transport.Config{
		Host: host, Port: port, ConnectTimeout: 250 * time.Millisecond,
		ReadTimeout: readTimeout, WriteTimeout: 250 * time.Millisecond,
		RetryAttempts: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func rows(values domain.Channels) [][8]byte {
	result := make([][8]byte, domain.ScheduleRows)
	for hour := range result {
		result[hour][0] = byte(hour)
		for i, value := range values {
			result[hour][i+2] = value
		}
	}
	return result
}

func fullMoonInstant() time.Time {
	// This local-time sample is close enough to the source-derived full moon
	// that the firmware's integer lunar output rounds to its configured maximum.
	return time.Date(2025, 3, 14, 12, 0, 0, 0, time.UTC)
}

func TestProductionTransportConsumesSimulatorSchedules(t *testing.T) {
	for _, count := range []int{0, 1, 23, 24} {
		t.Run("rows-"+strconv.Itoa(count), func(t *testing.T) {
			server, err := simulator.Start(simulator.Options{Schedule: rows(domain.Channels{10, 20, 30, 0, 0, 0})[:count], Name: "K7Pro"})
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			client := newTransport(t, server.Addr(), time.Second)
			got, err := client.ReadState(context.Background())
			if count < domain.ScheduleRows {
				if !errors.Is(err, contracts.ErrIncompleteSchedule) {
					t.Fatalf("ReadState error=%v, want ErrIncompleteSchedule", err)
				}
				if got != (domain.LampSnapshot{}) {
					t.Fatalf("incomplete state returned a partial snapshot: %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got.Model != domain.ModelPro || got.Name != "K7Pro" {
				t.Fatalf("decoded model/name = %q/%q", got.Model, got.Name)
			}
			for hour, row := range got.Schedule {
				if row.MinuteOfDay != uint16(hour*60) || row.Channels != (domain.Channels{10, 20, 30, 0, 0, 0}) {
					t.Fatalf("row %d decoded as %+v", hour, row)
				}
			}
		})
	}
}

func TestProductionTransportRejectsOversizedAndMalformedSimulatorFrames(t *testing.T) {
	tooManyRows := []byte{0xab, 0xaa, 0, 0, 0, 0, 0, 0, 0, 0, 0, 25}
	for i := 0; i < 25; i++ {
		tooManyRows = append(tooManyRows, byte(i), 0, 1, 2, 3, 4, 5, 6)
	}
	tooManyRows = append(tooManyRows, 1)
	tooManyRows = append(tooManyRows, []byte("K7Pro\x00\x00\x00\x00\x00\x00")...)
	tooManyRows = append(tooManyRows, 0xbb)

	cases := []struct {
		name string
		mode simulator.Mode
		raw  []byte
	}{
		{name: "count-25", raw: tooManyRows},
		{name: "bad-magic", mode: simulator.BadMagic},
		{name: "bad-terminator", mode: simulator.BadTerminator},
		{name: "disconnect-mid-body", mode: simulator.DisconnectMidBody},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			server, err := simulator.Start(simulator.Options{Mode: tc.mode, Schedule: rows(domain.Channels{}), RawReadResponse: tc.raw})
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			client := newTransport(t, server.Addr(), 300*time.Millisecond)
			started := time.Now()
			state, err := client.ReadState(context.Background())
			if err == nil {
				t.Fatalf("malformed response returned a state: %+v", state)
			}
			if errors.Is(err, contracts.ErrIncompleteSchedule) {
				t.Fatalf("invalid frame was classified as a valid incomplete schedule: %v", err)
			}
			if time.Since(started) > time.Second {
				t.Fatalf("malformed response was not rejected promptly: %v", time.Since(started))
			}
		})
	}
}

func TestProductionTransportRecoversAfterSimulatorDisconnect(t *testing.T) {
	server, err := simulator.Start(simulator.Options{
		Mode: simulator.Success, Script: []simulator.Mode{simulator.DisconnectMidBody, simulator.Success},
		Schedule: rows(domain.Channels{4, 5, 6, 0, 0, 0}), Name: "K7Pro",
	})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	client := newTransport(t, server.Addr(), 500*time.Millisecond)
	if _, err := client.ReadState(context.Background()); err == nil {
		t.Fatal("first scripted mid-body disconnect unexpectedly succeeded")
	}
	if state, err := client.ReadState(context.Background()); err != nil || state.Name != "K7Pro" {
		t.Fatalf("recovery read state=%+v err=%v", state, err)
	}
}

type goldenFixture struct {
	ID                        string             `json:"id"`
	InstantLocal              string             `json:"instant_local"`
	Model                     domain.DeviceModel `json:"model"`
	LowerChannels             domain.Channels    `json:"lower_channels"`
	UpperChannels             domain.Channels    `json:"upper_channels"`
	ExpectedChannels          *domain.Channels   `json:"expected_channels"`
	ScheduleShiftMinutes      int                `json:"schedule_shift_minutes"`
	SampledBaseHour           int                `json:"sampled_base_hour"`
	SampledChannels           domain.Channels    `json:"sampled_channels"`
	AcclimationPercent        int                `json:"acclimation_percent"`
	ExpectedEffectiveChannels *domain.Channels   `json:"expected_effective_channels"`
	ScheduleChannels          domain.Channels    `json:"schedule_channels"`
	SiestaDepthPercent        int                `json:"siesta_depth_percent"`
	MasterBrightnessPercent   int                `json:"master_brightness_percent"`
	MoonIllumination          float64            `json:"moon_illumination"`
	LunarMaxIntensity         uint8              `json:"lunar_max_intensity"`
}

func TestProductionAutomationConsumesESP32GoldenFixtures(t *testing.T) {
	contents, err := os.ReadFile("../../testdata/parity/esp32-golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []goldenFixture
	if err := json.Unmarshal(contents, &fixtures); err != nil {
		t.Fatal(err)
	}
	if len(fixtures) != 3 {
		t.Fatalf("fixture count=%d, want 3", len(fixtures))
	}
	for _, fixture := range fixtures {
		t.Run(fixture.ID, func(t *testing.T) {
			cfg := domain.ControllerConfig{Model: fixture.Model, Timezone: "UTC", MasterBrightness: 100}
			for i := range cfg.BaseSchedule {
				cfg.BaseSchedule[i].MinuteOfDay = uint16(i * 60)
			}
			at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
			zone := cfg.Timezone
			if fixture.ExpectedChannels != nil && fixture.MoonIllumination > 0 {
				// Use the source model's phase calculation at the fixture's exact
				// local hour so the evaluator derives illumination itself.
				at = fullMoonInstant()
				zone = "Asia/Tokyo"
				cfg.Timezone = zone
			}
			if fixture.InstantLocal != "" && fixture.MoonIllumination == 0 {
				parsed, err := time.Parse("15:04", fixture.InstantLocal)
				if err != nil {
					t.Fatal(err)
				}
				at = time.Date(2026, 1, 1, parsed.Hour(), parsed.Minute(), 0, 0, time.UTC)
			}
			if fixture.MoonIllumination > 0 {
				loc, err := time.LoadLocation(zone)
				if err != nil {
					t.Fatal(err)
				}
				if got := at.In(loc).Format("15:04"); got != fixture.InstantLocal {
					t.Fatalf("fixture local instant=%s, want %s", got, fixture.InstantLocal)
				}
			}
			switch {
			case fixture.LunarMaxIntensity > 0:
				for i := range cfg.BaseSchedule {
					cfg.BaseSchedule[i].Channels = fixture.ScheduleChannels
				}
				cfg.MasterBrightness = uint8(fixture.MasterBrightnessPercent)
				cfg.Siesta = domain.SiestaSettings{Enabled: true, Start: "21:00", DurationMins: 90, Intensity: uint8(fixture.SiestaDepthPercent)}
				cfg.Lunar = domain.LunarSettings{Enabled: true, Start: "18:00", End: "23:00", MaxIntensity: fixture.LunarMaxIntensity, DayThreshold: 100}
			case fixture.ExpectedEffectiveChannels != nil:
				cfg.ScheduleShiftMinutes = fixture.ScheduleShiftMinutes
				cfg.BaseSchedule[fixture.SampledBaseHour].Channels = fixture.SampledChannels
				cfg.Acclimation = domain.AcclimationSettings{Enabled: true, StartPercent: uint8(fixture.AcclimationPercent), DurationDays: 1, StartEpoch: uint32(at.Unix())}
			case fixture.ExpectedChannels != nil:
				cfg.BaseSchedule[12].Channels = fixture.LowerChannels
				cfg.BaseSchedule[13].Channels = fixture.UpperChannels
			}
			input := contracts.AutomationInput{Config: cfg, At: at, Zone: zone, Clock: contracts.ClockStatus{Validity: contracts.ClockValid}}
			first, err := automation.New().Evaluate(input)
			if err != nil {
				t.Fatal(err)
			}
			second, err := automation.New().Evaluate(input)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(first, second) {
				t.Fatalf("evaluation is not deterministic: first=%+v second=%+v", first, second)
			}
			if fixture.ExpectedChannels != nil && first.Desired != *fixture.ExpectedChannels {
				t.Errorf("desired=%v, want fixture %v", first.Desired, *fixture.ExpectedChannels)
			}
			if fixture.ExpectedEffectiveChannels != nil && first.EffectiveSchedule[12].Channels != *fixture.ExpectedEffectiveChannels {
				t.Errorf("effective row 12=%v, want fixture %v", first.EffectiveSchedule[12].Channels, *fixture.ExpectedEffectiveChannels)
			}
			if fixture.LunarMaxIntensity > 0 && first.Source != "lunar" {
				t.Errorf("source=%q, want lunar", first.Source)
			}
		})
	}
}

func TestProductionAutomationLunarOneShotAndSchedulerState(t *testing.T) {
	at := fullMoonInstant()
	zone := "Asia/Tokyo"
	cfg := domain.ControllerConfig{Model: domain.ModelPro, Timezone: zone, MasterBrightness: 100,
		Lunar: domain.LunarSettings{Start: "18:00", End: "23:00", MaxIntensity: 20, DayThreshold: 100}}
	for i := range cfg.BaseSchedule {
		cfg.BaseSchedule[i] = domain.ScheduleRow{MinuteOfDay: uint16(i * 60), Channels: domain.Channels{10, 10, 10, 0, 0, 0}}
	}
	manual := domain.Channels{40, 30, 20, 0, 0, 0}
	input := contracts.AutomationInput{Config: cfg, Runtime: domain.RuntimeState{ManualOutput: &manual}, At: at, Zone: zone, Clock: contracts.ClockStatus{Validity: contracts.ClockValid}}
	engine := automation.New()

	started, err := engine.StartLunar(input)
	if err != nil {
		t.Fatal(err)
	}
	if !started.Apply || !started.Runtime.LunarActive || started.Runtime.LunarStopped || started.Output.Source != "lunar" {
		t.Fatalf("start transition=%+v", started)
	}
	if started.Output.Desired != (domain.Channels{10, 20, 10, 0, 14, 0}) {
		t.Fatalf("one-shot start output=%v", started.Output.Desired)
	}
	stopped, err := engine.StopLunar(input)
	if err != nil {
		t.Fatal(err)
	}
	if !stopped.Apply || stopped.Runtime.LunarActive || !stopped.Runtime.LunarStopped || stopped.Output.Source != "auto" {
		t.Fatalf("stop transition=%+v", stopped)
	}
	input.Config.Lunar.Enabled = true
	input.Runtime.ManualOutput = nil
	automatic, err := engine.Evaluate(input)
	if err != nil {
		t.Fatal(err)
	}
	if automatic.Source != "lunar" {
		t.Fatalf("configured automatic Lunar source=%q", automatic.Source)
	}
	// The application maintains the ESP32 scheduler task's active state in
	// Manual mode. When that task is active it emits schedule-derived Lunar.
	input.Runtime.ManualOutput = &manual
	input.Runtime.LunarActive = true
	manualLunar, err := engine.Evaluate(input)
	if err != nil {
		t.Fatal(err)
	}
	if manualLunar.Source != "lunar" || manualLunar.Desired[4] != 14 {
		t.Fatalf("manual scheduler Lunar output=%+v", manualLunar)
	}
}

type apiServices struct{}

func (apiServices) Get(_ context.Context, resource string) (any, error) {
	if resource == "state" {
		return map[string]any{"cached": true, "device": "k7pro"}, nil
	}
	return map[string]any{"resource": resource}, nil
}
func (apiServices) Update(context.Context, string, map[string]json.RawMessage) (any, error) {
	return map[string]any{"ok": true}, nil
}
func (apiServices) Command(context.Context, string, map[string]json.RawMessage) (any, error) {
	return map[string]any{"ok": true}, nil
}
func (apiServices) Capabilities(context.Context) (map[string]bool, error) {
	return map[string]bool{"read_lamp": true, "smooth_ramp": false}, nil
}
func (apiServices) Presets(context.Context) (any, error) { return []any{}, nil }

type consumerAuthState struct {
	state  contracts.SecuritySnapshot
	exists bool
}

func (s *consumerAuthState) LoadAuthState(context.Context) (contracts.SecuritySnapshot, error) {
	if !s.exists {
		return contracts.SecuritySnapshot{}, api.AuthStateMissing
	}
	return s.state, nil
}

func (s *consumerAuthState) SaveAuthState(_ context.Context, state contracts.SecuritySnapshot) error {
	s.state, s.exists = state, true
	return nil
}

func newAuthenticatedConsumerServer(t *testing.T, services api.Services, health contracts.HealthProvider, assets fstest.MapFS) (*httptest.Server, *http.Client) {
	t.Helper()
	security := api.SecurityOptions{Mode: contracts.SecurityInsecureDevelopment, ListenHost: net.ParseIP("127.0.0.1"), BootstrapPassword: "test-only-password", AuthStateStore: &consumerAuthState{}}
	handler, err := api.NewWithError(api.Options{Services: services, Health: health, Version: "test", Assets: assets, Security: &security})
	if err != nil {
		t.Fatalf("construct authenticated API handler: %v", err)
	}
	server := httptest.NewServer(handler)
	jar, err := cookiejar.New(nil)
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar}
	login, err := http.NewRequest(http.MethodPost, server.URL+"/auth/login", strings.NewReader(`{"password":"test-only-password"}`))
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	login.Header.Set("Content-Type", "application/json")
	login.Header.Set("Origin", server.URL)
	// Race logs show login setup can exceed the old 3s fixture deadline. Give only
	// this 600k-round login a bounded context; API calls keep the 3s timeout and
	// 1s responsiveness assertions.
	loginCtx, cancelLogin := context.WithTimeout(login.Context(), 20*time.Second)
	response, err := client.Do(login.WithContext(loginCtx))
	if err != nil {
		cancelLogin()
		server.Close()
		t.Fatal(err)
	}
	response.Body.Close()
	cancelLogin()
	if response.StatusCode != http.StatusOK {
		server.Close()
		t.Fatalf("test API login status=%d", response.StatusCode)
	}
	client.Timeout = 3 * time.Second
	return server, client
}

type transportHealth struct {
	client *transport.Transport
}

func (h transportHealth) Liveness() contracts.LivenessResponse {
	return contracts.LivenessResponse{Status: "live", Version: "test", UptimeSeconds: 1}
}
func (h transportHealth) Readiness() contracts.ReadinessResponse {
	return contracts.ReadinessResponse{Status: "ready", Checks: contracts.ReadinessChecks{Configuration: "ready", Persistence: "ready", Automation: "ready"}}
}
func (h transportHealth) ControllerStatus() contracts.ControllerStatus {
	return contracts.ControllerStatus{
		Version: "test", Uptime: time.Second, Lamp: h.client.Status(),
		Automation: contracts.AutomationStatus{Running: true, CurrentMode: "auto"},
		Output:     domain.OutputSnapshot{Desired: domain.Channels{}, Unknown: true},
	}
}

func TestProductionAPIStaysResponsiveWhileRealTransportIsBlocked(t *testing.T) {
	gate := make(chan struct{})
	requests := make(chan []byte, 1)
	peer, err := simulator.Start(simulator.Options{Mode: simulator.Silent, Gate: gate, RequestEvents: requests})
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	client := newTransport(t, peer.Addr(), 5*time.Second)
	assets := fstest.MapFS{
		"index.html":               {Data: []byte("desktop-ui")},
		"mobile.html":              {Data: []byte("mobile-ui")},
		"vendor/bootstrap.min.css": {Data: []byte("css")},
	}
	server, httpClient := newAuthenticatedConsumerServer(t, apiServices{}, transportHealth{client}, assets)
	defer server.Close()
	unknownResponse, err := httpClient.Get(server.URL + "/api/controller/status")
	if err != nil {
		t.Fatal(err)
	}
	var unknown contracts.ControllerStatus
	if err := json.NewDecoder(unknownResponse.Body).Decode(&unknown); err != nil {
		t.Fatal(err)
	}
	unknownResponse.Body.Close()
	if unknownResponse.StatusCode != http.StatusOK || unknown.Lamp.Connection != contracts.ConnectionUnknown || !unknown.Output.Unknown {
		t.Fatalf("pre-attempt status=%+v HTTP %d", unknown, unknownResponse.StatusCode)
	}

	readDone := make(chan error, 1)
	go func() { _, err := client.ReadState(context.Background()); readDone <- err }()
	select {
	case request := <-requests:
		if len(request) < 5 || request[2] != 0x10 || request[3] != 0x08 {
			t.Fatalf("simulator observed non-read command: %x", request)
		}
	case <-time.After(time.Second):
		t.Fatal("transport did not reach blocked simulator read")
	}

	for _, path := range []string{"/health/live", "/health/ready", "/api/controller/status", "/api/state"} {
		started := time.Now()
		response, err := httpClient.Get(server.URL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		body, readErr := io.ReadAll(response.Body)
		response.Body.Close()
		if readErr != nil {
			t.Fatalf("read %s: %v", path, readErr)
		}
		if time.Since(started) > time.Second {
			t.Fatalf("GET %s blocked behind transport for %v", path, time.Since(started))
		}
		if (path == "/health/live" || path == "/health/ready" || path == "/api/controller/status" || path == "/api/state") && response.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status=%d body=%s", path, response.StatusCode, strings.TrimSpace(string(body)))
		}
		if path == "/api/controller/status" {
			var status contracts.ControllerStatus
			if err := json.Unmarshal(body, &status); err != nil {
				t.Fatal(err)
			}
			if status.Lamp.Connection != contracts.ConnectionDisconnected || status.Lamp.Acknowledgements || !status.Output.Unknown {
				t.Fatalf("offline status overstated lamp certainty: %+v", status)
			}
		}
	}

	ui, err := httpClient.Get(server.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	uiBody, err := io.ReadAll(ui.Body)
	ui.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if ui.StatusCode != http.StatusOK || string(uiBody) != "desktop-ui" {
		t.Fatalf("desktop asset status=%d body=%q", ui.StatusCode, uiBody)
	}
	mobile, err := httpClient.Get(server.URL + "/?view=mobile")
	if err != nil {
		t.Fatal(err)
	}
	mobileBody, err := io.ReadAll(mobile.Body)
	mobile.Body.Close()
	if err != nil || mobile.StatusCode != http.StatusOK || string(mobileBody) != "mobile-ui" {
		t.Fatalf("mobile asset status=%d body=%q error=%v", mobile.StatusCode, mobileBody, err)
	}
	static, err := httpClient.Get(server.URL + "/static/vendor/bootstrap.min.css")
	if err != nil {
		t.Fatal(err)
	}
	staticBody, err := io.ReadAll(static.Body)
	static.Body.Close()
	if err != nil || static.StatusCode != http.StatusOK || string(staticBody) != "css" {
		t.Fatalf("static asset status=%d body=%q error=%v", static.StatusCode, staticBody, err)
	}

	capabilities, err := httpClient.Get(server.URL + "/api/capabilities")
	if err != nil {
		t.Fatal(err)
	}
	var capabilityResponse struct {
		Capabilities map[string]bool `json:"capabilities"`
	}
	if err := json.NewDecoder(capabilities.Body).Decode(&capabilityResponse); err != nil {
		t.Fatal(err)
	}
	capabilities.Body.Close()
	if !capabilityResponse.Capabilities["read_lamp"] || capabilityResponse.Capabilities["smooth_ramp"] {
		t.Fatalf("capabilities=%v", capabilityResponse.Capabilities)
	}
	wifi, err := httpClient.Get(server.URL + "/api/wifi/signal")
	if err != nil {
		t.Fatal(err)
	}
	wifi.Body.Close()
	if wifi.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("Wi-Fi telemetry status=%d, want documented unavailable", wifi.StatusCode)
	}

	close(gate)
	select {
	case err := <-readDone:
		if err == nil {
			t.Fatal("silent simulator unexpectedly acknowledged a read")
		}
	case <-time.After(time.Second):
		t.Fatal("blocked transport did not release after simulator gate opened")
	}
}
