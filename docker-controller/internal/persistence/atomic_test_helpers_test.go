package persistence

import (
	"errors"
	"os"
)

type syncFailDir struct {
	atomicDir
	count  *int
	failAt int
}

func (d syncFailDir) Sync() error {
	*d.count++
	if *d.count == d.failAt {
		return errors.New("injected directory sync failure")
	}
	return d.atomicDir.Sync()
}

func replaceOpsWithDirSyncFailure(failAt int) atomicOps {
	ops := systemAtomicOps()
	count := 0
	originalOpen := ops.openDir
	ops.openDir = func(path string) (atomicDir, error) {
		dir, err := originalOpen(path)
		if err != nil {
			return nil, err
		}
		return syncFailDir{atomicDir: dir, count: &count, failAt: failAt}, nil
	}
	return ops
}

type failingAtomicFile struct {
	atomicFile
	writeErr error
	syncErr  error
}

func (f failingAtomicFile) Write(p []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return f.atomicFile.Write(p)
}

func (f failingAtomicFile) Sync() error {
	if f.syncErr != nil {
		return f.syncErr
	}
	return f.atomicFile.Sync()
}

func replaceOpsWithFileFailure(writeErr, syncErr error) atomicOps {
	ops := systemAtomicOps()
	originalCreate := ops.createTemp
	ops.createTemp = func(dir, pattern string) (atomicFile, error) {
		f, err := originalCreate(dir, pattern)
		if err != nil {
			return nil, err
		}
		return failingAtomicFile{atomicFile: f, writeErr: writeErr, syncErr: syncErr}, nil
	}
	return ops
}

func replaceOpsWithRenameFailure() atomicOps {
	ops := systemAtomicOps()
	ops.rename = func(string, string) error { return errors.New("injected rename failure") }
	return ops
}

func replaceOpsWithOpenDirFailure() atomicOps {
	ops := systemAtomicOps()
	ops.openDir = func(string) (atomicDir, error) { return nil, errors.New("injected directory open failure") }
	return ops
}

func assertFileContent(t interface{ Fatalf(string, ...any) }, path string, want string) {
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	if string(data) != want {
		t.Fatalf("content = %q, want %q", data, want)
	}
}
