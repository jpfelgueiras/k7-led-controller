// Test-only, read-only Linux adjtimex sampler for Stage 13.
// It reports only clock status/error fields; Modes is always zero.
package main

import (
	"encoding/json"
	"log"
	"os"
	"syscall"
	"time"
)

type sample struct {
	UTC           string `json:"utc"`
	ElapsedMillis int64  `json:"elapsed_millis"`
	State         int    `json:"state"`
	Status        uint32 `json:"status"`
	MaxErrorUS    int64  `json:"maxerror_us"`
	EstErrorUS    int64  `json:"esterror_us"`
}

func main() {
	start := time.Now()
	enc := json.NewEncoder(os.Stdout)
	for i := 0; i < 21; i++ {
		tx := syscall.Timex{Modes: 0}
		state, err := syscall.Adjtimex(&tx)
		if err != nil {
			log.Fatal(err)
		}
		item := sample{
			UTC:           time.Now().UTC().Format(time.RFC3339Nano),
			ElapsedMillis: time.Since(start).Milliseconds(),
			State:         state,
			Status:        uint32(tx.Status),
			MaxErrorUS:    tx.Maxerror,
			EstErrorUS:    tx.Esterror,
		}
		if err := enc.Encode(item); err != nil {
			log.Fatal(err)
		}
		if i != 20 {
			time.Sleep(time.Second)
		}
	}
}
