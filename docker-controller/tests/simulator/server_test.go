package simulator

import (
	"errors"
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

func TestReadAllModes(t *testing.T) {
	cases := []struct {
		name    string
		mode    Mode
		valid   bool
		partial bool
	}{
		{name: "successful state", mode: Success, valid: true},
		{name: "delayed state", mode: Delayed, valid: true},
		{name: "fragmented state", mode: Fragmented, valid: true},
		{name: "bad magic", mode: BadMagic},
		{name: "bad terminator", mode: BadTerminator},
		{name: "bad length", mode: BadLength},
		{name: "mid-response disconnect", mode: DisconnectMidBody, partial: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, err := Start(Options{Mode: tc.mode, Delay: 15 * time.Millisecond, FragmentPause: time.Millisecond, Name: "K7Pro", AutoMode: true})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			conn, err := net.DialTimeout("tcp", s.Addr(), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(time.Second))
			if _, err := conn.Write([]byte{0xaa, 0xa5, 0x10, 0x08, 0xbb}); err != nil {
				t.Fatal(err)
			}
			got, err := io.ReadAll(conn)
			if err != nil {
				t.Fatal(err)
			}
			if tc.valid {
				response := responsePart(got)
				if len(response) < 11 || response[0] != 0xab || response[len(response)-1] != 0xbb {
					t.Fatalf("expected framed read response, got %x", got)
				}
				if tc.mode == Fragmented && len(response) <= 11 {
					t.Fatalf("fragmentation fixture was unexpectedly short: %x", got)
				}
			}
			if tc.partial && len(got) == 0 {
				t.Fatal("expected partial response before disconnect")
			}
			response := responsePart(got)
			if tc.mode == BadMagic && len(response) > 0 && response[0] == 0xab {
				t.Fatalf("expected malformed magic, got %x", response[:2])
			}
			if tc.mode == BadTerminator && len(response) > 0 && response[len(response)-1] == 0xbb {
				t.Fatalf("expected malformed terminator")
			}
			if tc.mode == BadLength && (len(response) <= 10 || response[10] <= 24) {
				t.Fatalf("expected invalid row count, got %x", response)
			}
		})
	}
}

func TestReadResponseSupportsAdvertisedScheduleCounts(t *testing.T) {
	for _, count := range []int{0, 1, 23, 24} {
		t.Run(fmt.Sprintf("rows_%d", count), func(t *testing.T) {
			schedule := make([][8]byte, count)
			for i := range schedule {
				schedule[i][0] = byte(i)
			}
			s, err := Start(Options{Schedule: schedule, Name: "K7Pro"})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()

			conn, err := net.DialTimeout("tcp", s.Addr(), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(time.Second))
			if _, err := conn.Write([]byte{0xaa, 0xa5, 0x10, 0x08, 0xbb}); err != nil {
				t.Fatal(err)
			}
			frame, err := io.ReadAll(conn)
			if err != nil {
				t.Fatal(err)
			}
			response := responsePart(frame)
			if len(response) != 24+8*count {
				t.Fatalf("response length = %d, want %d for %d rows: %x", len(response), 24+8*count, count, response)
			}
			if got := int(response[10]); got != count {
				t.Fatalf("advertised row count = %d, want %d", got, count)
			}
			for i := range schedule {
				if got := response[11+i*8]; got != byte(i) {
					t.Errorf("row %d starts with %d, want %d", i, got, i)
				}
			}
			if response[len(response)-1] != 0xbb {
				t.Fatalf("response terminator = %02x, want bb", response[len(response)-1])
			}
		})
	}
}

func TestStartRejectsMoreThanTwentyFourScheduleRows(t *testing.T) {
	if _, err := Start(Options{Schedule: make([][8]byte, 25)}); err == nil {
		t.Fatal("expected simulator to reject more than 24 schedule rows")
	}
}

func TestSilentTimeoutAndClose(t *testing.T) {
	s, err := Start(Options{Mode: Silent})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialTimeout("tcp", s.Addr(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write([]byte{0xaa, 0xa5, 0x10, 0x08, 0xbb}); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(20 * time.Millisecond))
	var one [1]byte
	if _, err := conn.Read(one[:]); err == nil {
		t.Fatal("silent mode unexpectedly produced a response")
	}
	_ = conn.Close()
	start := time.Now()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > time.Second {
		t.Fatal("Close did not stop silent handler promptly")
	}
}

func TestRefusalAndRecovery(t *testing.T) {
	addr, err := StartRefusal()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := net.DialTimeout("tcp", addr, 100*time.Millisecond); err == nil {
		t.Fatal("expected connection refusal")
	}
	s, err := Start(Options{Script: []Mode{BadMagic, Success}, Name: "K7Pro"})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i, wantMagic := range []byte{0, 0xab} {
		conn, err := net.DialTimeout("tcp", s.Addr(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = conn.Write([]byte{0xaa, 0xa5, 0x10, 0x08, 0xbb})
		_ = conn.SetReadDeadline(time.Now().Add(time.Second))
		buf, err := io.ReadAll(conn)
		_ = conn.Close()
		if err != nil {
			t.Fatal(err)
		}
		response := responsePart(buf)
		if len(response) < 2 || response[0] != wantMagic {
			t.Fatalf("connection %d: want response magic %02x, got %x", i, wantMagic, response)
		}
	}
}

func responsePart(frame []byte) []byte {
	if len(frame) >= len(readEcho) && string(frame[:len(readEcho)]) == string(readEcho) {
		return frame[len(readEcho):]
	}
	return frame
}

func TestResponseUnknownCommandsDoNotInventACK(t *testing.T) {
	s, err := Start(Options{Mode: Success})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	conn, err := net.DialTimeout("tcp", s.Addr(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Millisecond))
	_, _ = conn.Write([]byte{0xaa, 0xa5, 0x10, 0x05, 1, 2, 3, 4, 5, 6, 0xbb})
	var one [1]byte
	_, err = conn.Read(one[:])
	var netErr net.Error
	if err == nil || (!errors.As(err, &netErr) && !errors.Is(err, io.EOF)) {
		t.Fatalf("expected no fabricated ACK (deadline/close), got %v", err)
	}
}
