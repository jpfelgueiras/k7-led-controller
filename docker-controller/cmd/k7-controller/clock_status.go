package main

import (
	"fmt"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
)

const (
	minimumTrustedClockUnix int64  = 1_700_000_000
	linuxStatusUnsync       uint32 = 0x0040
	linuxStatusClockErr     uint32 = 0x1000
)

// systemClock trusts wall time only when it is sane and the host kernel reports
// that its clock discipline is synchronized. It reads kernel status without
// setting time or requiring Internet access; the host owns synchronization.
type systemClock struct{}

func (systemClock) Now() time.Time { return time.Now() }

func (systemClock) Status() contracts.ClockStatus {
	now := time.Now()
	status, err := readKernelClockStatus()
	return clockStatusFromKernel(now, status, err)
}

func clockStatusFromKernel(now time.Time, kernelStatus uint32, queryErr error) contracts.ClockStatus {
	if now.IsZero() || now.Unix() < minimumTrustedClockUnix {
		return contracts.ClockStatus{Validity: contracts.ClockInvalid, Fault: "host wall clock is outside the accepted time range"}
	}
	if queryErr != nil {
		return contracts.ClockStatus{Validity: contracts.ClockUnknown, Fault: fmt.Sprintf("host clock synchronization status is unavailable: %v", queryErr)}
	}
	if kernelStatus&linuxStatusUnsync != 0 {
		return contracts.ClockStatus{Validity: contracts.ClockInvalid, Fault: "host kernel reports that its clock is unsynchronized"}
	}
	if kernelStatus&linuxStatusClockErr != 0 {
		return contracts.ClockStatus{Validity: contracts.ClockInvalid, Fault: "host kernel reports a clock discipline error"}
	}
	validatedAt := now.UTC()
	return contracts.ClockStatus{Validity: contracts.ClockValid, LastValidated: &validatedAt}
}
