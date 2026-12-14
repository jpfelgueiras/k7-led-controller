package transport

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

type sharedProtocolVectors struct {
	UTC struct {
		Instant    string `json:"instant"`
		FieldsHex  string `json:"utc_fields_hex"`
		CommandHex string `json:"command_hex"`
		FrameHex   string `json:"frame_hex"`
	} `json:"utc_time"`
	Commands []struct {
		Name       string `json:"name"`
		CommandHex string `json:"command_hex"`
		PayloadHex string `json:"payload_hex"`
		FrameHex   string `json:"frame_hex"`
	} `json:"commands"`
	Schedule struct {
		ManualHex    string   `json:"manual_hex"`
		RowsHex      []string `json:"rows_hex"`
		ModeHex      string   `json:"mode_hex"`
		UTCFieldsHex string   `json:"utc_fields_hex"`
		PayloadHex   string   `json:"payload_hex"`
		FrameHex     string   `json:"frame_hex"`
	} `json:"schedule"`
	Responses []struct {
		Name     string `json:"name"`
		RowCount int    `json:"row_count"`
		FrameHex string `json:"frame_hex"`
		Expected struct {
			Manual   [domain.ChannelCount]uint8 `json:"manual"`
			AutoMode bool                       `json:"auto_mode"`
			Name     string                     `json:"name"`
			RowsHex  []string                   `json:"rows_hex"`
		} `json:"expected"`
	} `json:"responses"`
	Malformed []struct {
		Name     string `json:"name"`
		FrameHex string `json:"frame_hex"`
	} `json:"malformed_responses"`
}

func loadSharedProtocolVectors(t *testing.T) sharedProtocolVectors {
	t.Helper()
	_, source, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller did not return the test source path")
	}
	path := filepath.Join(filepath.Dir(source), "..", "..", "..", "docs", "docker-controller", "protocol-vectors", "k7-tcp-v1.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read shared protocol vectors %s: %v", path, err)
	}
	var vectors sharedProtocolVectors
	if err := json.Unmarshal(data, &vectors); err != nil {
		t.Fatalf("decode shared protocol vectors: %v", err)
	}
	if len(vectors.Commands) == 0 || len(vectors.Responses) == 0 {
		t.Fatal("shared protocol vector file is empty")
	}
	return vectors
}

func sharedHex(t *testing.T, value string) []byte {
	t.Helper()
	decoded, err := hex.DecodeString(strings.ReplaceAll(value, " ", ""))
	if err != nil {
		t.Fatalf("decode hex %q: %v", value, err)
	}
	return decoded
}

func sharedRows(t *testing.T, rowsHex []string) [][8]uint8 {
	t.Helper()
	rows := make([][8]uint8, len(rowsHex))
	for i, rowHex := range rowsHex {
		row := sharedHex(t, rowHex)
		if len(row) != 8 {
			t.Fatalf("shared row %d has %d bytes, want 8", i, len(row))
		}
		copy(rows[i][:], row)
	}
	return rows
}

func TestSharedCommandFrameVectors(t *testing.T) {
	vectors := loadSharedProtocolVectors(t)
	productionCommands := map[string]command{
		"sync_time":     cmdSyncTime,
		"set_mode_auto": cmdMode,
		"set_manual":    cmdHand,
		"preview":       cmdPreview,
		"push_schedule": cmdAllSet,
		"read_state":    cmdAllRead,
	}
	for _, vector := range vectors.Commands {
		t.Run(vector.Name, func(t *testing.T) {
			cmd, ok := productionCommands[vector.Name]
			if !ok {
				t.Fatalf("no production command mapping for %q", vector.Name)
			}
			wantCommand := sharedHex(t, vector.CommandHex)
			if got := []byte{byte(cmd >> 8), byte(cmd)}; !bytes.Equal(got, wantCommand) {
				t.Fatalf("production command = % x, vector command = % x", got, wantCommand)
			}
			payload := sharedHex(t, vector.PayloadHex)
			want := sharedHex(t, vector.FrameHex)
			if got := encodeFrame(cmd, payload); !bytes.Equal(got, want) {
				t.Fatalf("frame = % x, want shared bytes % x", got, want)
			}
		})
	}
}

func TestSharedUTCAndCompleteScheduleVectors(t *testing.T) {
	vectors := loadSharedProtocolVectors(t)
	at, err := time.Parse(time.RFC3339, vectors.UTC.Instant)
	if err != nil {
		t.Fatalf("parse UTC vector instant: %v", err)
	}
	wantUTCFields := sharedHex(t, vectors.UTC.FieldsHex)
	if got := encodeTime(at); !bytes.Equal(got, wantUTCFields) {
		t.Fatalf("UTC clock fields = % x, want shared fields % x", got, wantUTCFields)
	}
	if got, want := sharedHex(t, vectors.Commands[0].PayloadHex), wantUTCFields; !bytes.Equal(got, want) {
		t.Fatalf("sync command fixture fields = % x, want shared UTC fields % x", got, want)
	}
	if got, want := encodeFrame(cmdSyncTime, encodeTime(at)), sharedHex(t, vectors.UTC.FrameHex); !bytes.Equal(got, want) {
		t.Fatalf("sync-time frame = % x, want shared bytes % x", got, want)
	}

	rows := sharedRows(t, vectors.Schedule.RowsHex)
	if len(rows) != domain.ScheduleRows {
		t.Fatalf("schedule vector has %d rows, want %d", len(rows), domain.ScheduleRows)
	}
	manualBytes := sharedHex(t, vectors.Schedule.ManualHex)
	if len(manualBytes) != domain.ChannelCount {
		t.Fatalf("schedule manual vector has %d channels", len(manualBytes))
	}
	var manual domain.Channels
	copy(manual[:], manualBytes)
	var schedule domain.Schedule
	for i, row := range rows {
		schedule[i].MinuteOfDay = uint16(int(row[0])*60 + int(row[1]))
		copy(schedule[i].Channels[:], row[2:])
	}
	if err := schedule.Validate(); err != nil {
		t.Fatalf("shared schedule vector is invalid: %v", err)
	}
	mode := sharedHex(t, vectors.Schedule.ModeHex)
	if len(mode) != 1 {
		t.Fatalf("schedule mode vector has %d bytes", len(mode))
	}
	gotPayload := encodeSchedule(schedule, manual, mode[0], at)
	clockOffset := domain.ChannelCount + 1 + domain.ScheduleRows*8 + 1
	if got, want := gotPayload[clockOffset:], sharedHex(t, vectors.Schedule.UTCFieldsHex); !bytes.Equal(got, want) {
		t.Fatalf("schedule UTC fields = % x, want shared fields % x", got, want)
	}
	if !bytes.Equal(gotPayload[clockOffset:], wantUTCFields) {
		t.Fatalf("schedule UTC fields % x differ from sync-time UTC fields % x", gotPayload[clockOffset:], wantUTCFields)
	}
	if want := sharedHex(t, vectors.Schedule.PayloadHex); !bytes.Equal(gotPayload, want) {
		t.Fatalf("schedule payload = % x, want shared bytes % x", gotPayload, want)
	}
	if got, want := encodeFrame(cmdAllSet, gotPayload), sharedHex(t, vectors.Schedule.FrameHex); !bytes.Equal(got, want) {
		t.Fatalf("complete schedule frame = % x, want shared bytes % x", got, want)
	}
}

func TestSharedReadResponseVectors(t *testing.T) {
	vectors := loadSharedProtocolVectors(t)
	for _, vector := range vectors.Responses {
		t.Run(vector.Name, func(t *testing.T) {
			frame := sharedHex(t, vector.FrameHex)
			state, err := decodeState(frame, time.Time{})
			if vector.RowCount < domain.ScheduleRows {
				if !errors.Is(err, contracts.ErrIncompleteSchedule) {
					t.Fatalf("row count %d error = %v, want ErrIncompleteSchedule", vector.RowCount, err)
				}
				if state != (domain.LampSnapshot{}) {
					t.Fatalf("partial state escaped failed read: %+v", state)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if state.Manual != (domain.Channels(vector.Expected.Manual)) || state.AutoMode != vector.Expected.AutoMode || state.Name != vector.Expected.Name || state.Model != domain.ModelPro {
				t.Fatalf("decoded state header = %+v, want expected manual/mode/name/model", state)
			}
			rows := sharedRows(t, vector.Expected.RowsHex)
			if len(rows) != domain.ScheduleRows {
				t.Fatalf("full response fixture expected %d rows", len(rows))
			}
			for i, row := range rows {
				wantMinute := uint16(int(row[0])*60 + int(row[1]))
				var wantChannels domain.Channels
				copy(wantChannels[:], row[2:])
				if got := state.Schedule[i]; got.MinuteOfDay != wantMinute || got.Channels != wantChannels {
					t.Fatalf("decoded row %d = %+v, want minute %d channels %v", i, got, wantMinute, wantChannels)
				}
			}
		})
	}

	// Bytes 2-3 are skipped by the source decoders and are intentionally not
	// assigned a response-command meaning by this fixture set.
	full := sharedHex(t, vectors.Responses[len(vectors.Responses)-1].FrameHex)
	full[2], full[3] = 0x12, 0x34
	if _, err := decodeState(full, time.Time{}); err != nil {
		t.Fatalf("opaque response bytes 2-3 were treated as a command: %v", err)
	}
}

func TestSharedMalformedResponseVectors(t *testing.T) {
	vectors := loadSharedProtocolVectors(t)
	for _, vector := range vectors.Malformed {
		t.Run(vector.Name, func(t *testing.T) {
			if _, err := decodeState(sharedHex(t, vector.FrameHex), time.Time{}); err == nil {
				t.Fatal("malformed shared response was accepted")
			}
		})
	}
}
