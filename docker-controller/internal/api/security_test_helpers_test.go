package api

import (
	"context"
	"net"
	"net/http"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
)

const testPassword = "test-administrator-secret"

var (
	testAuthOnce  sync.Once
	testAuthState contracts.SecuritySnapshot
	testAuthErr   error
)

type memoryAuthStore struct {
	mu      sync.Mutex
	state   contracts.SecuritySnapshot
	missing bool
	err     error
}

func newMemoryAuthStore(t *testing.T) *memoryAuthStore {
	if t != nil {
		t.Helper()
	}
	return &memoryAuthStore{state: testAuthSnapshot(t)}
}

func testAuthSnapshot(t *testing.T) contracts.SecuritySnapshot {
	testAuthOnce.Do(func() {
		testAuthState, testAuthErr = makeAuthSnapshot(testPassword, time.Unix(1_700_000_000, 0))
	})
	if testAuthErr != nil {
		if t != nil {
			t.Fatalf("make test auth state: %v", testAuthErr)
		}
		panic(testAuthErr)
	}
	return cloneSecuritySnapshot(testAuthState)
}

func newMissingMemoryAuthStore() *memoryAuthStore {
	return &memoryAuthStore{missing: true}
}

func (s *memoryAuthStore) LoadAuthState(context.Context) (contracts.SecuritySnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return contracts.SecuritySnapshot{}, s.err
	}
	if s.missing {
		return contracts.SecuritySnapshot{}, os.ErrNotExist
	}
	return cloneSecuritySnapshot(s.state), nil
}

func (s *memoryAuthStore) SaveAuthState(_ context.Context, state contracts.SecuritySnapshot) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	s.state = cloneSecuritySnapshot(state)
	s.missing = false
	return nil
}

func (s *memoryAuthStore) snapshot() contracts.SecuritySnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneSecuritySnapshot(s.state)
}

func cloneSecuritySnapshot(state contracts.SecuritySnapshot) contracts.SecuritySnapshot {
	state.SessionKey = append([]byte(nil), state.SessionKey...)
	return state
}

func newAuthenticatedTestHandler(options Options) http.Handler {
	store := &memoryAuthStore{state: testAuthSnapshot(nil)}
	options.Security = &SecurityOptions{
		Mode:           contracts.SecurityInsecureDevelopment,
		ListenHost:     net.ParseIP("127.0.0.1"),
		AuthStateStore: store,
	}
	handler, err := NewWithError(options)
	if err != nil {
		panic(err)
	}
	server := handler.(*Server)
	token, claims, err := server.security.newSession(time.Now().Add(sessionDuration))
	if err != nil {
		panic(err)
	}
	return &authenticatedTestHandler{next: handler, token: token, csrf: claims.CSRF}
}

type authenticatedTestHandler struct {
	next  http.Handler
	token string
	csrf  string
}

func (h *authenticatedTestHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	request := r.Clone(r.Context())
	request.RemoteAddr = "127.0.0.1:12345"
	request.Header = r.Header.Clone()
	request.AddCookie(&http.Cookie{Name: devSessionCookieName, Value: h.token})
	if isProtectedPath(request.URL.Path) {
		if request.Host == "" {
			request.Host = "127.0.0.1:8080"
		}
		if isMutationMethod(request.Method) {
			request.Header.Set("Origin", "http://"+request.Host)
			request.Header.Set(csrfHeaderName, h.csrf)
		}
		if requiresJSONContentType(request.URL.Path, request.Method) {
			request.Header.Set("Content-Type", "application/json")
		}
	}
	h.next.ServeHTTP(w, request)
}
