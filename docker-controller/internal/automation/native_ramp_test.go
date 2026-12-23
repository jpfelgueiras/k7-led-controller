package automation

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

func rampFixture() domain.NativeRamp {
	base := domain.NativeRestoreTarget{Model: domain.ModelPro, Manual: domain.Channels{1, 2, 3, 4, 5, 6}}
	for hour := range base.Schedule {
		base.Schedule[hour].MinuteOfDay = uint16(hour * 60)
	}
	base.Schedule[10].Channels = domain.Channels{22, 50, 20, 0, 100, 30}
	base.Schedule[11].Channels = domain.Channels{50, 22, 20, 100, 0, 30}
	base.Schedule[23].Channels[0] = 80
	return domain.NativeRamp{Original: base, Expected: base.Schedule}
}

func observation(journal domain.NativeRamp, at time.Time) domain.LampSnapshot {
	return domain.LampSnapshot{
		ObservedAt: at, AutoMode: true, Model: journal.Original.Model,
		Manual: journal.Original.Manual, Schedule: journal.Expected,
	}
}

func TestNativeRampTransitions(t *testing.T) {
	journal := rampFixture()
	original := journal.Original
	day := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	read := observation(journal, day)
	for _, step := range []struct {
		minutes int
		write   bool
		want    domain.Channels
	}{
		{30, false, domain.Channels{}},
		{630, true, domain.Channels{36, 36, 20, 50, 50, 30}},
		{645, true, domain.Channels{43, 29, 20, 75, 25, 30}},
		{660, true, original.Schedule[11].Channels},
		{690, true, domain.Channels{25, 11, 10, 50, 0, 15}},
		{1410, true, domain.Channels{40}},
		{1440, true, domain.Channels{}},
	} {
		at := day.Add(time.Duration(step.minutes) * time.Minute)
		read.ObservedAt = at
		write, err := PlanNativeRamp(&journal, read, at, false, 20)
		if err != nil || write != step.write {
			t.Fatalf("%v: write=%v err=%v", at, write, err)
		}
		if write {
			read.Schedule = *journal.Pending
		}
		want := original.Schedule
		want[at.Hour()].Channels = step.want
		if read.Schedule != want || journal.Original != original {
			t.Fatalf("%v: incorrect channels, timestamp, baseline or rollover", at)
		}
		if again, err := PlanNativeRamp(&journal, read, at, false, 20); again || err != nil {
			t.Fatalf("%v: repeated unchanged frame: %v", at, err)
		}
	}
}

func TestNativeRampInterruptedWrite(t *testing.T) {
	at := time.Date(2026, 12, 22, 10, 30, 0, 0, time.UTC)
	journal := rampFixture()
	before := observation(journal, at)
	if write, err := PlanNativeRamp(&journal, before, at, false, 3); !write || err != nil {
		t.Fatal("expected a temporary schedule")
	}
	saved, err := json.Marshal(journal)
	if err != nil {
		t.Fatal(err)
	}
	for _, outcome := range []string{"applied", "lost", "partial", "external", "stale", "manual", "register", "model"} {
		t.Run(outcome, func(t *testing.T) {
			var restarted domain.NativeRamp
			if err := json.Unmarshal(saved, &restarted); err != nil {
				t.Fatal(err)
			}
			now := at.Add(75 * time.Minute)
			read := before
			read.ObservedAt = now
			read.Schedule = *journal.Pending
			switch outcome {
			case "lost":
				read.Schedule = before.Schedule
			case "partial":
				read.Schedule[10].Channels[0] = 22
			case "external":
				read.Schedule[18].Channels[0] = 7
			case "stale":
				read.ObservedAt = at
			case "manual":
				read.AutoMode = false
			case "register":
				read.Manual[0]++
			case "model":
				read.Model = domain.ModelMini
			}
			write, err := PlanNativeRamp(&restarted, read, now, false, 3)
			if outcome != "applied" {
				if write || err == nil || restarted.Attempts != 1 || restarted.Pending == nil {
					t.Fatal("unsafe or uncertain state did not pause")
				}
				if outcome == "lost" {
					if write, err := PlanNativeRamp(&restarted, read, now, true, 3); write || err != nil {
						t.Fatal("explicit recovery should recognize the original without rewriting")
					}
				}
				return
			}
			want := before.Schedule
			want[11].Channels = domain.Channels{13, 6, 5, 25, 0, 8}
			if !write || err != nil || restarted.Attempts != 2 || *restarted.Pending != want {
				t.Fatal("restart did not go directly to the current hour")
			}
			read.Schedule = want
			read.ObservedAt = now.Add(2 * time.Minute)
			if write, err := PlanNativeRamp(&restarted, read, read.ObservedAt, false, 3); write || err == nil {
				t.Fatal("failed to reserve the final write for restoration")
			}
			if write, err := PlanNativeRamp(&restarted, read, read.ObservedAt, true, 3); !write || err != nil || *restarted.Pending != before.Schedule {
				t.Fatal("stop did not propose the exact original")
			}
			read.Schedule = before.Schedule
			if write, err := PlanNativeRamp(&restarted, read, read.ObservedAt, true, 3); write || err != nil || restarted.Pending != nil {
				t.Fatal("verified stop must clear pending without writing")
			}
		})
	}
}

func TestNativeRampOutageAssumptions(t *testing.T) {
	journal := rampFixture()
	journal.Original.Schedule[23].Channels = domain.Channels{}
	journal.Expected = journal.Original.Schedule
	at := time.Date(2026, 12, 22, 10, 30, 0, 0, time.UTC)
	if write, err := PlanNativeRamp(&journal, observation(journal, at), at, false, 2); !write || err != nil {
		t.Fatal("expected 10:30 update")
	}
	frozen := *journal.Pending
	if frozen[10].Channels[0] != 36 || interpolateAt(frozen, at)[0] != 43 {
		t.Fatal("step and interpolating firmware should yield different output")
	}
	if frozen[11].Channels[0] != 50 {
		t.Fatal("outage changed next hour")
	}
	for hour := 12; hour < 24; hour++ {
		if frozen[hour].Channels != (domain.Channels{}) {
			t.Fatalf("outage changed lights-out at hour %d", hour)
		}
	}
	tomorrow := at.Add(23*time.Hour + 30*time.Minute)
	if frozen[tomorrow.Hour()].Channels[0] == journal.Original.Schedule[tomorrow.Hour()].Channels[0] {
		t.Fatal("outage model missed recurring temporary row")
	}
}

func TestNativeRampEligibility(t *testing.T) {
	at := time.Date(2026, 12, 22, 10, 30, 0, 0, time.UTC)
	journal := rampFixture()
	if write, err := PlanNativeRamp(&journal, observation(journal, at), at, false, 0); write || err == nil {
		t.Fatal("unknown write allowance must block changes")
	}
	journal.Original.Schedule[10].MinuteOfDay++
	journal.Expected = journal.Original.Schedule
	if write, err := PlanNativeRamp(&journal, observation(journal, at), at, false, 3); write || err == nil {
		t.Fatal("cannot assume a non-hourly row starts on the hour")
	}
}
