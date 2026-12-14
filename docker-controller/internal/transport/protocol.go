// Package transport implements the serialized TCP protocol used by K7 lamps.
package transport

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

const (
	frameStart0         = 0xaa
	frameStart1         = 0xa5
	frameEnd            = 0xbb
	response0           = 0xab
	response1           = 0xaa
	channels            = domain.ChannelCount
	maxNameSize         = 11
	paddedNameFieldSize = 17
	maxRows             = domain.ScheduleRows
	maxEchoSize         = 32
	maxFrameSize        = 4 + channels + 1 + maxRows*8 + 1 + paddedNameFieldSize + 1
)

type command uint16

const (
	cmdSyncTime command = 0x1003
	cmdMode     command = 0x1004
	cmdHand     command = 0x1005
	cmdPreview  command = 0x1006
	cmdAllSet   command = 0x1007
	cmdAllRead  command = 0x1008
)

func (c command) String() string {
	switch c {
	case cmdSyncTime:
		return "sync_time"
	case cmdMode:
		return "set_mode"
	case cmdHand:
		return "set_manual"
	case cmdPreview:
		return "preview"
	case cmdAllSet:
		return "push_schedule"
	case cmdAllRead:
		return "read_state"
	default:
		return fmt.Sprintf("command_%04x", uint16(c))
	}
}

func encodeFrame(cmd command, data []byte) []byte {
	frame := make([]byte, 0, 5+len(data))
	frame = append(frame, frameStart0, frameStart1, byte(cmd>>8), byte(cmd))
	frame = append(frame, data...)
	return append(frame, frameEnd)
}

func decodeState(frame []byte, observedAt time.Time) (domain.LampSnapshot, error) {
	if len(frame) < 4+channels+1+1+1 {
		return domain.LampSnapshot{}, fmt.Errorf("read state: frame too short: %d bytes", len(frame))
	}
	if len(frame) > maxFrameSize {
		return domain.LampSnapshot{}, fmt.Errorf("read state: frame exceeds %d bytes: %d", maxFrameSize, len(frame))
	}
	if frame[0] != response0 || frame[1] != response1 {
		return domain.LampSnapshot{}, fmt.Errorf("read state: invalid response magic %02x %02x", frame[0], frame[1])
	}
	// Upstream response decoders skip bytes 2–3; they are not a response
	// command field. The request command is validated by frame encoding/tests.
	pos := 4
	var out domain.LampSnapshot
	copy(out.Manual[:], frame[pos:pos+channels])
	if err := out.Manual.Validate(); err != nil {
		return domain.LampSnapshot{}, fmt.Errorf("read state manual channels: %w", err)
	}
	pos += channels
	count := int(frame[pos])
	pos++
	if count > maxRows {
		return domain.LampSnapshot{}, fmt.Errorf("read state: invalid schedule row count %d (maximum %d)", count, maxRows)
	}
	minimumLength := 4 + channels + 1 + count*8 + 1 + 1
	if len(frame) < minimumLength {
		return domain.LampSnapshot{}, fmt.Errorf("read state: truncated frame for %d rows: %d bytes", count, len(frame))
	}
	modePos := pos + count*8
	namePos := modePos + 1
	nameLen := len(frame) - namePos - 1
	if nameLen < 0 || (nameLen > maxNameSize && nameLen != paddedNameFieldSize) {
		return domain.LampSnapshot{}, fmt.Errorf("read state: invalid wire name field length %d", nameLen)
	}
	if frame[len(frame)-1] != frameEnd {
		return domain.LampSnapshot{}, fmt.Errorf("read state: invalid terminator %02x", frame[len(frame)-1])
	}
	previousMinute := -1
	for i := 0; i < count; i++ {
		row := frame[pos : pos+8]
		hour, minute := int(row[0]), int(row[1])
		if hour > 23 || minute > 59 {
			return domain.LampSnapshot{}, fmt.Errorf("read state: invalid time in row %d: %02d:%02d", i, hour, minute)
		}
		minuteOfDay := hour*60 + minute
		if minuteOfDay <= previousMinute {
			return domain.LampSnapshot{}, fmt.Errorf("read state: row %d time %02d:%02d is not after previous row", i, hour, minute)
		}
		previousMinute = minuteOfDay
		out.Schedule[i].MinuteOfDay = uint16(minuteOfDay)
		copy(out.Schedule[i].Channels[:], row[2:])
		if err := out.Schedule[i].Channels.Validate(); err != nil {
			return domain.LampSnapshot{}, fmt.Errorf("read state schedule row %d: %w", i, err)
		}
		pos += 8
	}
	out.AutoMode = frame[modePos] != 0
	// The observed 17-byte field extends the padding, not the logical name.
	name := bytes.TrimRight(frame[namePos:namePos+nameLen], "\x00")
	if len(name) > maxNameSize || bytes.IndexByte(name, 0) >= 0 {
		return domain.LampSnapshot{}, fmt.Errorf("read state: invalid name length or zero padding")
	}
	out.Name = string(name)
	out.Model = identifyModel(out.Name)
	if out.Model == "" {
		return domain.LampSnapshot{}, fmt.Errorf("read state: unrecognized device model/name %q", out.Name)
	}
	if count != domain.ScheduleRows {
		return domain.LampSnapshot{}, fmt.Errorf("read state: got %d of %d schedule rows: %w", count, domain.ScheduleRows, contracts.ErrIncompleteSchedule)
	}
	if err := out.Schedule.Validate(); err != nil {
		return domain.LampSnapshot{}, fmt.Errorf("read state schedule: %w", err)
	}
	out.ObservedAt = observedAt
	return out, nil
}

func identifyModel(name string) domain.DeviceModel {
	s := strings.ToLower(strings.TrimSpace(name))
	s = strings.NewReplacer(" ", "", "-", "", "_", "").Replace(s)
	switch {
	case strings.Contains(s, "k7mini"):
		return domain.ModelMini
	case strings.Contains(s, "k7pro"):
		return domain.ModelPro
	default:
		return ""
	}
}

func encodeSchedule(schedule domain.Schedule, manual domain.Channels, mode byte, at time.Time) []byte {
	data := make([]byte, 0, channels+1+domain.ScheduleRows*8+1+3)
	data = append(data, manual[:]...)
	data = append(data, domain.ScheduleRows)
	for _, row := range schedule {
		data = append(data, byte(row.MinuteOfDay/60), byte(row.MinuteOfDay%60))
		data = append(data, row.Channels[:]...)
	}
	utc := at.UTC()
	data = append(data, mode, byte(utc.Hour()), byte(utc.Minute()), byte(utc.Second()))
	return data
}

func encodeTime(at time.Time) []byte {
	utc := at.UTC()
	return []byte{byte(utc.Hour()), byte(utc.Minute()), byte(utc.Second())}
}

func decodeCommand(frame []byte) command { return command(binary.BigEndian.Uint16(frame[2:4])) }
