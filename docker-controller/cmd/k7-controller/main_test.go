package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestProcessOfflineStartupPersistentScheduleAndGracefulRestart(t *testing.T) {
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not find command source directory")
	}
	commandDir := filepath.Dir(source)
	repositoryRoot := filepath.Clean(filepath.Join(commandDir, "../../.."))
	binary := filepath.Join(t.TempDir(), "k7-controller")
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Dir = commandDir
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build controller executable: %v\n%s", err, output)
	}

	dataDir := t.TempDir()
	secretDir := t.TempDir()
	password := "synthetic-process-test-password"
	passwordFile := filepath.Join(secretDir, "admin-password")
	if err := os.WriteFile(passwordFile, []byte(password+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	port := freePort(t)
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", port)
	env := runtimeEnvironment(dataDir, port, passwordFile)
	first := startController(t, binary, repositoryRoot, env)
	waitForHTTP(t, baseURL+"/health/ready", http.StatusOK)
	client, csrfToken := processLogin(t, baseURL, password)
	waitForLampStatus(t, baseURL, client)
	healthcheck := exec.Command(binary, "healthcheck")
	healthcheck.Dir = filepath.Join(repositoryRoot, "docker-controller")
	healthcheck.Env = env
	if output, err := healthcheck.CombinedOutput(); err != nil {
		t.Fatalf("container healthcheck failed while lamp was offline: %v\n%s", err, output)
	}
	assertHTTP(t, baseURL+"/", http.StatusOK)
	assertHTTP(t, baseURL+"/static/favicon.png", http.StatusOK)

	var rows [][]int
	for hour := 0; hour < 24; hour++ {
		rows = append(rows, []int{hour, 0, 10 + hour, 20, 30, 0, 0, 0})
	}
	body, err := json.Marshal(map[string]any{
		"schedule": rows, "manual": []int{1, 2, 3, 0, 0, 0},
		"mode": "auto", "schedule_shift_minutes": 0, "active_preset": "audit-test",
	})
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, baseURL+"/api/push", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", baseURL)
	request.Header.Set("X-CSRF-Token", csrfToken)
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/push = %d", response.StatusCode)
	}
	state := fetchState(t, baseURL, client)
	if !state.ScheduleKnown || len(state.Schedule) != 24 || state.ActivePreset != "audit-test" {
		t.Fatalf("accepted schedule was not reflected in local state: %+v", state)
	}
	stopController(t, first)

	second := startController(t, binary, repositoryRoot, env)
	waitForHTTP(t, baseURL+"/health/ready", http.StatusOK)
	state = fetchState(t, baseURL, client)
	if !state.ScheduleKnown || len(state.Schedule) != 24 || state.ActivePreset != "audit-test" || state.Schedule[23][2] != 33 {
		t.Fatalf("persisted schedule did not survive graceful process replacement: %+v", state)
	}
	stopController(t, second)
}

type uiState struct {
	ScheduleKnown bool    `json:"schedule_known"`
	Schedule      [][]int `json:"schedule"`
	ActivePreset  string  `json:"active_preset"`
}

func fetchState(t *testing.T, baseURL string, client *http.Client) uiState {
	t.Helper()
	response, err := client.Get(baseURL + "/api/state")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/state = %d", response.StatusCode)
	}
	var state uiState
	if err := json.NewDecoder(response.Body).Decode(&state); err != nil {
		t.Fatal(err)
	}
	return state
}

func runtimeEnvironment(dataDir string, port int, passwordFile string) []string {
	values := map[string]string{
		"HTTP_HOST": "127.0.0.1", "HTTP_PORT": strconv.Itoa(port),
		"K7_HOST": "127.0.0.1", "K7_PORT": "1", "K7_CONNECT_TIMEOUT": "100ms",
		"DATA_DIR": dataDir, "TZ": "Europe/Lisbon", "LOG_LEVEL": "error",
		"SECURITY_MODE": "insecure-development", "TLS_CERT_FILE": "", "TLS_KEY_FILE": "",
		"ADMIN_PASSWORD_FILE": passwordFile,
	}
	env := make([]string, 0, len(os.Environ())+len(values))
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if _, replace := values[name]; !replace {
			env = append(env, entry)
		}
	}
	for key, value := range values {
		env = append(env, key+"="+value)
	}
	return env
}

func startController(t *testing.T, binary, repositoryRoot string, env []string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(binary)
	cmd.Dir = filepath.Join(repositoryRoot, "docker-controller")
	cmd.Env = env
	var output bytes.Buffer
	cmd.Stdout, cmd.Stderr = &output, &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	return cmd
}

func stopController(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("controller did not exit cleanly after SIGTERM: %v", err)
		}
	case <-time.After(18 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("controller did not shut down within 18 seconds")
	}
}

func waitForHTTP(t *testing.T, endpoint string, status int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		response, err := http.Get(endpoint)
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == status {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("%s did not become HTTP %d", endpoint, status)
}

func waitForLampStatus(t *testing.T, baseURL string, client *http.Client) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		response, err := client.Get(baseURL + "/api/controller/status")
		if err == nil {
			var status struct {
				Lamp struct {
					Connection string `json:"connection"`
				} `json:"lamp"`
			}
			decodeErr := json.NewDecoder(response.Body).Decode(&status)
			_ = response.Body.Close()
			if decodeErr == nil && status.Lamp.Connection == "disconnected" {
				return
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("lamp status did not report the expected offline connection")
}

func processLogin(t *testing.T, baseURL, password string) (*http.Client, string) {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second}
	body, err := json.Marshal(map[string]string{"password": password})
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, baseURL+"/auth/login", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", baseURL)
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("POST /auth/login = %d", response.StatusCode)
	}
	var result struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil || result.CSRFToken == "" {
		t.Fatalf("login did not return a CSRF token: %v", err)
	}
	return client, result.CSRFToken
}

func assertHTTP(t *testing.T, endpoint string, status int) {
	t.Helper()
	response, err := http.Get(endpoint)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != status {
		t.Fatalf("GET %s = %d, want %d", endpoint, response.StatusCode, status)
	}
}

func freePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	return port
}
