//go:build !linux

package main

import "errors"

func readKernelClockStatus() (uint32, error) {
	return 0, errors.New("kernel clock synchronization status is supported only on Linux")
}
