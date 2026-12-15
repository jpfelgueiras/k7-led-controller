package persistence

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestAtomicReplaceFaultsNeverReportDurableSuccess(t *testing.T) {
	tests := []struct {
		name string
		ops  func() atomicOps
	}{
		{name: "directory open", ops: replaceOpsWithOpenDirFailure},
		{name: "directory pre-sync", ops: func() atomicOps { return replaceOpsWithDirSyncFailure(1) }},
		{name: "file write", ops: func() atomicOps { return replaceOpsWithFileFailure(errors.New("injected disk full"), nil) }},
		{name: "disk full", ops: func() atomicOps { return replaceOpsWithFileFailure(syscall.ENOSPC, nil) }},
		{name: "file sync", ops: func() atomicOps { return replaceOpsWithFileFailure(nil, errors.New("injected file sync failure")) }},
		{name: "rename", ops: replaceOpsWithRenameFailure},
		{name: "directory sync after rename rollback", ops: func() atomicOps { return replaceOpsWithDirSyncFailure(3) }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "state.json")
			if err := os.WriteFile(path, []byte("previous"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := atomicReplace(path, []byte("replacement"), test.ops()); err == nil {
				t.Fatal("injected failure was reported as success")
			}
			assertFileContent(t, path, "previous")
		})
	}
}

func TestAtomicReplaceDirectorySyncFailureWithoutPriorRestoresAbsence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := atomicReplace(path, []byte("new"), replaceOpsWithDirSyncFailure(2)); err == nil {
		t.Fatal("directory sync failure was reported as success")
	}
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("new file should have been removed after failed durability confirmation: %v", err)
	}
}

func TestAtomicReplaceRollbackFailureIsReported(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	if err := os.WriteFile(path, []byte("previous"), 0o600); err != nil {
		t.Fatal(err)
	}
	ops := replaceOpsWithDirSyncFailure(3)
	originalRename := ops.rename
	count := 0
	ops.rename = func(old, new string) error {
		count++
		if count == 2 {
			return errors.New("injected rollback rename failure")
		}
		return originalRename(old, new)
	}
	err := atomicReplace(path, []byte("replacement"), ops)
	if err == nil || !containsAll(err.Error(), "rollback also failed", "uncertain") {
		t.Fatalf("rollback failure did not report uncertainty: %v", err)
	}
}

func TestFileStoreRejectsUnsafeExistingFile(t *testing.T) {
	for _, mode := range []os.FileMode{0o644, 0o660} {
		t.Run(mode.String(), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "controller.json")
			if err := os.WriteFile(path, []byte("{}"), mode); err != nil {
				t.Fatal(err)
			}
			if _, err := NewFileStore(path).Load(context.Background()); err == nil {
				t.Fatalf("file mode %04o was accepted", mode.Perm())
			}
		})
	}
	path := filepath.Join(t.TempDir(), "controller.json")
	target := filepath.Join(t.TempDir(), "target.json")
	if err := os.WriteFile(target, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if _, err := NewFileStore(path).Load(context.Background()); err == nil {
		t.Fatal("symlink persistence file was accepted")
	}
}

func containsAll(value string, pieces ...string) bool {
	for _, piece := range pieces {
		if !strings.Contains(value, piece) {
			return false
		}
	}
	return true
}
