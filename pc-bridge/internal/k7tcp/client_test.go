package k7tcp

import (
	"bytes"
	"io"
	"net"
	"testing"
	"time"
)

type scriptedConn struct {
	net.Conn
	reader    io.Reader
	deadlines int
}

func (c *scriptedConn) Read(p []byte) (int, error) { return c.reader.Read(p) }
func (c *scriptedConn) SetReadDeadline(d time.Time) error {
	c.deadlines++
	return nil
}

func syntheticState(rows int, name string, mode byte) ([]byte, LampState) {
	want := LampState{Valid: true, Name: name, AutoMode: mode != 0, Manual: [Channels]int{1, 2, 3, 4, 5, 6}}
	frame := []byte{0xab, 0xaa, 0xbb, 0x42, 1, 2, 3, 4, 5, 6, byte(rows)}
	for i := 0; i < rows; i++ {
		row := [8]int{i, 10, 11, 12, 13, 14, 15, 50 + i}
		want.Schedule[i] = row
		for _, v := range row {
			frame = append(frame, byte(v))
		}
	}
	frame = append(frame, mode)
	frame = append(frame, name...)
	return append(frame, 0xbb), want
}

var prelude = []byte{0xab, 0xaa, 0xa5, 0xa1}

func TestStateStream(t *testing.T) {
	frame, want := syntheticState(24, "K7_Pro00000", 0)
	frame = append(frame[:len(frame)-1], 0, 0, 0, 0, 0, 0, 0xbb)
	if len(frame) != 222 || frame[202] != 73 || frame[203] != 0 {
		t.Fatal("bad fixture")
	}
	short, shortWant := syntheticState(2, "Mini", 1)
	short[2], short[3] = 0xa5, 0xa1
	legacy, legacyWant := syntheticState(24, "K7_Pro00000", 1)
	for _, tc := range []struct {
		frame []byte
		want  LampState
	}{{frame, want}, {short, shortWant}, {legacy, legacyWant}} {
		for _, prefix := range [][]byte{prelude, nil} {
			stream := append(bytes.Clone(prefix), tc.frame...)
			for split := len(stream); split > 0; split-- {
				c := &scriptedConn{reader: io.MultiReader(bytes.NewReader(stream[:split]), bytes.NewReader(stream[split:]))}
				got, err := readState(c)
				if err != nil || got != tc.want || c.deadlines != 1 {
					t.Fatalf("prefix %x, split %d/%d: err=%v name=%q mode=%t deadlines=%d", prefix, split, len(stream), err, got.Name, got.AutoMode, c.deadlines)
				}
			}
		}
	}
}

func TestInvalidStateStream(t *testing.T) {
	f, _ := syntheticState(24, "K7_Pro00000", 0)
	for n := 0; n < len(f); n++ {
		if _, err := readState(&scriptedConn{reader: bytes.NewReader(f[:n])}); err == nil {
			t.Fatalf("accepted %d bytes", n)
		}
	}
	body := f[:len(f)-1]
	for label, bad := range map[string][]byte{
		"bad magic":       append([]byte{1}, f...),
		"prelude only":    prelude,
		"too many rows":   append(bytes.Clone(f[:10]), 25, 0, 0xbb),
		"12-byte field":   append(bytes.Clone(body), 0, 0xbb),
		"nonzero padding": append(bytes.Clone(body), 0, 0, 0, 0, 0, 'x', 0xbb),
		"overlong":        append(bytes.Clone(body), bytes.Repeat([]byte{0}, 300)...),
	} {
		if _, err := readState(&scriptedConn{reader: bytes.NewReader(bad)}); err == nil {
			t.Errorf("accepted %s", label)
		}
	}
}
