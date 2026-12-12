// Command kernel_transition_probe reads Linux clock status and can briefly
// set STA_UNSYNC inside the Debian validation guest. It never sets clock time,
// frequency, or offset. Run hold-unsync under sudo only for an isolated test;
// the original status is restored automatically after the bounded hold.
package main

import (
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

const (
	adjStatus   = 0x0010
	staUnsync   = 0x0040
	staClockErr = 0x1000
)

func readStatus() (syscall.Timex, int, error) {
	var tx syscall.Timex
	state, err := syscall.Adjtimex(&tx)
	return tx, state, err
}

func setStatus(status int32) error {
	var tx syscall.Timex
	tx.Modes = adjStatus
	tx.Status = status
	_, err := syscall.Adjtimex(&tx)
	return err
}

func report(label string) {
	tx, state, err := readStatus()
	fmt.Printf("%s utc=%s state=%d status=0x%x err=%v\n", label, time.Now().UTC().Format(time.RFC3339Nano), state, tx.Status, err)
}

func main() {
	if len(os.Args) < 2 {
		panic("usage: read | hold-flag unsync|clockerr seconds | restore-status 0xHEX")
	}
	if os.Args[1] == "read" {
		report("read")
		return
	}
	if os.Args[1] == "restore-status" && len(os.Args) == 3 {
		value, err := strconv.ParseInt(os.Args[2], 0, 32)
		if err != nil {
			panic(err)
		}
		if err := setStatus(int32(value)); err != nil {
			panic(err)
		}
		report("restored-explicitly")
		return
	}
	if os.Args[1] != "hold-flag" || len(os.Args) != 4 {
		panic("usage: read | hold-flag unsync|clockerr seconds | restore-status 0xHEX")
	}
	var flag int32
	switch os.Args[2] {
	case "unsync":
		flag = staUnsync
	case "clockerr":
		flag = staClockErr
	default:
		panic("flag must be unsync or clockerr")
	}
	seconds, err := strconv.Atoi(os.Args[3])
	if err != nil || seconds < 1 || seconds > 30 {
		panic("duration must be 1..30 seconds")
	}
	original, _, err := readStatus()
	if err != nil {
		panic(err)
	}
	restore := func() {
		if err := setStatus(original.Status); err != nil {
			fmt.Printf("RESTORE ERROR: %v\n", err)
			return
		}
		report("restored")
	}
	if err := setStatus(original.Status | flag); err != nil {
		panic(err)
	}
	defer restore()
	active, _, err := readStatus()
	if err != nil {
		panic(err)
	}
	if active.Status&flag == 0 {
		panic(fmt.Errorf("kernel did not retain requested status flag 0x%x (readback 0x%x)", flag, active.Status))
	}
	report(os.Args[2])
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGHUP, syscall.SIGTERM, syscall.SIGINT)
	select {
	case <-time.After(time.Duration(seconds) * time.Second):
	case sig := <-signals:
		fmt.Printf("restore on signal %s\n", sig)
	}
}
