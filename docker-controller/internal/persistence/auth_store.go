package persistence

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
)

const (
	authSchemaVersion      = 1
	authSessionKeyLen      = 32
	passwordHashIterations = 600000
)

// AuthStateStore stores only the self-describing password verifier and
// session-signing key. It deliberately omits plaintext credentials and the
// transient UpdatedAt field from the persisted schema.
type AuthStateStore struct {
	path string
	mu   sync.Mutex
}

func NewAuthStateStore(path string) *AuthStateStore {
	return &AuthStateStore{path: path}
}

type authStateFile struct {
	SchemaVersion uint32 `json:"schema_version"`
	PasswordHash  string `json:"password_hash"`
	SessionKey    []byte `json:"session_key"`
}

func (s *AuthStateStore) LoadAuthState(ctx context.Context) (contracts.SecuritySnapshot, error) {
	if err := ctx.Err(); err != nil {
		return contracts.SecuritySnapshot{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := validatePersistentFile(s.path); err != nil {
		return contracts.SecuritySnapshot{}, err
	}
	b, err := os.ReadFile(s.path)
	if err != nil {
		return contracts.SecuritySnapshot{}, err
	}
	var state authStateFile
	if err := json.Unmarshal(b, &state); err != nil {
		return contracts.SecuritySnapshot{}, fmt.Errorf("decode auth state: %w", err)
	}
	if state.SchemaVersion != authSchemaVersion {
		return contracts.SecuritySnapshot{}, fmt.Errorf("unsupported auth state schema %d", state.SchemaVersion)
	}
	result := contracts.SecuritySnapshot{SchemaVersion: state.SchemaVersion, PasswordHash: state.PasswordHash, SessionKey: state.SessionKey}
	if err := validateAuthState(result); err != nil {
		return contracts.SecuritySnapshot{}, fmt.Errorf("invalid auth state: %w", err)
	}
	return result, nil
}

func (s *AuthStateStore) SaveAuthState(ctx context.Context, state contracts.SecuritySnapshot) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateAuthState(state); err != nil {
		return fmt.Errorf("refuse invalid auth state: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := validatePersistentFile(s.path); err != nil {
		return err
	}
	data, err := json.MarshalIndent(authStateFile{
		SchemaVersion: authSchemaVersion,
		PasswordHash:  state.PasswordHash,
		SessionKey:    state.SessionKey,
	}, "", "  ")
	if err != nil {
		return err
	}
	return atomicReplace(s.path, append(data, '\n'), systemAtomicOps())
}

func validateAuthState(state contracts.SecuritySnapshot) error {
	if state.SchemaVersion != authSchemaVersion {
		return fmt.Errorf("schema version must be %d", authSchemaVersion)
	}
	if err := validatePasswordVerifier(state.PasswordHash); err != nil {
		return err
	}
	if len(state.SessionKey) != authSessionKeyLen {
		return fmt.Errorf("session key must contain exactly %d bytes", authSessionKeyLen)
	}
	return nil
}

func validatePasswordVerifier(value string) error {
	const prefix = "$pbkdf2-sha256$"
	if len(value) < len(prefix) || value[:len(prefix)] != prefix {
		return fmt.Errorf("password verifier must use the documented PBKDF2-SHA256 envelope")
	}
	parts := splitVerifier(value)
	if len(parts) != 5 || parts[0] != "" || parts[1] != "pbkdf2-sha256" || parts[2] != fmt.Sprint(passwordHashIterations) {
		return fmt.Errorf("password verifier has unsupported algorithm or parameters")
	}
	salt, err := decodeCanonicalBase64URL(parts[3])
	if err != nil || len(salt) != 16 {
		return fmt.Errorf("password verifier salt must be unpadded base64url encoding of 16 bytes")
	}
	derived, err := decodeCanonicalBase64URL(parts[4])
	if err != nil || len(derived) != 32 {
		return fmt.Errorf("password verifier derived key must be unpadded base64url encoding of 32 bytes")
	}
	return nil
}

func splitVerifier(value string) []string {
	parts := make([]string, 0, 5)
	start := 0
	for i := 0; i < len(value); i++ {
		if value[i] == '$' {
			parts = append(parts, value[start:i])
			start = i + 1
		}
	}
	parts = append(parts, value[start:])
	return parts
}

func decodeCanonicalBase64URL(value string) ([]byte, error) {
	if value == "" {
		return nil, errors.New("empty base64url value")
	}
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || base64.RawURLEncoding.EncodeToString(decoded) != value {
		return nil, errors.New("invalid canonical unpadded base64url value")
	}
	return decoded, nil
}
