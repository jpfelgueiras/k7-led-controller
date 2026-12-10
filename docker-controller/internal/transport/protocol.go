// Package transport implements the serialized TCP protocol used by K7 lamps.
package transport

import (
	"encoding/binary"
	"fmt"
	"strings"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

const (
	frameStart0 = 0xaa
	frameStart1 = 0xa5
	frameEnd    = 0xbb
	response0   = 0xab
	response1   = 0xaa
	channels    = domain.ChannelCount
	maxNameSize = 11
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
	if len(frame) < 4+channels+1+1+maxNameSize+1 {
		return domain.LampSnapshot{}, fmt.Errorf("read state: frame too short: %d bytes", len(frame))
	}
	if frame[0] != response0 || frame[1] != response1 {
		return domain.LampSnapshot{}, fmt.Errorf("read state: invalid response magic %02x %02x", frame[0], frame[1])
	}
	if decodeCommand(frame) != cmdAllRead {
		return domain.LampSnapshot{}, fmt.Errorf("read state: unexpected response command %04x", decodeCommand(frame))
	}
	if frame[len(frame)-1] != frameEnd {
		return domain.LampSnapshot{}, fmt.Errorf("read state: invalid terminator %02x", frame[len(frame)-1])
	}
	pos := 4
	var out domain.LampSnapshot
	copy(out.Manual[:], frame[pos:pos+channels])
	pos += channels
	count := int(frame[pos])
	pos++
	if count != domain.ScheduleRows {
		return domain.LampSnapshot{}, fmt.Errorf("read state: expected %d schedule rows, got %d", domain.ScheduleRows, count)
	}
	if len(frame) != pos+count*8+1+maxNameSize+1 {
		return domain.LampSnapshot{}, fmt.Errorf("read state: invalid frame length %d for %d rows", len(frame), count)
	}
	for i := 0; i < count; i++ {
		row := frame[pos : pos+8]
		hour, minute := int(row[0]), int(row[1])
		if hour > 23 || minute > 59 {
			return domain.LampSnapshot{}, fmt.Errorf("read state: invalid time in row %d: %02d:%02d", i, hour, minute)
		}
		out.Schedule[i].MinuteOfDay = uint16(hour*60 + minute)
		copy(out.Schedule[i].Channels[:], row[2:])
		pos += 8
	}
	if err := out.Manual.Validate(); err != nil {
		return domain.LampSnapshot{}, fmt.Errorf("read state manual channels: %w", err)
	}
	if err := out.Schedule.Validate(); err != nil {
		return domain.LampSnapshot{}, fmt.Errorf("read state schedule: %w", err)
	}
	out.AutoMode = frame[pos] != 0
	pos++
	name := frame[pos : pos+maxNameSize]
	if end := strings.IndexByte(string(name), 0); end >= 0 {
		name = name[:end]
	}
	out.Name = string(name)
	out.Model = identifyModel(out.Name)
	if out.Model == "" {
		return domain.LampSnapshot{}, fmt.Errorf("read state: unrecognized device model/name %q", out.Name)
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
	data = append(data, mode, byte(at.Hour()), byte(at.Minute()), byte(at.Second()))
	return data
}

func encodeTime(at time.Time) []byte {
	return []byte{byte(at.Hour()), byte(at.Minute()), byte(at.Second())}
}

func decodeCommand(frame []byte) command { return command(binary.BigEndian.Uint16(frame[2:4])) }
