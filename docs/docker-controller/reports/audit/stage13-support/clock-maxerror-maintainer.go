//go:build linux

// Test-only, bounded synthetic maxerror maintainer for disposable VM 114.
// It writes ADJ_MAXERROR=0 only; it never changes status, time, frequency,
// offset, esterror, or any controller/runtime setting.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	adjMaxerror = 0x0004
	staUnsync   = 0x0040
	staClockerr = 0x1000
	timeOK      = 0
	period      = 10 * time.Second
	maxRun      = 120 * time.Second
)

type record struct {
	Event      string `json:"event"`
	UTC        string `json:"utc"`
	ElapsedMS  int64  `json:"elapsed_millis"`
	State      int    `json:"state"`
	Status     uint32 `json:"status"`
	MaxerrorUS int64  `json:"maxerror_us"`
	EsterrorUS int64  `json:"esterror_us"`
}

func hasSysTimeCapability() bool {
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "CapEff:") {
			continue
		}
		value, err := strconv.ParseUint(strings.TrimSpace(strings.TrimPrefix(line, "CapEff:")), 16, 64)
		return err == nil && value&(uint64(1)<<25) != 0 // CAP_SYS_TIME
	}
	return false
}

func sample() (syscall.Timex, int, error) {
	var tx syscall.Timex // Modes defaults to zero: read-only query.
	state, err := syscall.Adjtimex(&tx)
	return tx, state, err
}

func emit(event string, start time.Time, state int, tx syscall.Timex) error {
	item := record{
		Event:      event,
		UTC:        time.Now().UTC().Format(time.RFC3339Nano),
		ElapsedMS:  time.Since(start).Milliseconds(),
		State:      state,
		Status:     uint32(tx.Status),
		MaxerrorUS: tx.Maxerror,
		EsterrorUS: tx.Esterror,
	}
	enc := json.NewEncoder(os.Stdout)
	return enc.Encode(item)
}

func setMaxerrorZero(start time.Time) error {
	before, stateBefore, err := sample()
	if err != nil {
		return fmt.Errorf("read before maxerror update: %w", err)
	}
	if stateBefore != timeOK || before.Status&staUnsync != 0 || before.Status&staClockerr != 0 {
		_ = emit("refused-invalid-clock-state", start, stateBefore, before)
		return fmt.Errorf("refusing to alter maxerror while clock is invalid: state=%d status=0x%x", stateBefore, uint32(before.Status))
	}
	var request syscall.Timex
	request.Modes = adjMaxerror
	request.Maxerror = 0
	if _, err := syscall.Adjtimex(&request); err != nil {
		return fmt.Errorf("ADJ_MAXERROR=0 failed: %w", err)
	}
	after, stateAfter, err := sample()
	if err != nil {
		return fmt.Errorf("read after maxerror update: %w", err)
	}
	if after.Status != before.Status || after.Esterror != before.Esterror ||
		stateAfter != timeOK || after.Status&staUnsync != 0 || after.Status&staClockerr != 0 ||
		after.Maxerror < 0 || after.Maxerror > 1_000_000 {
		_ = emit("maxerror-update-verification-failed", start, stateAfter, after)
		return fmt.Errorf("maxerror update altered unrelated state or did not take effect: state=%d status=0x%x maxerror=%d esterror=%d", stateAfter, uint32(after.Status), after.Maxerror, after.Esterror)
	}
	if err := emit("maxerror-zero", start, stateAfter, after); err != nil {
		return fmt.Errorf("record maxerror update: %w", err)
	}
	return nil
}

func run() error {
	if !hasSysTimeCapability() {
		return errors.New("maxerror maintainer requires its narrowly bounded CAP_SYS_TIME unit")
	}
	start := time.Now()
	if err := setMaxerrorZero(start); err != nil {
		return err
	}
	initial, initialState, err := sample()
	if err != nil {
		return err
	}
	if err := emit("keeper-started", start, initialState, initial); err != nil {
		return err
	}
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	timer := time.NewTimer(maxRun)
	defer timer.Stop()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)
	for {
		select {
		case <-ticker.C:
			if time.Since(start) >= maxRun {
				tx, state, err := sample()
				if emitErr := emit("keeper-120s-limit-reached", start, state, tx); emitErr != nil {
					return errors.Join(err, emitErr)
				}
				return err
			}
			if err := setMaxerrorZero(start); err != nil {
				return err
			}
		case sig := <-signals:
			tx, state, err := sample()
			if emitErr := emit("keeper-stopped-by-signal-"+sig.String(), start, state, tx); emitErr != nil {
				return errors.Join(err, emitErr)
			}
			return err
		case <-timer.C:
			tx, state, err := sample()
			if emitErr := emit("keeper-120s-limit-reached", start, state, tx); emitErr != nil {
				return errors.Join(err, emitErr)
			}
			return err
		}
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
