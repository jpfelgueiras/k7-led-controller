//go:build linux

// Test-only helper for the approved C-35 disposable-guest exercise.
// It is not part of the controller image or runtime source tree.
// The only mutation is ADJ_STATUS with STA_UNSYNC; this program has no
// operation for changing wall time, frequency, offset, or STA_CLOCKERR.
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
	adjStatus = 0x0010
	staUnsync = 0x0040
	maxHold   = 10 * time.Second
)

type record struct {
	Event       string `json:"event"`
	ObservedAt  string `json:"observed_at_utc"`
	ElapsedMS   int64  `json:"elapsed_ms,omitempty"`
	WallDeltaMS int64  `json:"wall_clock_delta_ms,omitempty"`
	State       int    `json:"kernel_state"`
	Status      string `json:"status_hex"`
	Signal      string `json:"signal,omitempty"`
	Error       string `json:"error,omitempty"`
}

func emit(e record) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(e)
}

func readStatus() (syscall.Timex, int, error) {
	var tx syscall.Timex
	state, err := syscall.Adjtimex(&tx) // Modes is zero: read-only query.
	return tx, state, err
}

func setStatus(status int32) error {
	var tx syscall.Timex
	tx.Modes = adjStatus
	tx.Status = status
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

func readAndEmit(event string, start time.Time) (syscall.Timex, int, error) {
	tx, state, err := readStatus()
	r := record{Event: event, ObservedAt: time.Now().UTC().Format(time.RFC3339Nano), State: state, Status: fmt.Sprintf("0x%x", tx.Status)}
	if !start.IsZero() {
		r.ElapsedMS = time.Since(start).Milliseconds()
	}
	if err != nil {
		r.Error = err.Error()
	}
	if emitErr := emit(r); emitErr != nil {
		return tx, state, errors.Join(err, fmt.Errorf("write evidence record: %w", emitErr))
	}
	return tx, state, err
}

func emitStatus(event string, tx syscall.Timex, state int) error {
	return emit(record{Event: event, ObservedAt: time.Now().UTC().Format(time.RFC3339Nano), State: state, Status: fmt.Sprintf("0x%x", tx.Status)})
}

func holdUnsync(d time.Duration) (runErr error) {
	if !hasSysTimeCapability() {
		return errors.New("hold-unsync requires CAP_SYS_TIME in the disposable validation guest")
	}
	original, originalState, err := readStatus()
	if err != nil {
		return fmt.Errorf("read baseline status: %w", err)
	}
	if original.Status&staUnsync != 0 {
		return fmt.Errorf("baseline is already STA_UNSYNC (status 0x%x, state %d); refusing injection", original.Status, originalState)
	}
	if err := emitStatus("baseline", original, originalState); err != nil {
		return fmt.Errorf("record baseline: %w", err)
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signals)
	start := time.Now()
	wallStart := start.UTC()
	mutationAttempted := false
	defer func() {
		if !mutationAttempted {
			return
		}
		if restoreErr := setStatus(original.Status); restoreErr != nil {
			runErr = errors.Join(runErr, fmt.Errorf("RESTORE FAILED: %w", restoreErr))
		}
		restored, restoredState, readErr := readStatus()
		if readErr != nil {
			runErr = errors.Join(runErr, fmt.Errorf("RESTORE READBACK FAILED: %w", readErr))
		} else if restored.Status != original.Status || restored.Status&staUnsync != 0 {
			runErr = errors.Join(runErr, fmt.Errorf("RESTORE MISMATCH: before=0x%x after=0x%x state=%d", original.Status, restored.Status, restoredState))
		}
		wallDelta := time.Now().UTC().Sub(wallStart)
		monoDelta := time.Since(start)
		r := record{Event: "restored", ObservedAt: time.Now().UTC().Format(time.RFC3339Nano), ElapsedMS: monoDelta.Milliseconds(), WallDeltaMS: wallDelta.Milliseconds(), State: restoredState, Status: fmt.Sprintf("0x%x", restored.Status)}
		if delta := wallDelta - monoDelta; delta > time.Second || delta < -time.Second {
			runErr = errors.Join(runErr, fmt.Errorf("wall clock delta %s differs from monotonic elapsed %s by more than 1s", wallDelta, monoDelta))
			r.Error = "wall-clock step or host time discontinuity detected"
		}
		if readErr != nil {
			r.Error = readErr.Error()
		}
		if emitErr := emit(r); emitErr != nil {
			runErr = errors.Join(runErr, fmt.Errorf("record restoration: %w", emitErr))
		}
	}()

	select {
	case sig := <-signals:
		return fmt.Errorf("received %s before fault injection", sig)
	default:
	}
	mutationAttempted = true
	if err := setStatus(original.Status | staUnsync); err != nil {
		return fmt.Errorf("set STA_UNSYNC: %w", err)
	}
	active, state, err := readStatus()
	if err != nil {
		return fmt.Errorf("read injected status: %w", err)
	}
	if active.Status&staUnsync == 0 {
		return fmt.Errorf("kernel did not retain STA_UNSYNC (status 0x%x state %d)", active.Status, state)
	}
	if err := emit(record{Event: "unsync-active", ObservedAt: time.Now().UTC().Format(time.RFC3339Nano), ElapsedMS: time.Since(start).Milliseconds(), State: state, Status: fmt.Sprintf("0x%x", active.Status)}); err != nil {
		return fmt.Errorf("record injected status: %w", err)
	}

	timer := time.NewTimer(d)
	defer timer.Stop()
	watch := time.NewTicker(100 * time.Millisecond)
	defer watch.Stop()
	lastLog := time.Duration(0)
	for {
		select {
		case <-timer.C:
			_, _, runErr = readAndEmit("hold-complete", start)
			return runErr
		case sig := <-signals:
			if err := emit(record{Event: "restore-on-signal", ObservedAt: time.Now().UTC().Format(time.RFC3339Nano), ElapsedMS: time.Since(start).Milliseconds(), State: state, Status: fmt.Sprintf("0x%x", active.Status), Signal: sig.String()}); err != nil {
				runErr = fmt.Errorf("record restore signal: %w", err)
				return runErr
			}
			runErr = fmt.Errorf("hold interrupted by %s", sig)
			return runErr
		case <-watch.C:
			observed, observedState, readErr := readStatus()
			if readErr != nil {
				return fmt.Errorf("read status during hold: %w", readErr)
			}
			if observed.Status&staUnsync == 0 {
				return fmt.Errorf("kernel cleared STA_UNSYNC during hold (status 0x%x state %d)", observed.Status, observedState)
			}
			active = observed
			state = observedState
			elapsed := time.Since(start)
			if elapsed-lastLog >= time.Second {
				if err := emit(record{Event: "unsync-sample", ObservedAt: time.Now().UTC().Format(time.RFC3339Nano), ElapsedMS: elapsed.Milliseconds(), State: observedState, Status: fmt.Sprintf("0x%x", observed.Status)}); err != nil {
					return fmt.Errorf("record active status sample: %w", err)
				}
				lastLog = elapsed
			}
		}
	}
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "read" {
		if _, _, err := readAndEmit("read", time.Time{}); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "hold-unsync" {
		d, err := time.ParseDuration(os.Args[2])
		if err != nil || d < time.Second || d > maxHold {
			fmt.Fprintln(os.Stderr, "hold duration must be from 1s through 10s")
			os.Exit(2)
		}
		if err := holdUnsync(d); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	fmt.Fprintln(os.Stderr, "usage: c35-clock-helper read | hold-unsync 1s..10s")
	os.Exit(2)
}
