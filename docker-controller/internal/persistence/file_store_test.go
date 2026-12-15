package persistence

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

func TestFileStoreAtomicRoundTripAndPrivatePermissions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "controller.json")
	store := NewFileStore(path)
	want := persistenceSnapshot()
	if err := store.Save(context.Background(), want); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got.Config.BaseSchedule != want.Config.BaseSchedule || !got.ScheduleKnown || got.Runtime.LunarActive != want.Runtime.LunarActive {
		t.Fatalf("round-trip snapshot mismatch: got %+v", got)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("snapshot permissions = %04o, want 0600", info.Mode().Perm())
	}
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != filepath.Base(path) {
		t.Fatalf("temporary file remained after atomic save: %v", entries)
	}
}

func TestFileStoreMigratesLegacySnapshotAndRuntimeManualOutput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "controller.json")
	legacy := persistenceSnapshot()
	legacy.SchemaVersion = 0
	legacy.ScheduleKnown = false
	manual := domain.Channels{1, 2, 3, 0, 0, 0}
	legacy.Runtime.ManualOutput = &manual
	data, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := NewFileStore(path).Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !got.ScheduleKnown || got.SchemaVersion != currentSchema || got.ManualChannels != manual {
		t.Fatalf("legacy migration result = %+v", got)
	}
	if !got.Runtime.LunarActive && got.Runtime.LunarStopped {
		t.Fatal("legacy independent Lunar flags were not preserved")
	}
}

func TestFileStoreRejectsFutureSchemaAndInvalidSnapshot(t *testing.T) {
	for name, mutate := range map[string]func(*domain.Snapshot){
		"future schema":    func(s *domain.Snapshot) { s.SchemaVersion = currentSchema + 1 },
		"invalid schedule": func(s *domain.Snapshot) { s.Config.BaseSchedule[1].MinuteOfDay = 0 },
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "controller.json")
			snapshot := persistenceSnapshot()
			mutate(&snapshot)
			data, err := json.Marshal(snapshot)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := NewFileStore(path).Load(context.Background()); err == nil {
				t.Fatal("invalid snapshot was accepted")
			}
		})
	}
}

func persistenceSnapshot() domain.Snapshot {
	var schedule domain.Schedule
	for i := range schedule {
		schedule[i].MinuteOfDay = uint16(i * 60)
		schedule[i].Channels = domain.Channels{10, 20, 30, 0, 0, 0}
	}
	var limits domain.Channels
	var visible [domain.ChannelCount]bool
	for i := range limits {
		limits[i] = 100
		visible[i] = true
	}
	return domain.Snapshot{
		SchemaVersion: currentSchema, ScheduleKnown: true,
		Config:  domain.ControllerConfig{Model: domain.ModelMini, BaseSchedule: schedule, MasterBrightness: 100, ChannelLimits: limits, ChannelVisibility: visible, Timezone: "Europe/Lisbon"},
		Runtime: domain.RuntimeState{LunarActive: true},
	}
}
