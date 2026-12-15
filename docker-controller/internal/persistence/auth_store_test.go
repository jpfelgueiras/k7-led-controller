package persistence

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
)

func TestAuthStateStoreRoundTripPrivateFileAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth-state.json")
	want := validAuthState()
	store := NewAuthStateStore(path)
	if err := store.SaveAuthState(context.Background(), want); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("auth state file mode = %04o, want 0600", info.Mode().Perm())
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(contents), "plaintext") || strings.Contains(string(contents), "updated_at") {
		t.Fatalf("auth file contains forbidden field or plaintext: %s", contents)
	}
	got, err := NewAuthStateStore(path).LoadAuthState(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.PasswordHash != want.PasswordHash || string(got.SessionKey) != string(want.SessionKey) {
		t.Fatalf("auth restart state mismatch: got %+v", got)
	}
}

func TestAuthStateStoreRejectsPlaintextMalformedAndFutureSchema(t *testing.T) {
	tests := []struct {
		name  string
		state contracts.SecuritySnapshot
	}{
		{name: "plaintext", state: contracts.SecuritySnapshot{SchemaVersion: authSchemaVersion, PasswordHash: "plaintext", SessionKey: make([]byte, authSessionKeyLen)}},
		{name: "wrong iteration count", state: contracts.SecuritySnapshot{SchemaVersion: authSchemaVersion, PasswordHash: strings.Replace(validAuthState().PasswordHash, "600000", "1", 1), SessionKey: make([]byte, authSessionKeyLen)}},
		{name: "short key", state: contracts.SecuritySnapshot{SchemaVersion: authSchemaVersion, PasswordHash: validAuthState().PasswordHash, SessionKey: make([]byte, 12)}},
		{name: "future schema", state: contracts.SecuritySnapshot{SchemaVersion: authSchemaVersion + 1, PasswordHash: validAuthState().PasswordHash, SessionKey: make([]byte, authSessionKeyLen)}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := NewAuthStateStore(filepath.Join(t.TempDir(), "auth.json")).SaveAuthState(context.Background(), test.state); err == nil {
				t.Fatal("invalid auth state was accepted")
			}
		})
	}
	path := filepath.Join(t.TempDir(), "auth.json")
	if err := os.WriteFile(path, []byte(`{"schema_version":99,"password_hash":"x","session_key":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewAuthStateStore(path).LoadAuthState(context.Background()); err == nil {
		t.Fatal("future persisted schema was accepted")
	}
	// This deliberately invalid plaintext-password fixture uses only zero bytes, never a secret.
	if err := os.WriteFile(path, []byte(`{"schema_version":1,"password_hash":"plaintext","session_key":"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewAuthStateStore(path).LoadAuthState(context.Background()); err == nil {
		t.Fatal("malformed persisted verifier was accepted")
	}
}

func TestAuthStateStoreFailedSavePreservesPreviousState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "auth.json")
	store := NewAuthStateStore(path)
	previous := validAuthState()
	if err := store.SaveAuthState(context.Background(), previous); err != nil {
		t.Fatal(err)
	}
	if err := atomicReplace(path, []byte("new"), replaceOpsWithDirSyncFailure(3)); err == nil {
		t.Fatal("directory sync failure was reported as success")
	}
	got, err := store.LoadAuthState(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.PasswordHash != previous.PasswordHash || string(got.SessionKey) != string(previous.SessionKey) {
		t.Fatal("failed replacement did not recover previous auth state")
	}
}

func TestAuthStateSchemaContainsOnlyAllowedFields(t *testing.T) {
	data, err := json.Marshal(authStateFile{SchemaVersion: 1, PasswordHash: validAuthState().PasswordHash, SessionKey: validAuthState().SessionKey})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if len(fields) != 3 || fields["password"] != nil || fields["updated_at"] != nil {
		t.Fatalf("unexpected auth persistence fields: %s", data)
	}
}

func validAuthState() contracts.SecuritySnapshot {
	salt := base64.RawURLEncoding.EncodeToString(make([]byte, 16))
	derived := base64.RawURLEncoding.EncodeToString(make([]byte, 32))
	return contracts.SecuritySnapshot{
		SchemaVersion: authSchemaVersion,
		PasswordHash:  "$pbkdf2-sha256$600000$" + salt + "$" + derived,
		SessionKey:    []byte("0123456789abcdef0123456789abcdef"),
	}
}
