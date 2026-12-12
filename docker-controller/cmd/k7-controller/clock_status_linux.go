//go:build linux

package main

import "syscall"

func readKernelClockStatus() (uint32, error) {
	var tx syscall.Timex
	// modes is zero: this is a read-only query and never adjusts the host clock.
	_, err := syscall.Adjtimex(&tx)
	if err != nil {
		return 0, err
	}
	return uint32(tx.Status), nil
}
