package automation

import (
	"errors"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

func PlanNativeRamp(journal *domain.NativeRamp, read domain.LampSnapshot, tick time.Time, stop bool, budget int) (bool, error) {
	base := journal.Original
	if read.Name != journal.LampName {
		return false, errors.New("lamp identity changed; reconnect the original lamp")
	}
	if !read.AutoMode || read.Model != base.Model || read.Manual != base.Manual || read.ObservedAt.After(tick) || tick.Sub(read.ObservedAt) > 10*time.Second {
		return false, errors.New("need fresh matching Auto state")
	}
	if err := base.Schedule.ValidateForModel(base.Model); err != nil {
		return false, err
	}
	for hour, row := range base.Schedule {
		if int(row.MinuteOfDay) != hour*60 {
			return false, errors.New("non-hourly baseline")
		}
	}
	if read.Schedule != base.Schedule && read.Schedule != journal.Expected &&
		(journal.Pending == nil || read.Schedule != *journal.Pending) {
		return false, errors.New("unrecognized schedule; reconcile externally")
	}
	if journal.Pending != nil && read.Schedule != *journal.Pending && !stop {
		return false, errors.New("unverified write; require explicit recovery")
	}
	journal.Expected = read.Schedule
	journal.Pending = nil
	next := base.Schedule
	if !stop {
		next[tick.Hour()].Channels = interpolateAt(base.Schedule, tick)
	}
	if next == read.Schedule {
		return false, nil
	}
	if journal.Attempts >= budget || (next != base.Schedule && journal.Attempts+1 >= budget) {
		return false, errors.New("write budget exhausted or reserved for restoration")
	}
	journal.Pending = &next
	journal.Attempts++
	return true, nil
}
