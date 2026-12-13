//go:build linux

// Test-only, one-shot clock-status baseline helper for disposable VM 114.
// This tool is not part of the controller source tree or image. It sets only
// ADJ_MAXERROR=0, then clears only STA_UNSYNC when needed. It never sets wall
// time, frequency, offset, esterror, or any other status flag.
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
	adjStatus   = 0x0010
	adjMaxerror = 0x0004
	staUnsync   = 0x0040
	staClockerr = 0x1000
	timeOK      = 0
	timeError   = 5
)

func emit(event string, state int, tx syscall.Timex, wallDelta, monoDelta time.Duration, err error) error {
	record := map[string]any{
		"event":           event,
		"observed_at_utc": time.Now().UTC().Format(time.RFC3339Nano),
		"kernel_state":    state,
		"status_hex":      fmt.Sprintf("0x%x", uint32(tx.Status)),
		"maxerror_us":     tx.Maxerror,
		"esterror_us":     tx.Esterror,
	}
	if wallDelta != 0 || monoDelta != 0 {
		record["wall_clock_delta_ms"] = wallDelta.Milliseconds()
		record["monotonic_elapsed_ms"] = monoDelta.Milliseconds()
	}
	if err != nil {
		record["error"] = err.Error()
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(record)
}

func readStatus() (syscall.Timex, int, error) {
	var tx syscall.Timex
	state, err := syscall.Adjtimex(&tx) // Modes=0: read-only kernel query.
	return tx, state, err
}

func setStatus(status int32) error {
	var tx syscall.Timex
	tx.Modes = adjStatus // The only permitted mutation mode.
	tx.Status = status
	_, err := syscall.Adjtimex(&tx)
	return err
}

func setMaxerror(value int64) error {
	var tx syscall.Timex
	tx.Modes = adjMaxerror // The only permitted error-bound mutation mode.
	tx.Maxerror = value
	_, err := syscall.Adjtimex(&tx)
	return err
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

func readOnly() error {
	tx, state, err := readStatus()
	if emitErr := emit("read-only-status", state, tx, 0, 0, err); emitErr != nil {
		return errors.Join(err, fmt.Errorf("record read-only status: %w", emitErr))
	}
	return err
}

func establish() (runErr error) {
	if !hasSysTimeCapability() {
		return errors.New("establish requires the narrowly bounded CAP_SYS_TIME systemd unit")
	}
	original, originalState, err := readStatus()
	if err != nil {
		return fmt.Errorf("read original kernel status: %w", err)
	}
	if err := emit("original-status", originalState, original, 0, 0, nil); err != nil {
		return fmt.Errorf("record original status: %w", err)
	}
	if original.Status&staClockerr != 0 {
		return fmt.Errorf("refusing STA_CLOCKERR baseline (status=0x%x)", uint32(original.Status))
	}
	if !((originalState == timeOK && original.Status&staUnsync == 0) ||
		(originalState == timeError && original.Status&staUnsync != 0)) {
		return fmt.Errorf("refusing unexpected baseline: state=%d status=0x%x", originalState, uint32(original.Status))
	}

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signals)
	select {
	case sig := <-signals:
		return fmt.Errorf("received %s before status change", sig)
	default:
	}

	start := time.Now()
	wallStart := start.UTC()
	maxerrorAttempted := false
	statusMutationAttempted := false
	keepBaseline := false
	defer func() {
		if (!maxerrorAttempted && !statusMutationAttempted) || keepBaseline {
			return
		}
		if maxerrorAttempted {
			if restoreErr := setMaxerror(original.Maxerror); restoreErr != nil {
				runErr = errors.Join(runErr, fmt.Errorf("RESTORE ORIGINAL MAXERROR FAILED: %w", restoreErr))
			}
		}
		if statusMutationAttempted {
			if restoreErr := setStatus(original.Status); restoreErr != nil {
				runErr = errors.Join(runErr, fmt.Errorf("RESTORE ORIGINAL STATUS FAILED: %w", restoreErr))
			}
		}
		restored, restoredState, readErr := readStatus()
		if readErr != nil {
			runErr = errors.Join(runErr, fmt.Errorf("ORIGINAL KERNEL STATE READBACK FAILED: %w", readErr))
		} else if restored.Status != original.Status || restored.Maxerror != original.Maxerror || restored.Esterror != original.Esterror {
			runErr = errors.Join(runErr, fmt.Errorf("ORIGINAL KERNEL STATE MISMATCH: status 0x%x/0x%x maxerror %d/%d esterror %d/%d state=%d", uint32(original.Status), uint32(restored.Status), original.Maxerror, restored.Maxerror, original.Esterror, restored.Esterror, restoredState))
		}
		wallDelta := time.Now().UTC().Sub(wallStart)
		monoDelta := time.Since(start)
		if err := emit("original-kernel-state-restored", restoredState, restored, wallDelta, monoDelta, readErr); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("record original-state restoration: %w", err))
		}
	}()

	// This bounds only maxerror so the kernel's limit does not immediately
	// reassert STA_UNSYNC. ADJ_MAXERROR leaves status and esterror untouched.
	maxerrorAttempted = true
	if err := setMaxerror(0); err != nil {
		return fmt.Errorf("set only maxerror to zero: %w", err)
	}
	maxerrorState, maxerrorStateID, err := readStatus()
	if err != nil {
		return fmt.Errorf("read maxerror-only result: %w", err)
	}
	if maxerrorState.Status != original.Status || maxerrorState.Esterror != original.Esterror || maxerrorState.Maxerror > 1_000_000 {
		return fmt.Errorf("maxerror-only operation changed unrelated state or did not take effect: state=%d status=0x%x maxerror=%d esterror=%d", maxerrorStateID, uint32(maxerrorState.Status), maxerrorState.Maxerror, maxerrorState.Esterror)
	}
	wallDelta := time.Now().UTC().Sub(wallStart)
	monoDelta := time.Since(start)
	if err := emit("maxerror-zero-established", maxerrorStateID, maxerrorState, wallDelta, monoDelta, nil); err != nil {
		return fmt.Errorf("record maxerror adjustment: %w", err)
	}

	// Preserve every unrelated status bit exactly. ADJ_STATUS changes only
	// when the validated original state carried STA_UNSYNC.
	nextStatus := original.Status &^ staUnsync
	if nextStatus != original.Status {
		statusMutationAttempted = true
		if err := setStatus(nextStatus); err != nil {
			return fmt.Errorf("clear only STA_UNSYNC: %w", err)
		}
	}
	verified, verifiedState, err := readStatus()
	if err != nil {
		return fmt.Errorf("read status-only result: %w", err)
	}
	if verifiedState != timeOK ||
		verified.Status&staUnsync != 0 ||
		verified.Status&staClockerr != 0 ||
		verified.Status != nextStatus || verified.Esterror != original.Esterror || verified.Maxerror > 1_000_000 {
		return fmt.Errorf("synthetic baseline did not establish the required valid state: state=%d status=0x%x expected_status=0x%x maxerror=%d esterror=%d", verifiedState, uint32(verified.Status), uint32(nextStatus), verified.Maxerror, verified.Esterror)
	}
	wallDelta = time.Now().UTC().Sub(wallStart)
	monoDelta = time.Since(start)
	if wallDelta-monoDelta > time.Second || monoDelta-wallDelta > time.Second {
		return fmt.Errorf("wall-clock delta %s differs from monotonic elapsed %s by more than one second", wallDelta, monoDelta)
	}
	select {
	case sig := <-signals:
		return fmt.Errorf("received %s before accepting baseline", sig)
	default:
	}
	if err := emit("synthetic-valid-baseline-established", verifiedState, verified, wallDelta, monoDelta, nil); err != nil {
		return fmt.Errorf("record verified baseline: %w", err)
	}
	keepBaseline = true
	return nil
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: clock-baseline-helper read | establish")
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "read":
		err = readOnly()
	case "establish":
		err = establish()
	default:
		fmt.Fprintln(os.Stderr, "usage: clock-baseline-helper read | establish")
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
