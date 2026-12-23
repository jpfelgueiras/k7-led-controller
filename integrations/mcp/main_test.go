package main

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Run the server in a separate process with a shorter deadline for the timeout test.
func TestStdioProcess(t *testing.T) {
	if os.Getenv("K7_TEST_PROCESS") != "1" {
		return
	}
	c, err := configure()
	if err != nil {
		t.Fatal(err)
	}
	c.client.Timeout = time.Second
	if err := server(c, os.Getenv("K7_ALLOW_MASTER") == "1").Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		t.Fatal(err)
	}
	os.Exit(0)
}

type fixture struct {
	origin                string
	writes, logins, reads atomic.Int32
	previews              atomic.Int32
	untrusted             atomic.Bool
}

func (f *fixture) serve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method == "POST" && (r.Header.Get("Origin") != f.origin || r.Header.Get("Content-Type") != "application/json") {
		w.WriteHeader(403)
		return
	}
	if r.URL.Path == "/auth/login" && r.Method == "POST" {
		var credentials map[string]string
		if json.NewDecoder(r.Body).Decode(&credentials) != nil || credentials["password"] != "secret-password" {
			w.WriteHeader(401)
			return
		}
		f.logins.Add(1)
		http.SetCookie(w, &http.Cookie{Name: "__Host-k7_session", Value: "secret-cookie", Path: "/", Secure: true, HttpOnly: true})
		fmt.Fprint(w, `{"csrf_token":"secret-token"}`)
		return
	}
	cookie, err := r.Cookie("__Host-k7_session")
	if err != nil || cookie.Value != "secret-cookie" {
		w.WriteHeader(401)
		return
	}
	if r.Method == "POST" && r.URL.Path == "/api/master" {
		f.writes.Add(1)
		if r.Header.Get("X-CSRF-Token") != "secret-token" {
			w.WriteHeader(403)
			return
		}
		var input change
		if json.NewDecoder(r.Body).Decode(&input) != nil {
			w.WriteHeader(400)
			return
		}
		switch input.Value {
		case 1:
			w.WriteHeader(401)
		case 2:
			w.WriteHeader(409)
		case 3:
			select {
			case <-r.Context().Done():
			case <-time.After(3 * time.Second):
			}
		case 4:
			http.Redirect(w, r, "/api/master", 307)
		case 5:
			fmt.Fprint(w, `{"value":6}`)
			return
		case 6:
			w.WriteHeader(500)
		default:
			json.NewEncoder(w).Encode(input)
			return
		}
		fmt.Fprint(w, "secret-password secret-cookie secret-token")
		return
	}
	if f.reefResponse(w, r) {
		return
	}
	if r.Method != "GET" {
		w.WriteHeader(405)
		return
	}
	switch r.URL.Path {
	case "/api/controller/status":
		if f.reads.Add(1) == 1 {
			w.WriteHeader(401)
			return
		}
		fmt.Fprint(w, `{"lamp":{"connection":"disconnected","last_exchange_at":"2026-01-01T10:00:00Z","last_attempt_at":"2026-01-01T10:01:00Z","last_command":"read_all","last_error":"secret-cookie","acknowledgements_verified":false},"output":{"desired":[1,2,3,4,5,6],"last_attempted":[2,3,4,5,6,7],"unknown":true}}`)
	case "/api/capabilities":
		fmt.Fprint(w, `{"capabilities":{"smooth_ramp":true}}`)
	case "/api/master":
		fmt.Fprint(w, `{"value":75}`)
	case "/api/state":
		var rows [24][8]int
		for i := range rows {
			rows[i][0] = i
		}
		json.NewEncoder(w).Encode(map[string]any{"device": "k7pro", "schedule_known": true, "schedule_shift_minutes": 15, "schedule": rows})
	case "/api/ramp/status":
		fmt.Fprint(w, `{"active":false,"consent":false,"interval_minutes":5,"native_auto":true,"temporary_hour":0,"pending_hour":1,"attempts":3,"stopping":true,"recovery_pending":true,"conflict":"schedule changed"}`)
	default:
		w.WriteHeader(404)
	}
}

func launch(t *testing.T, allow string) (*mcp.ClientSession, *fixture, func()) {
	t.Helper()
	f := new(fixture)
	mock := httptest.NewUnstartedServer(http.HandlerFunc(f.serve))
	f.origin = "https://" + mock.Listener.Addr().String()
	mock.StartTLS()
	t.Cleanup(mock.Close)
	dir := t.TempDir()
	write := func(name string, b []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	ca := write("ca.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: mock.Certificate().Raw}))
	password := write("password", []byte("secret-password\n"))
	cmd := exec.Command(os.Args[0], "-test.run=^TestStdioProcess$")
	cmd.Env = append(os.Environ(), "K7_TEST_PROCESS=1", "K7_ORIGIN="+mock.URL, "K7_ALLOW_MASTER="+allow, "K7_CA_FILE="+ca, "K7_PASSWORD_FILE="+password)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.CommandTransport{Command: cmd}, nil)
	if err != nil {
		t.Fatal(err, stderr.String())
	}
	t.Cleanup(func() {
		session.Close()
		if strings.Contains(stderr.String(), "secret-") {
			t.Error("secret in diagnostics")
		}
	})
	return session, f, mock.Close
}

func invoke(t *testing.T, s *mcp.ClientSession, name string, args map[string]any, wantError bool, parts ...string) {
	t.Helper()
	result, err := s.CallTool(t.Context(), &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		if !wantError || len(parts) > 0 || strings.Contains(err.Error(), "secret-") {
			t.Fatalf("%s: unexpected RPC error", name)
		}
		return
	}
	raw, _ := json.Marshal(result)
	if bytes.Contains(raw, []byte("secret-")) {
		t.Fatal("secret in MCP result")
	}
	if result.IsError != wantError {
		t.Fatalf("%s: %s", name, raw)
	}
	for _, part := range parts {
		if !bytes.Contains(raw, []byte(part)) {
			t.Fatalf("missing %s in %s", part, raw)
		}
	}
}

func TestReadOnly(t *testing.T) {
	s, f, stop := launch(t, "")
	list, err := s.ListTools(t.Context(), nil)
	if err != nil || len(list.Tools) != 9 {
		t.Fatal(list, err)
	}
	for _, tool := range list.Tools {
		if !tool.Annotations.ReadOnlyHint || tool.InputSchema == nil || tool.OutputSchema == nil {
			t.Fatal(tool.Name)
		}
	}
	invoke(t, s, "set_master_brightness", map[string]any{"value": 1}, true)
	invoke(t, s, "controller_status", nil, false, "disconnected", "last_exchange_at", "10:00:00Z", "10:01:00Z", `"unknown":true`, `"last_attempted":[2,3,4,5,6,7]`, `"desired":[1,2,3,4,5,6]`)
	invoke(t, s, "capabilities", nil, false, "smooth_ramp")
	invoke(t, s, "configured_schedule", nil, false, "[23,0,0,0,0,0,0,0]", `"schedule_shift_minutes":15`)
	invoke(t, s, "ramp_status", nil, false, `"native_auto":true`, `"temporary_hour":0`, `"pending_hour":1`, `"attempts":3`, `"stopping":true`, `"recovery_pending":true`, "schedule changed")
	invoke(t, s, "master_brightness", nil, false, `"configured_value":75`)
	if f.logins.Load() != 2 || f.writes.Load() != 0 {
		t.Fatal("unexpected session or mutation count")
	}
	stop()
	invoke(t, s, "controller_status", nil, true, "controller unreachable")
}

func TestWrite(t *testing.T) {
	s, f, _ := launch(t, "1")
	list, err := s.ListTools(t.Context(), nil)
	if err != nil || len(list.Tools) != 10 {
		t.Fatal(list, err)
	}
	const name = "set_master_brightness"
	for _, tool := range list.Tools {
		if tool.Name == name && (tool.Annotations.ReadOnlyHint || !*tool.Annotations.DestructiveHint) {
			t.Fatal("missing write annotation")
		}
	}
	for _, args := range []map[string]any{{}, {"value": nil}, {"value": -1}, {"value": 201}, {"value": 1.5}, {"value": "20"}, {"value": false}, {"value": 10, "path": "/api/push"}} {
		invoke(t, s, name, args, true)
	}
	if f.logins.Load() != 0 || f.writes.Load() != 0 {
		t.Fatal("invalid input reached controller")
	}
	for i, v := range []int{0, 200, 1, 2, 3, 4, 5, 6} {
		args := map[string]any{"value": v}
		switch v {
		case 0, 200:
			invoke(t, s, name, args, false, fmt.Sprintf(`"configured_value":%d`, v), `"lamp_output_unknown":true`)
		case 1:
			invoke(t, s, name, args, true, "401")
		case 2:
			invoke(t, s, name, args, true, "rejected", "409")
		default:
			invoke(t, s, name, args, true, "uncertain")
		}
		if int(f.writes.Load()) != i+1 {
			t.Fatalf("expected one submission for %d", v)
		}
	}
}

func TestRequireVerifiedOrigin(t *testing.T) {
	t.Setenv("K7_CA_FILE", "")
	file := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(file, []byte("secret-password"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("K7_PASSWORD_FILE", file)
	for _, origin := range []string{"http://localhost", "https://user:secret-password@example.org", "https://localhost/api", "https://localhost?debug=1"} {
		t.Setenv("K7_ORIGIN", origin)
		if _, err := configure(); err == nil || strings.Contains(err.Error(), "secret-") {
			t.Fatal("unsafe origin handling")
		}
	}
	mock := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("untrusted server received request") }))
	defer mock.Close()
	t.Setenv("K7_ORIGIN", mock.URL)
	c, err := configure()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.brightness(t.Context(), nil); err == nil || !strings.Contains(err.Error(), "TLS") {
		t.Fatal("expected verification failure")
	}
}
