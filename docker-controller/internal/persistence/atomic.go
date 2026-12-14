package persistence

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

type atomicFile interface {
	Name() string
	Chmod(os.FileMode) error
	Write([]byte) (int, error)
	Sync() error
	Close() error
}

type atomicDir interface {
	Sync() error
	Close() error
}

type atomicOps struct {
	createTemp func(string, string) (atomicFile, error)
	openDir    func(string) (atomicDir, error)
	readFile   func(string) ([]byte, error)
	lstat      func(string) (os.FileInfo, error)
	rename     func(string, string) error
	remove     func(string) error
}

func systemAtomicOps() atomicOps {
	return atomicOps{
		createTemp: func(dir, pattern string) (atomicFile, error) { return os.CreateTemp(dir, pattern) },
		openDir:    func(path string) (atomicDir, error) { return os.Open(path) },
		readFile:   os.ReadFile,
		lstat:      os.Lstat,
		rename:     os.Rename,
		remove:     os.Remove,
	}
}

// atomicReplace makes the replacement visible with rename and reports only
// after syncing the containing directory. If that sync fails it attempts to
// restore the previous file (or remove a newly created one), and always
// returns an error because durability of the attempted replacement is unknown.
func atomicReplace(path string, data []byte, ops atomicOps) error {
	dir := filepath.Dir(path)
	directory, err := ops.openDir(dir)
	if err != nil {
		return fmt.Errorf("open persistence directory: %w", err)
	}
	defer directory.Close()
	if err := directory.Sync(); err != nil {
		return fmt.Errorf("sync persistence directory before replacement: %w", err)
	}

	previous, statErr := ops.lstat(path)
	existed := statErr == nil
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("inspect prior persistence file: %w", statErr)
	}
	if existed && !previous.Mode().IsRegular() {
		return fmt.Errorf("persistence target %q is not a regular file", path)
	}
	var backup string
	if existed {
		old, err := ops.readFile(path)
		if err != nil {
			return fmt.Errorf("read prior persistence file for rollback: %w", err)
		}
		backup, err = stageFile(dir, ".k7-rollback-*", old, ops)
		if err != nil {
			return fmt.Errorf("stage prior persistence file for rollback: %w", err)
		}
		defer ops.remove(backup)
		if err := directory.Sync(); err != nil {
			return fmt.Errorf("sync rollback snapshot before replacement: %w", err)
		}
	}

	tmp, err := stageFile(dir, ".k7-state-*.tmp", data, ops)
	if err != nil {
		return err
	}
	defer ops.remove(tmp)
	if err := ops.rename(tmp, path); err != nil {
		return fmt.Errorf("replace persistence file: %w", err)
	}
	if err := directory.Sync(); err != nil {
		rollbackErr := rollbackReplacement(path, backup, existed, directory, ops)
		if rollbackErr != nil {
			return fmt.Errorf("sync persistence directory after replacement: %w (rollback also failed: %v); replacement visibility and power-loss recovery are uncertain", err, rollbackErr)
		}
		return fmt.Errorf("sync persistence directory after replacement: %w; prior state was restored where possible, replacement was not reported durable", err)
	}
	return nil
}

func stageFile(dir, pattern string, data []byte, ops atomicOps) (string, error) {
	f, err := ops.createTemp(dir, pattern)
	if err != nil {
		return "", fmt.Errorf("create temporary persistence file: %w", err)
	}
	name := f.Name()
	cleanup := func() { _ = ops.remove(name) }
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		cleanup()
		return "", fmt.Errorf("set persistence file mode: %w", err)
	}
	n, err := f.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		_ = f.Close()
		cleanup()
		return "", fmt.Errorf("write persistence file: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		cleanup()
		return "", fmt.Errorf("sync persistence file: %w", err)
	}
	if err := f.Close(); err != nil {
		cleanup()
		return "", fmt.Errorf("close persistence file: %w", err)
	}
	return name, nil
}

func rollbackReplacement(path, backup string, existed bool, directory atomicDir, ops atomicOps) error {
	if existed {
		if err := ops.rename(backup, path); err != nil {
			return err
		}
	} else if err := ops.remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return directory.Sync()
}
