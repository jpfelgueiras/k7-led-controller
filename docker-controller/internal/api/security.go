package api

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
)

const (
	maxConcurrentAPIHandlers = 32
	maxRequestBodyBytes      = 1 << 20
	maxLoginPasswordBytes    = 1024
	csrfHeaderName           = "X-CSRF-Token"
	sessionCookieName        = "__Host-k7_session"
	devSessionCookieName     = "k7_session_dev"
	passwordHashIterations   = 600_000
	sessionDuration          = 12 * time.Hour
	loginBurst               = 5
	loginRefillPerMinute     = 10
	maxLoginSources          = 4096
	// One API instance can run at most two expensive password derivations at
	// once. Its global token bucket allows ten derivations immediately, then
	// refills at thirty derivations per minute, regardless of client source.
	maxConcurrentPasswordChecks = 2
	globalLoginBurst            = 10
	globalLoginRefillPerMinute  = 30
	authSchemaVersion           = 1
)

// SecurityOptions supplies already-validated runtime settings. BootstrapPassword
// is used only when AuthStateStore has no credential state; it is never retained
// after initialization. ListenHost is required in insecure-development mode.
type SecurityOptions struct {
	Mode              contracts.SecurityMode
	TLSActive         bool
	ListenHost        net.IP
	TrustedProxyCIDRs []string
	BootstrapPassword string
	AuthStateStore    contracts.AuthStateStore
}

type sessionClaims struct {
	Version   uint8  `json:"v"`
	ExpiresAt int64  `json:"e"`
	CSRF      string `json:"c"`
	Nonce     string `json:"n"`
}

type securityManager struct {
	mode           contracts.SecurityMode
	tlsActive      bool
	passwordHash   string
	sessionKey     []byte
	authStore      contracts.AuthStateStore
	proxies        []netip.Prefix
	limiter        *loginLimiter
	workBudget     *loginWorkBudget
	verifyPassword func(encoded string, password []byte) bool
	now            func() time.Time

	keyMu sync.RWMutex
}

func newSecurityManager(options SecurityOptions) (*securityManager, error) {
	if options.AuthStateStore == nil {
		return nil, errors.New("API authentication state store is required")
	}
	switch options.Mode {
	case contracts.SecurityStandalone:
		if !options.TLSActive {
			return nil, errors.New("standalone API mode requires HTTPS")
		}
	case contracts.SecurityTrustedProxy:
		if !options.TLSActive {
			return nil, errors.New("trusted-proxy API mode requires externally terminated HTTPS")
		}
	case contracts.SecurityInsecureDevelopment:
		if options.TLSActive || len(options.ListenHost) == 0 || !options.ListenHost.IsLoopback() {
			return nil, errors.New("insecure-development API mode requires an explicit loopback HTTP bind")
		}
	default:
		return nil, errors.New("API security mode must be standalone, trusted-proxy, or insecure-development")
	}

	proxies := make([]netip.Prefix, 0, len(options.TrustedProxyCIDRs))
	if options.Mode == contracts.SecurityTrustedProxy {
		if len(options.TrustedProxyCIDRs) == 0 {
			return nil, errors.New("trusted-proxy API mode requires trusted proxy CIDRs")
		}
		for _, raw := range options.TrustedProxyCIDRs {
			prefix, err := netip.ParsePrefix(strings.TrimSpace(raw))
			if err != nil {
				return nil, fmt.Errorf("invalid trusted proxy CIDR")
			}
			proxies = append(proxies, prefix.Masked())
		}
	} else if len(options.TrustedProxyCIDRs) != 0 {
		return nil, errors.New("trusted proxy CIDRs are only valid in trusted-proxy mode")
	}

	state, err := options.AuthStateStore.LoadAuthState(context.Background())
	missing := errors.Is(err, errAuthStateNotFound) || errors.Is(err, os.ErrNotExist)
	if err != nil && !missing {
		return nil, errors.New("load API authentication state")
	}
	if missing {
		if options.BootstrapPassword == "" {
			return nil, errors.New("administrator bootstrap secret is required for initial setup")
		}
		state, err = makeAuthSnapshot(options.BootstrapPassword, time.Now())
		if err != nil {
			return nil, errors.New("initialize API authentication state")
		}
		if err := options.AuthStateStore.SaveAuthState(context.Background(), state); err != nil {
			return nil, errors.New("save API authentication state")
		}
	} else if err == nil && state.SchemaVersion == 0 && state.PasswordHash == "" && len(state.SessionKey) == 0 {
		if options.BootstrapPassword == "" {
			return nil, errors.New("administrator bootstrap secret is required for initial setup")
		}
		state, err = makeAuthSnapshot(options.BootstrapPassword, time.Now())
		if err != nil {
			return nil, errors.New("initialize API authentication state")
		}
		if err := options.AuthStateStore.SaveAuthState(context.Background(), state); err != nil {
			return nil, errors.New("save API authentication state")
		}
	} else if err != nil {
		return nil, errors.New("load API authentication state")
	}
	if state.SchemaVersion != authSchemaVersion || len(state.SessionKey) != 32 || !validPasswordHash(state.PasswordHash) {
		return nil, errors.New("API authentication state is invalid")
	}
	now := time.Now
	return &securityManager{
		mode: options.Mode, tlsActive: options.TLSActive,
		passwordHash: state.PasswordHash,
		sessionKey:   append([]byte(nil), state.SessionKey...),
		authStore:    options.AuthStateStore,
		proxies:      proxies, limiter: newLoginLimiter(), workBudget: newLoginWorkBudget(now()),
		verifyPassword: checkPassword, now: now,
	}, nil
}

// errAuthStateNotFound is the store's portable missing-state signal. Stores may
// return os.ErrNotExist; errors.Is is retained via the wrapped chain.
var errAuthStateNotFound = errors.New("auth state not found")

func makeAuthSnapshot(password string, now time.Time) (contracts.SecuritySnapshot, error) {
	if len(password) == 0 || len(password) > maxLoginPasswordBytes {
		return contracts.SecuritySnapshot{}, errors.New("invalid bootstrap secret length")
	}
	salt := make([]byte, 16)
	key := make([]byte, 32)
	if _, err := rand.Read(salt); err != nil {
		return contracts.SecuritySnapshot{}, err
	}
	if _, err := rand.Read(key); err != nil {
		return contracts.SecuritySnapshot{}, err
	}
	return contracts.SecuritySnapshot{
		SchemaVersion: authSchemaVersion,
		PasswordHash:  formatPasswordHash([]byte(password), salt),
		SessionKey:    key,
		UpdatedAt:     now.UTC(),
	}, nil
}

func formatPasswordHash(password, salt []byte) string {
	derived := pbkdf2SHA256(password, salt, passwordHashIterations, 32)
	encode := base64.RawURLEncoding.EncodeToString
	return fmt.Sprintf("$pbkdf2-sha256$%d$%s$%s", passwordHashIterations, encode(salt), encode(derived))
}

func validPasswordHash(encoded string) bool {
	_, _, ok := parsePasswordHash(encoded)
	return ok
}

func parsePasswordHash(encoded string) (int, []byte, bool) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 5 || parts[0] != "" || parts[1] != "pbkdf2-sha256" {
		return 0, nil, false
	}
	iterations, err := strconv.Atoi(parts[2])
	if err != nil || iterations != passwordHashIterations {
		return 0, nil, false
	}
	salt, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil || len(salt) != 16 {
		return 0, nil, false
	}
	derived, err := base64.RawURLEncoding.DecodeString(parts[4])
	if err != nil || len(derived) != 32 {
		return 0, nil, false
	}
	return iterations, append(append([]byte(nil), salt...), derived...), true
}

func checkPassword(encoded string, password []byte) bool {
	iterations, material, ok := parsePasswordHash(encoded)
	if !ok {
		return false
	}
	salt, expected := material[:16], material[16:]
	actual := pbkdf2SHA256(password, salt, iterations, len(expected))
	return subtle.ConstantTimeCompare(actual, expected) == 1
}

func pbkdf2SHA256(password, salt []byte, iterations, keyLen int) []byte {
	const hashLen = 32
	blocks := (keyLen + hashLen - 1) / hashLen
	result := make([]byte, 0, blocks*hashLen)
	for block := 1; block <= blocks; block++ {
		mac := hmac.New(sha256.New, password)
		_, _ = mac.Write(salt)
		var index [4]byte
		binary.BigEndian.PutUint32(index[:], uint32(block))
		_, _ = mac.Write(index[:])
		u := mac.Sum(nil)
		accumulated := append([]byte(nil), u...)
		for iteration := 1; iteration < iterations; iteration++ {
			mac = hmac.New(sha256.New, password)
			_, _ = mac.Write(u)
			u = mac.Sum(u[:0])
			for i := range accumulated {
				accumulated[i] ^= u[i]
			}
		}
		result = append(result, accumulated...)
	}
	return result[:keyLen]
}

func (s *securityManager) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if !s.allowPasswordAttempt(w, r) {
		return
	}
	if err := s.validateOrigin(r); err != nil {
		writeError(w, http.StatusForbidden, "Origin rejected")
		return
	}
	if !hasJSONContentType(r) {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	if r.ContentLength > maxRequestBodyBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "Request body too large")
		return
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBodyBytes+1))
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "Request body too large")
		} else {
			writeError(w, http.StatusBadRequest, "Bad JSON")
		}
		return
	}
	if len(data) > maxRequestBodyBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "Request body too large")
		return
	}
	var credentials struct {
		Password string `json:"password"`
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&credentials) != nil || credentials.Password == "" || len(credentials.Password) > maxLoginPasswordBytes {
		writeError(w, http.StatusUnauthorized, "Authentication failed")
		return
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		writeError(w, http.StatusUnauthorized, "Authentication failed")
		return
	}
	if !s.startPasswordWork(w, 1) {
		return
	}
	defer s.workBudget.Finish()
	hash := s.currentPasswordHash()
	if !s.verifyPassword(hash, []byte(credentials.Password)) {
		writeError(w, http.StatusUnauthorized, "Authentication failed")
		return
	}
	token, claims, err := s.newSession(s.now().Add(sessionDuration))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Authentication unavailable")
		return
	}
	// A change during verification must never grant a session signed with
	// the replacement key. After signing, any later rotation revokes this token.
	if hash != s.currentPasswordHash() {
		writeError(w, http.StatusUnauthorized, "Authentication failed")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: s.cookieName(), Value: token, Path: "/", Expires: time.Unix(claims.ExpiresAt, 0),
		MaxAge: int(sessionDuration.Seconds()), HttpOnly: true, Secure: s.mode != contracts.SecurityInsecureDevelopment,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "csrf_token": claims.CSRF, "expires_at": time.Unix(claims.ExpiresAt, 0).UTC().Format(time.RFC3339)})
}

func (s *securityManager) allowPasswordAttempt(w http.ResponseWriter, r *http.Request) bool {
	clientIP, err := s.clientAddress(r)
	if err != nil {
		writeError(w, http.StatusForbidden, "Forbidden")
		return false
	}
	if !s.limiter.Allow(clientIP.String(), s.now()) {
		w.Header().Set("Retry-After", "6")
		writeError(w, http.StatusTooManyRequests, "Too many authentication attempts")
		return false
	}
	return true
}

func (s *securityManager) startPasswordWork(w http.ResponseWriter, cost int) bool {
	if s.workBudget == nil || s.verifyPassword == nil {
		writeError(w, http.StatusServiceUnavailable, "Authentication unavailable")
		return false
	}
	if ok, retryAfter := s.workBudget.TryStart(s.now(), cost); !ok {
		w.Header().Set("Retry-After", retryAfterHeader(retryAfter))
		writeError(w, http.StatusTooManyRequests, "Too many authentication attempts")
		return false
	}
	return true
}

func (s *securityManager) currentPasswordHash() string {
	s.keyMu.RLock()
	defer s.keyMu.RUnlock()
	return s.passwordHash
}

func (s *securityManager) changePassword(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	if !hasJSONContentType(r) {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/json")
		return
	}
	if !s.allowPasswordAttempt(w, r) {
		return
	}
	var input struct {
		Current string `json:"current_password"`
		New     string `json:"new_password"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF ||
		len(input.Current) == 0 || len(input.Current) > maxLoginPasswordBytes ||
		len(input.New) == 0 || len(input.New) > maxLoginPasswordBytes {
		writeError(w, http.StatusBadRequest, "Enter both passwords (up to 1024 bytes each).")
		return
	}
	if input.Current == input.New {
		writeError(w, http.StatusBadRequest, "Choose a different new password.")
		return
	}
	// Reserve both derivations up front, running sequentially in one slot.
	if !s.startPasswordWork(w, 2) {
		return
	}
	defer s.workBudget.Finish()
	hash := s.currentPasswordHash()
	if !s.verifyPassword(hash, []byte(input.Current)) {
		writeError(w, http.StatusForbidden, "Current password is incorrect.")
		return
	}
	state, err := makeAuthSnapshot(input.New, s.now())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Password change unavailable.")
		return
	}
	defer clear(state.SessionKey)
	if err = s.commitPasswordChange(r, hash, state); errors.Is(err, errStaleSession) {
		writeError(w, http.StatusConflict, "Session changed. Sign in again.")
		return
	} else if err != nil {
		writeError(w, http.StatusServiceUnavailable, "Could not save password. Try again.")
		return
	}
	s.clearCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

var errStaleSession = errors.New("session changed during password verification")

func (s *securityManager) commitPasswordChange(r *http.Request, hash string, state contracts.SecuritySnapshot) error {
	s.keyMu.Lock()
	defer s.keyMu.Unlock()
	// Recheck the original cookie under the commit lock. Logout or a
	// competing change may have rotated the key since middleware ran.
	if _, err := s.authenticateWithKey(r, s.sessionKey); err != nil || hash != s.passwordHash {
		return errStaleSession
	}
	return s.saveAuthLocked(state)
}

func (s *Server) csrf(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w, http.MethodGet)
		return
	}
	claims, err := s.security.authenticateRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"csrf_token": claims.CSRF})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w, http.MethodPost)
		return
	}
	claims, err := s.security.authenticateRequest(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	if err := s.security.validateOrigin(r); err != nil || !constantStringEqual(r.Header.Get(csrfHeaderName), claims.CSRF) {
		writeError(w, http.StatusForbidden, "CSRF validation failed")
		return
	}
	if err := s.security.rotateSessionKey(); err != nil {
		writeError(w, http.StatusServiceUnavailable, "Session revocation unavailable")
		return
	}
	s.security.clearCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *securityManager) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: s.cookieName(), Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.mode != contracts.SecurityInsecureDevelopment, SameSite: http.SameSiteLaxMode})
}

func (s *securityManager) newSession(expires time.Time) (string, sessionClaims, error) {
	csrf := make([]byte, 32)
	nonce := make([]byte, 16)
	if _, err := rand.Read(csrf); err != nil {
		return "", sessionClaims{}, err
	}
	if _, err := rand.Read(nonce); err != nil {
		return "", sessionClaims{}, err
	}
	claims := sessionClaims{
		Version: 1, ExpiresAt: expires.Unix(),
		CSRF:  base64.RawURLEncoding.EncodeToString(csrf),
		Nonce: base64.RawURLEncoding.EncodeToString(nonce),
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", sessionClaims{}, err
	}
	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	key := s.currentSessionKey()
	mac := hmac.New(sha256.New, key)
	clear(key)
	_, _ = mac.Write([]byte(encodedPayload))
	token := encodedPayload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return token, claims, nil
}

func (s *securityManager) authenticateRequest(r *http.Request) (sessionClaims, error) {
	key := s.currentSessionKey()
	defer clear(key)
	return s.authenticateWithKey(r, key)
}

func (s *securityManager) authenticateWithKey(r *http.Request, key []byte) (sessionClaims, error) {
	var cookie *http.Cookie
	for _, candidate := range r.Cookies() {
		if candidate.Name == s.cookieName() {
			if cookie != nil {
				return sessionClaims{}, errors.New("duplicate session cookie")
			}
			cookie = candidate
		}
	}
	if cookie == nil || len(cookie.Value) > 4096 {
		return sessionClaims{}, errors.New("missing session")
	}
	parts := strings.Split(cookie.Value, ".")
	if len(parts) != 2 {
		return sessionClaims{}, errors.New("invalid session")
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return sessionClaims{}, errors.New("invalid session")
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(parts[0]))
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return sessionClaims{}, errors.New("invalid session")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return sessionClaims{}, errors.New("invalid session")
	}
	var claims sessionClaims
	if err := json.Unmarshal(payload, &claims); err != nil || claims.Version != 1 || claims.CSRF == "" || claims.Nonce == "" || claims.ExpiresAt <= s.now().Unix() {
		return sessionClaims{}, errors.New("expired session")
	}
	return claims, nil
}

func (s *securityManager) currentSessionKey() []byte {
	s.keyMu.RLock()
	defer s.keyMu.RUnlock()
	return append([]byte(nil), s.sessionKey...)
}

// rotateSessionKey persists the revocation before changing the in-memory key.
// This invalidates every session, including tokens copied before logout, across
// process restarts without persisting bearer tokens or a session table.
func (s *securityManager) rotateSessionKey() error {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return err
	}
	s.keyMu.Lock()
	defer s.keyMu.Unlock()
	state := contracts.SecuritySnapshot{
		SchemaVersion: authSchemaVersion,
		PasswordHash:  s.passwordHash,
		SessionKey:    key,
		UpdatedAt:     s.now().UTC(),
	}
	defer clear(key)
	return s.saveAuthLocked(state)
}

// Publish the verifier and signing key together only after atomic persistence.
func (s *securityManager) saveAuthLocked(state contracts.SecuritySnapshot) error {
	if err := s.authStore.SaveAuthState(context.Background(), state); err != nil {
		return err
	}
	clear(s.sessionKey)
	s.sessionKey = append([]byte(nil), state.SessionKey...)
	s.passwordHash = state.PasswordHash
	return nil
}

func (s *securityManager) cookieName() string {
	if s.mode == contracts.SecurityInsecureDevelopment {
		return devSessionCookieName
	}
	return sessionCookieName
}

func (s *securityManager) checkRequestPeer(r *http.Request) error {
	peer, err := requestPeerIP(r)
	if err != nil {
		return err
	}
	switch s.mode {
	case contracts.SecurityStandalone:
		if !s.tlsActive || r.TLS == nil {
			return errors.New("standalone requests require HTTPS")
		}
	case contracts.SecurityInsecureDevelopment:
		if r.TLS != nil || !peer.IsLoopback() {
			return errors.New("insecure-development requests must be loopback")
		}
	case contracts.SecurityTrustedProxy:
		if !s.isTrustedProxy(peer) {
			return errors.New("request peer is not a trusted proxy")
		}
		protoValues := r.Header.Values("X-Forwarded-Proto")
		if len(protoValues) != 1 || strings.TrimSpace(protoValues[0]) != "https" {
			return errors.New("trusted proxy must confirm external HTTPS")
		}
	}
	return nil
}

func (s *securityManager) clientAddress(r *http.Request) (netip.Addr, error) {
	peer, err := requestPeerIP(r)
	if err != nil {
		return netip.Addr{}, err
	}
	if s.mode != contracts.SecurityTrustedProxy {
		return peer, nil
	}
	if !s.isTrustedProxy(peer) {
		return netip.Addr{}, errors.New("request peer is not a trusted proxy")
	}
	values := r.Header.Values("X-Forwarded-For")
	if len(values) != 1 || strings.TrimSpace(values[0]) == "" {
		return netip.Addr{}, errors.New("trusted proxy did not supply a client address")
	}
	chain := strings.Split(values[0], ",")
	addrs := make([]netip.Addr, 0, len(chain))
	for _, value := range chain {
		addr, parseErr := netip.ParseAddr(strings.TrimSpace(value))
		if parseErr != nil {
			return netip.Addr{}, errors.New("invalid forwarded client address")
		}
		addrs = append(addrs, addr.Unmap())
	}
	client := peer
	for i := len(addrs) - 1; i >= 0 && s.isTrustedProxy(client); i-- {
		client = addrs[i]
	}
	return client, nil
}

func requestPeerIP(r *http.Request) (netip.Addr, error) {
	address := r.RemoteAddr
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	parsed, err := netip.ParseAddr(strings.Trim(host, "[]"))
	if err != nil {
		return netip.Addr{}, errors.New("invalid request peer")
	}
	return parsed.Unmap(), nil
}

func (s *securityManager) isTrustedProxy(address netip.Addr) bool {
	for _, prefix := range s.proxies {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}

func (s *securityManager) validateOrigin(r *http.Request) error {
	values := r.Header.Values("Origin")
	if len(values) != 1 || strings.TrimSpace(values[0]) == "" {
		return errors.New("Origin is required")
	}
	var expectedScheme, expectedHost string
	switch s.mode {
	case contracts.SecurityStandalone:
		expectedScheme, expectedHost = "https", r.Host
	case contracts.SecurityTrustedProxy:
		protoValues, hostValues := r.Header.Values("X-Forwarded-Proto"), r.Header.Values("X-Forwarded-Host")
		if len(protoValues) != 1 || strings.TrimSpace(protoValues[0]) != "https" || len(hostValues) != 1 || strings.TrimSpace(hostValues[0]) == "" || strings.Contains(hostValues[0], ",") {
			return errors.New("trusted proxy origin metadata is missing")
		}
		expectedScheme, expectedHost = "https", strings.TrimSpace(hostValues[0])
	case contracts.SecurityInsecureDevelopment:
		expectedScheme, expectedHost = "http", r.Host
	default:
		return errors.New("security mode unavailable")
	}
	if expectedHost == "" || strings.Contains(expectedHost, ",") {
		return errors.New("invalid host")
	}
	parsed, err := url.Parse(strings.TrimSpace(values[0]))
	if err != nil || parsed.Opaque != "" || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" || parsed.Fragment != "" || parsed.Host == "" {
		return errors.New("invalid Origin")
	}
	if !strings.EqualFold(parsed.Scheme, expectedScheme) || !strings.EqualFold(parsed.Host, expectedHost) {
		return errors.New("cross-origin request")
	}
	return nil
}

func (s *securityManager) status() *contracts.SecurityStatus {
	status := &contracts.SecurityStatus{Mode: s.mode, AuthenticationEnabled: true, TLSActive: s.tlsActive}
	if s.mode == contracts.SecurityInsecureDevelopment {
		status.Warning = "INSECURE DEVELOPMENT MODE: loopback-only HTTP; application authentication remains enabled."
	}
	return status
}

func constantStringEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func isProtectedPath(path string) bool {
	return path == "/api" || strings.HasPrefix(path, "/api/") || path == "/auth" || strings.HasPrefix(path, "/auth/")
}

func isHealthProbe(path string) bool {
	return path == "/health/live" || path == "/health/ready"
}

func isMutationMethod(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

func requiresJSONContentType(path, method string) bool {
	for _, route := range routes {
		if route.path == path && route.method == method && route.body != noBody {
			return true
		}
	}
	return false
}

func hasJSONContentType(r *http.Request) bool {
	values := r.Header.Values("Content-Type")
	if len(values) != 1 {
		return false
	}
	mediaType := strings.TrimSpace(strings.SplitN(values[0], ";", 2)[0])
	return strings.EqualFold(mediaType, "application/json")
}

type loginLimiter struct {
	mu      sync.Mutex
	buckets map[string]loginBucket
}

type loginBucket struct {
	tokens   float64
	updated  time.Time
	lastSeen time.Time
}

// loginWorkBudget bounds expensive password derivations independently of the
// source-address buckets. Its fixed state has no waiter queue: a full KDF
// budget rejects the request immediately, before password verification.
type loginWorkBudget struct {
	mu      sync.Mutex
	active  int
	tokens  float64
	updated time.Time
}

func newLoginWorkBudget(now time.Time) *loginWorkBudget {
	return &loginWorkBudget{tokens: globalLoginBurst, updated: now}
}

// TryStart atomically checks the global rate and concurrency budgets. It does
// not reserve a token when concurrency is already full, so rejected waiters
// cannot drain the work-rate budget while another verifier is running.
func (b *loginWorkBudget) TryStart(now time.Time, cost int) (bool, time.Duration) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.refill(now)
	if b.active >= maxConcurrentPasswordChecks {
		return false, time.Second
	}
	if b.tokens < float64(cost) {
		wait := time.Duration(float64(time.Minute) * (float64(cost) - b.tokens) / globalLoginRefillPerMinute)
		retryAfter := ((wait + time.Second - 1) / time.Second) * time.Second
		if retryAfter < time.Second {
			retryAfter = time.Second
		}
		return false, retryAfter
	}
	b.tokens -= float64(cost)
	b.active++
	return true, 0
}

func (b *loginWorkBudget) Finish() {
	b.mu.Lock()
	if b.active > 0 {
		b.active--
	}
	b.mu.Unlock()
}

func (b *loginWorkBudget) refill(now time.Time) {
	if elapsed := now.Sub(b.updated); elapsed > 0 {
		b.tokens += float64(elapsed) * globalLoginRefillPerMinute / float64(time.Minute)
		if b.tokens > globalLoginBurst {
			b.tokens = globalLoginBurst
		}
		b.updated = now
	}
}

func retryAfterHeader(delay time.Duration) string {
	seconds := int((delay + time.Second - 1) / time.Second)
	if seconds < 1 {
		seconds = 1
	}
	return strconv.Itoa(seconds)
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{buckets: make(map[string]loginBucket)}
}

func (l *loginLimiter) Allow(source string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for key, bucket := range l.buckets {
		if now.Sub(bucket.lastSeen) > time.Minute {
			delete(l.buckets, key)
		}
	}
	bucket, ok := l.buckets[source]
	if !ok {
		if len(l.buckets) >= maxLoginSources {
			oldest, oldestAt := "", now
			for key, candidate := range l.buckets {
				if oldest == "" || candidate.lastSeen.Before(oldestAt) {
					oldest, oldestAt = key, candidate.lastSeen
				}
			}
			delete(l.buckets, oldest)
		}
		bucket = loginBucket{tokens: loginBurst, updated: now, lastSeen: now}
	} else {
		elapsed := now.Sub(bucket.updated).Seconds()
		if elapsed > 0 {
			bucket.tokens += elapsed * loginRefillPerMinute / 60
			if bucket.tokens > loginBurst {
				bucket.tokens = loginBurst
			}
		}
		bucket.updated, bucket.lastSeen = now, now
	}
	allowed := bucket.tokens >= 1
	if allowed {
		bucket.tokens--
	}
	l.buckets[source] = bucket
	return allowed
}

// AuthStateMissing may be returned by an AuthStateStore when no credential
// state exists yet. The initial administrator secret is then hashed and saved.
var AuthStateMissing = errAuthStateNotFound
