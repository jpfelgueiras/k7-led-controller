//go:build linux

package main

import "testing"

func TestReadKernelClockStatusIsAvailableWithoutClockWriteAccess(t *testing.T) {
	if _, err := readKernelClockStatus(); err != nil {
		t.Fatalf("read-only adjtimex status query failed: %v", err)
	}
}
