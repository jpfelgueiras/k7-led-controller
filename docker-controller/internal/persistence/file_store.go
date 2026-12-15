// Package persistence provides atomic file-backed controller snapshots.
package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"syscall"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

const currentSchema = 1

type FileStore struct {
	path string
	mu   sync.Mutex
}

func NewFileStore(path string) *FileStore { return &FileStore{path: path} }

func (s *FileStore) Load(ctx context.Context) (domain.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return domain.Snapshot{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := validatePersistentFile(s.path); err != nil {
		return domain.Snapshot{}, err
	}
	b, err := os.ReadFile(s.path)
	if err != nil {
		return domain.Snapshot{}, err
	}
	var snapshot domain.Snapshot
	var header struct {
		SchemaVersion *uint32 `json:"schema_version"`
	}
	if err := json.Unmarshal(b, &header); err != nil {
		return domain.Snapshot{}, fmt.Errorf("decode controller snapshot header: %w", err)
	}
	if err := json.Unmarshal(b, &snapshot); err != nil {
		return domain.Snapshot{}, fmt.Errorf("decode controller snapshot: %w", err)
	}
	if snapshot.SchemaVersion > currentSchema {
		return domain.Snapshot{}, fmt.Errorf("unsupported controller snapshot schema %d", snapshot.SchemaVersion)
	}
	if header.SchemaVersion == nil || *header.SchemaVersion == 0 {
		// Pre-versioned snapshots already contained a complete 24-point
		// schedule. Treat them as known and migrate atomically on next save.
		snapshot.SchemaVersion = currentSchema
		snapshot.ScheduleKnown = true
		if snapshot.Runtime.ManualOutput != nil {
			snapshot.ManualChannels = *snapshot.Runtime.ManualOutput
		}
	}
	if err := snapshot.Config.Validate(); err != nil {
		return domain.Snapshot{}, fmt.Errorf("invalid persisted controller configuration: %w", err)
	}
	if err := validateRuntime(snapshot.Runtime); err != nil {
		return domain.Snapshot{}, fmt.Errorf("invalid persisted runtime state: %w", err)
	}
	return snapshot, nil
}

func (s *FileStore) Save(ctx context.Context, snapshot domain.Snapshot) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := snapshot.Config.Validate(); err != nil {
		return fmt.Errorf("refuse invalid controller snapshot: %w", err)
	}
	if err := validateRuntime(snapshot.Runtime); err != nil {
		return fmt.Errorf("refuse invalid runtime state: %w", err)
	}
	snapshot.SchemaVersion = currentSchema
	b, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := validatePersistentFile(s.path); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return atomicReplace(s.path, append(b, '\n'), systemAtomicOps())
}

func validatePersistentFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("inspect persistence file %q: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("persistence file %q must be a regular non-symlink file", path)
	}
	if info.Mode().Perm() != 0o600 {
		return fmt.Errorf("persistence file %q must have mode 0600 (got %04o)", path, info.Mode().Perm())
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || uint32(stat.Uid) != uint32(os.Geteuid()) {
		return fmt.Errorf("persistence file %q must be owned by effective uid %d", path, os.Geteuid())
	}
	return nil
}

func IsMissing(err error) bool { return errors.Is(err, fs.ErrNotExist) }

func validateRuntime(state domain.RuntimeState) error {
	if state.ManualOutput != nil {
		if err := state.ManualOutput.Validate(); err != nil {
			return err
		}
	}
	if state.TimedMode != nil {
		m := state.TimedMode
		if (m.Kind != domain.ModeFeed && m.Kind != domain.ModeMaintenance) || m.Intensity == 0 || m.Intensity > domain.MaxBrightness || m.StartedAt.IsZero() || !m.ExpiresAt.After(m.StartedAt) {
			return fmt.Errorf("invalid timed mode")
		}
	}
	return nil
}
