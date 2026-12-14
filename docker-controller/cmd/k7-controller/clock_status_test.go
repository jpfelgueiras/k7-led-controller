package main

import (
	"errors"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
)

func TestClockStatusRequiresSaneAndSynchronizedHostClock(t *testing.T) {
	validAt := time.Unix(minimumTrustedClockUnix+10, 0).UTC()
	tests := []struct {
		name      string
		at        time.Time
		status    uint32
		queryErr  error
		want      contracts.ClockValidity
		wantFault bool
		wantCheck bool
	}{
		{name: "synchronized", at: validAt, want: contracts.ClockValid, wantCheck: true},
		{name: "kernel unsynchronized", at: validAt, status: linuxStatusUnsync, want: contracts.ClockInvalid, wantFault: true},
		{name: "kernel clock error", at: validAt, status: linuxStatusClockErr, want: contracts.ClockInvalid, wantFault: true},
		{name: "sane wall time but kernel query unavailable", at: validAt, queryErr: errors.New("permission denied"), want: contracts.ClockUnknown, wantFault: true},
		{name: "wall time before accepted range", at: time.Unix(minimumTrustedClockUnix-1, 0), want: contracts.ClockInvalid, wantFault: true},
		{name: "zero wall time", at: time.Time{}, want: contracts.ClockInvalid, wantFault: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := clockStatusFromKernel(tt.at, tt.status, tt.queryErr)
			if got.Validity != tt.want {
				t.Fatalf("validity = %q, want %q (%+v)", got.Validity, tt.want, got)
			}
			if (got.Fault != "") != tt.wantFault {
				t.Fatalf("fault = %q, wantFault %t", got.Fault, tt.wantFault)
			}
			if (got.LastValidated != nil) != tt.wantCheck {
				t.Fatalf("lastValidated = %v, wantCheck %t", got.LastValidated, tt.wantCheck)
			}
		})
	}
}

func TestSystemClockSatisfiesApplicationClockContracts(t *testing.T) {
	var _ contracts.ClockStatusProvider = systemClock{}
	var _ interface{ Now() time.Time } = systemClock{}
}
