package k7tcp

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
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
			Manual   [Channels]uint8 `json:"manual"`
			AutoMode bool            `json:"auto_mode"`
			Name     string          `json:"name"`
			RowsHex  []string        `json:"rows_hex"`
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

func productionCommand(name string) ([2]byte, bool) {
	commands := map[string][2]byte{
		"sync_time":     cmdSyncTime,
		"set_mode_auto": cmdChangeMode,
		"set_manual":    cmdHandLuminance,
		"preview":       cmdPreviewLuminance,
		"push_schedule": cmdAllSet,
		"read_state":    cmdAllRead,
	}
	command, ok := commands[name]
	return command, ok
}

type packetCapture struct{ bytes.Buffer }

func (c *packetCapture) Read([]byte) (int, error)         { return 0, io.EOF }
func (c *packetCapture) Close() error                     { return nil }
func (c *packetCapture) LocalAddr() net.Addr              { return nil }
func (c *packetCapture) RemoteAddr() net.Addr             { return nil }
func (c *packetCapture) SetDeadline(time.Time) error      { return nil }
func (c *packetCapture) SetReadDeadline(time.Time) error  { return nil }
func (c *packetCapture) SetWriteDeadline(time.Time) error { return nil }

func TestSharedCommandFrameVectors(t *testing.T) {
	vectors := loadSharedProtocolVectors(t)
	for _, vector := range vectors.Commands {
		t.Run(vector.Name, func(t *testing.T) {
			cmd, ok := productionCommand(vector.Name)
			if !ok {
				t.Fatalf("no production command mapping for %q", vector.Name)
			}
			if got, want := cmd[:], sharedHex(t, vector.CommandHex); !bytes.Equal(got, want) {
				t.Fatalf("production command = % x, vector command = % x", got, want)
			}
			conn := &packetCapture{}
			if err := sendPacket(conn, cmd, sharedHex(t, vector.PayloadHex)); err != nil {
				t.Fatal(err)
			}
			if got, want := conn.Bytes(), sharedHex(t, vector.FrameHex); !bytes.Equal(got, want) {
				t.Fatalf("frame = % x, want shared bytes % x", got, want)
			}
		})
	}
}

func TestSharedUTCAndCompleteScheduleVectors(t *testing.T) {
	vectors := loadSharedProtocolVectors(t)
	clockFields := sharedHex(t, vectors.UTC.FieldsHex)
	if len(clockFields) != 3 {
		t.Fatalf("UTC vector has %d fields, want hour/minute/second", len(clockFields))
	}
	if got, want := sharedHex(t, vectors.Commands[0].PayloadHex), clockFields; !bytes.Equal(got, want) {
		t.Fatalf("sync command fixture fields = % x, want shared UTC fields % x", got, want)
	}
	conn := &packetCapture{}
	if err := sendPacket(conn, cmdSyncTime, clockFields); err != nil {
		t.Fatal(err)
	}
	if got, want := conn.Bytes(), sharedHex(t, vectors.UTC.FrameHex); !bytes.Equal(got, want) {
		t.Fatalf("fixed UTC sync frame = % x, want shared bytes % x", got, want)
	}

	// PC Bridge has no injected-clock seam: its production public methods use
	// time.Now(). The deterministic vector therefore checks the actual packet
	// writer with the shared UTC fields; a separate loopback test below checks
	// that the public complete-schedule method preserves the same field layout.
	rows := sharedRows(t, vectors.Schedule.RowsHex)
	if len(rows) != Slots {
		t.Fatalf("schedule vector has %d rows, want %d", len(rows), Slots)
	}
	manualBytes := sharedHex(t, vectors.Schedule.ManualHex)
	if len(manualBytes) != Channels {
		t.Fatalf("schedule manual vector has %d channels", len(manualBytes))
	}
	var manual [Channels]uint8
	copy(manual[:], manualBytes)
	var schedule [Slots][8]uint8
	copy(schedule[:], rows)
	mode := sharedHex(t, vectors.Schedule.ModeHex)
	if len(mode) != 1 || mode[0] != 1 {
		t.Fatalf("unexpected schedule mode bytes % x", mode)
	}

	schedulePayload := sharedHex(t, vectors.Schedule.PayloadHex)
	clockOffset := Channels + 1 + Slots*8 + 1
	if got, want := schedulePayload[clockOffset:], sharedHex(t, vectors.Schedule.UTCFieldsHex); !bytes.Equal(got, want) {
		t.Fatalf("schedule UTC fields = % x, want shared fields % x", got, want)
	}
	if !bytes.Equal(schedulePayload[clockOffset:], clockFields) {
		t.Fatalf("schedule UTC fields % x differ from sync-time UTC fields % x", schedulePayload[clockOffset:], clockFields)
	}
	conn = &packetCapture{}
	if err := sendPacket(conn, cmdAllSet, schedulePayload); err != nil {
		t.Fatal(err)
	}
	if got, want := conn.Bytes(), sharedHex(t, vectors.Schedule.FrameHex); !bytes.Equal(got, want) {
		t.Fatalf("fixed complete-schedule frame = % x, want shared bytes % x", got, want)
	}
}

func TestProductionClockAndScheduleCommandsRetainLocalTimeFields(t *testing.T) {
	vectors := loadSharedProtocolVectors(t)
	previousLocal := time.Local
	time.Local = time.FixedZone("UTC+05:30", 5*60*60+30*60)
	t.Cleanup(func() { time.Local = previousLocal })

	clockStart := time.Now()
	clockFrame := captureProductionRequest(t, 8, func(client Client) error {
		return client.SyncTimeLocal()
	})
	clockEnd := time.Now()
	if got, want := clockFrame[:4], sharedHex(t, vectors.UTC.FrameHex)[:4]; !bytes.Equal(got, want) {
		t.Fatalf("production clock command header = % x, want % x", got, want)
	}
	if !clockFieldsInLocationWindow(clockFrame[4:7], clockStart, clockEnd, time.Local) {
		t.Fatalf("production clock command fields % x are outside the current local-time window", clockFrame[4:7])
	}
	if clockFrame[7] != 0xbb {
		t.Fatalf("production clock terminator = %02x, want bb", clockFrame[7])
	}

	var manual [Channels]uint8
	copy(manual[:], sharedHex(t, vectors.Schedule.ManualHex))
	var schedule [Slots][8]uint8
	copy(schedule[:], sharedRows(t, vectors.Schedule.RowsHex))
	before := time.Now()
	scheduleFrame := captureProductionRequest(t, len(sharedHex(t, vectors.Schedule.FrameHex)), func(client Client) error {
		return client.PushSchedule(manual, schedule, true)
	})
	after := time.Now()
	staticFrame := sharedHex(t, vectors.Schedule.FrameHex)
	clockOffset := len(staticFrame) - 4 // frame header, command, payload, three time bytes, terminator
	if got, want := scheduleFrame[:clockOffset], staticFrame[:clockOffset]; !bytes.Equal(got, want) {
		t.Fatalf("production schedule prefix = % x, want shared schedule prefix % x", got, want)
	}
	if !clockFieldsInLocationWindow(scheduleFrame[clockOffset:clockOffset+3], before, after, time.Local) {
		t.Fatalf("production schedule clock fields % x are outside local-time interval %s..%s", scheduleFrame[clockOffset:clockOffset+3], before.In(time.Local), after.In(time.Local))
	}
	if scheduleFrame[len(scheduleFrame)-1] != 0xbb {
		t.Fatalf("production schedule terminator = %02x, want bb", scheduleFrame[len(scheduleFrame)-1])
	}
}

func captureProductionRequest(t *testing.T, frameLength int, call func(Client) error) []byte {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	type readResult struct {
		frame []byte
		err   error
	}
	read := make(chan readResult, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			read <- readResult{err: err}
			return
		}
		defer conn.Close()
		frame := make([]byte, frameLength)
		_, err = io.ReadFull(conn, frame)
		read <- readResult{frame: frame, err: err}
	}()
	addr := listener.Addr().(*net.TCPAddr)
	client := New("127.0.0.1", addr.Port, time.Second)
	if err := call(client); err != nil {
		t.Fatalf("production request returned error: %v", err)
	}
	result := <-read
	if result.err != nil {
		t.Fatalf("read production request: %v", result.err)
	}
	return result.frame
}

func clockFieldsInLocationWindow(got []byte, start, end time.Time, location *time.Location) bool {
	if len(got) != 3 || end.Before(start) || end.Sub(start) > 10*time.Second {
		return false
	}
	first := start.In(location).Truncate(time.Second)
	last := end.In(location).Truncate(time.Second)
	for at := first; !at.After(last); at = at.Add(time.Second) {
		if bytes.Equal(got, []byte{byte(at.Hour()), byte(at.Minute()), byte(at.Second())}) {
			return true
		}
	}
	return false
}

func TestSharedReadResponseVectors(t *testing.T) {
	vectors := loadSharedProtocolVectors(t)
	for _, vector := range vectors.Responses {
		t.Run(vector.Name, func(t *testing.T) {
			state, err := decodeState(sharedHex(t, vector.FrameHex))
			if err != nil {
				t.Fatal(err)
			}
			if !state.Valid || state.AutoMode != vector.Expected.AutoMode || state.Name != vector.Expected.Name {
				t.Fatalf("decoded state header = %+v, want expected fixture values", state)
			}
			for i, want := range vector.Expected.Manual {
				if state.Manual[i] != int(want) {
					t.Fatalf("decoded manual channel %d = %d, want %d", i, state.Manual[i], want)
				}
			}
			rows := sharedRows(t, vector.Expected.RowsHex)
			if len(rows) != vector.RowCount {
				t.Fatalf("fixture row expectations = %d, want %d", len(rows), vector.RowCount)
			}
			for i, row := range rows {
				var want [8]int
				for j, value := range row {
					want[j] = int(value)
				}
				if got := state.Schedule[i]; got != want {
					t.Fatalf("decoded row %d = %v, want %v", i, got, want)
				}
			}
		})
	}

	// Bytes 2-3 are skipped by the source decoders and are intentionally not
	// assigned a response-command meaning by this fixture set.
	full := sharedHex(t, vectors.Responses[len(vectors.Responses)-1].FrameHex)
	full[2], full[3] = 0x12, 0x34
	state, err := decodeState(full)
	if err != nil || !state.Valid {
		t.Fatalf("opaque response bytes 2-3 were treated as a command: state=%+v err=%v", state, err)
	}
}

func TestSharedMalformedResponseVectors(t *testing.T) {
	vectors := loadSharedProtocolVectors(t)
	for _, vector := range vectors.Malformed {
		t.Run(vector.Name, func(t *testing.T) {
			if _, err := decodeState(sharedHex(t, vector.FrameHex)); err == nil {
				t.Fatal("malformed shared response was accepted")
			}
		})
	}
}

func TestIncompleteRowsAreAcceptedByLegacyPCBridgeDecoder(t *testing.T) {
	vectors := loadSharedProtocolVectors(t)
	for _, vector := range vectors.Responses {
		if vector.RowCount == Slots {
			continue
		}
		t.Run(vector.Name, func(t *testing.T) {
			state, err := decodeState(sharedHex(t, vector.FrameHex))
			if err != nil {
				t.Fatal(err)
			}
			if !state.Valid || len(sharedRows(t, vector.Expected.RowsHex)) != vector.RowCount {
				t.Fatalf("legacy decoder result does not match expected partial row count: %+v", state)
			}
		})
	}
}
