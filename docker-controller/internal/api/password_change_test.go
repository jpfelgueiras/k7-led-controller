package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/persistence"
)

func changeRequest(s *Server, current, next string) *http.Request {
	return requestFor(s, "POST", "/auth/password", []byte(fmt.Sprintf(`{"current_password":%q,"new_password":%q}`, current, next)), true)
}

func passwordLogin(s *Server, password string) *http.Request {
	return requestFor(s, "POST", "/auth/login", []byte(fmt.Sprintf(`{"password":%q}`, password)), false)
}

func TestPasswordChangeRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	store := persistence.NewAuthStateStore(path)
	if err := store.SaveAuthState(context.Background(), testAuthSnapshot(t)); err != nil {
		t.Fatal(err)
	}
	s := newSecurityTestServer(t, contracts.SecurityStandalone, store, &fakeServices{}, nil)
	other := requestFor(s, "GET", "/auth/csrf", nil, true)
	change := changeRequest(s, testPassword, "replacement")
	caller := requestFor(s, "GET", "/auth/csrf", nil, false)
	caller.Header.Set("Cookie", change.Header.Get("Cookie"))
	res := performRequest(s, change)
	if res.Code != 200 || len(res.Result().Cookies()) != 1 || res.Result().Cookies()[0].MaxAge >= 0 {
		t.Fatalf("change: %d %s", res.Code, res.Body)
	}
	for _, server := range []*Server{s, newSecurityTestServer(t, contracts.SecurityStandalone, persistence.NewAuthStateStore(path), &fakeServices{}, nil)} {
		for _, req := range []*http.Request{caller, other, passwordLogin(server, testPassword)} {
			if got := performRequest(server, req).Code; got != 401 {
				t.Fatalf("old session or password accepted: %d", got)
			}
		}
		if got := performRequest(server, passwordLogin(server, "replacement")).Code; got != 200 {
			t.Fatalf("replacement login: %d", got)
		}
	}
}

func TestPasswordChangeRejected(t *testing.T) {
	store := newMemoryAuthStore(t)
	s := newSecurityTestServer(t, contracts.SecurityStandalone, store, &fakeServices{}, nil)
	check := func(req *http.Request, want int) {
		t.Helper()
		if got := performRequest(s, req).Code; got != want {
			t.Fatalf("got %d want %d", got, want)
		}
	}
	req := changeRequest(s, testPassword, "next")
	req.Header.Del("Cookie")
	check(req, 401)
	req = changeRequest(s, testPassword, "next")
	req.Header.Del(csrfHeaderName)
	check(req, 403)
	req = changeRequest(s, testPassword, "next")
	req.Header.Del("Content-Type")
	check(req, 415)
	check(changeRequest(s, testPassword, strings.Repeat("x", maxLoginPasswordBytes+1)), 400)
	before := requestFor(s, "GET", "/auth/csrf", nil, true)
	check(changeRequest(s, "incorrect", "next"), 403)
	store.err = errors.New("write failed")
	check(changeRequest(s, testPassword, "next"), 503)
	check(before, 200)
	check(passwordLogin(s, testPassword), 200)
}

func TestPasswordChangeConcurrent(t *testing.T) {
	for _, login := range []bool{false, true} {
		t.Run(fmt.Sprintf("staleLogin=%t", login), func(t *testing.T) {
			s := newSecurityTestServer(t, contracts.SecurityStandalone, nil, &fakeServices{}, nil)
			stale := changeRequest(s, testPassword, "stale")
			want := 409
			if login {
				stale = passwordLogin(s, testPassword)
				want = 401
			}
			started, release := make(chan struct{}), make(chan struct{})
			first := true
			s.security.verifyPassword = func(_ string, p []byte) bool {
				if first {
					first = false
					close(started)
					<-release
				}
				return string(p) == testPassword
			}
			done := make(chan int, 1)
			go func() { done <- performRequest(s, stale).Code }()
			select {
			case <-started:
			case code := <-done:
				t.Fatalf("verification skipped: %d", code)
			}
			winner := performRequest(s, changeRequest(s, testPassword, "winner"))
			close(release)
			if code := <-done; winner.Code != 200 || code != want {
				t.Fatalf("winner %d stale %d", winner.Code, code)
			}
			s.security.verifyPassword = checkPassword
			if performRequest(s, passwordLogin(s, "winner")).Code != 200 {
				t.Fatal("winner lost")
			}
		})
	}
}

func TestPasswordChangeSharesLoginLimits(t *testing.T) {
	s := newSecurityTestServer(t, contracts.SecurityStandalone, nil, &fakeServices{}, nil)
	s.security.verifyPassword = func(string, []byte) bool { t.Fatal("unexpected verification"); return false }
	for _, budget := range []*loginWorkBudget{{active: maxConcurrentPasswordChecks, tokens: 10}, {tokens: 1}} {
		budget.updated = s.security.now()
		s.security.workBudget = budget
		res := performRequest(s, changeRequest(s, testPassword, "next"))
		if res.Code != 429 || res.Header().Get("Retry-After") == "" {
			t.Fatalf("work limit: %d", res.Code)
		}
	}
	s.security.workBudget = newLoginWorkBudget(s.security.now())
	s.security.limiter.buckets["127.0.0.1"] = loginBucket{updated: s.security.now(), lastSeen: s.security.now()}
	if performRequest(s, changeRequest(s, testPassword, "next")).Code != 429 {
		t.Fatal("source limit bypassed")
	}
}
