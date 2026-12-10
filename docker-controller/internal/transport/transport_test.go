package transport

import (
	"context"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

func testSchedule() domain.Schedule {
	var schedule domain.Schedule
	for i := range schedule {
		schedule[i].MinuteOfDay = uint16(i * 60)
		schedule[i].Channels = domain.Channels{1, 2, 3, 4, 5, 6}
	}
	return schedule
}

func TestFrameEncodingPreservesWireOrder(t *testing.T) {
	got := encodeFrame(cmdHand, []byte{10, 20, 30, 40, 50, 60})
	want := []byte{0xaa, 0xa5, 0x10, 0x05, 10, 20, 30, 40, 50, 60, 0xbb}
	if string(got) != string(want) {
		t.Fatalf("frame = % x, want % x", got, want)
	}
}

func TestDecodeStateAndRejectMalformedFrames(t *testing.T) {
	frame := validStateFrame()
	state, err := decodeState(frame, time.Unix(1, 0))
	if err != nil {
		t.Fatal(err)
	}
	if state.Model != domain.ModelPro || state.Name != "K7Pro" || state.Schedule[23].MinuteOfDay != 1380 {
		t.Fatalf("unexpected decoded state: %+v", state)
	}
	for name, mutate := range map[string]func([]byte) []byte{
		"magic":          func(b []byte) []byte { b[0] = 0; return b },
		"terminator":     func(b []byte) []byte { b[len(b)-1] = 0; return b },
		"truncated":      func(b []byte) []byte { return b[:len(b)-1] },
		"count":          func(b []byte) []byte { b[10] = 23; return b },
		"channel bounds": func(b []byte) []byte { b[4] = 101; return b },
		"row time":       func(b []byte) []byte { b[11] = 24; return b },
		"unknown model":  func(b []byte) []byte { copy(b[len(b)-12:len(b)-1], []byte("unknown\x00\x00\x00\x00")); return b },
	} {
		t.Run(name, func(t *testing.T) {
			copyOf := append([]byte(nil), frame...)
			if _, err := decodeState(mutate(copyOf), time.Time{}); err == nil {
				t.Fatal("expected malformed frame error")
			}
		})
	}
}

func TestReadStateHandlesFragmentedTCPResponse(t *testing.T) {
	listener := listen(t)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = readFrame(conn)
		_, _ = conn.Write([]byte("K7Pro"))
		frame := validStateFrame()
		_, _ = conn.Write(frame[:7])
		time.Sleep(5 * time.Millisecond)
		_, _ = conn.Write(frame[7:])
	}()
	tr := newTestTransport(t, listener, 30*time.Millisecond, 1)
	state, err := tr.ReadState(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if state.Model != domain.ModelPro || state.Schedule[0].Channels != (domain.Channels{1, 2, 3, 4, 5, 6}) {
		t.Fatalf("bad state: %+v", state)
	}
}

func TestReadStateCancellationReleasesCommandOwner(t *testing.T) {
	listener := listen(t)
	connected := make(chan struct{})
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = readFrame(conn)
		_, _ = conn.Write([]byte("K7Pro"))
		close(connected)
		var b [1]byte
		_, _ = conn.Read(b[:])
	}()
	tr := newTestTransport(t, listener, time.Second, 1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := tr.ReadState(ctx); done <- err }()
	<-connected
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected cancellation")
		}
	case <-time.After(300 * time.Millisecond):
		t.Fatal("cancellation did not release command owner")
	}
}

func TestReadStateDeadlineReturnsOfflineError(t *testing.T) {
	listener := listen(t)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = readFrame(conn)
		_, _ = conn.Write([]byte("K7Pro"))
		var b [1]byte
		_, _ = conn.Read(b[:])
	}()
	tr := newTestTransport(t, listener, 20*time.Millisecond, 1)
	start := time.Now()
	if _, err := tr.ReadState(context.Background()); err == nil {
		t.Fatal("expected state read timeout")
	}
	if time.Since(start) > 250*time.Millisecond {
		t.Fatal("read deadline was not applied")
	}
	if tr.Status().Connection != contracts.ConnectionDisconnected {
		t.Fatalf("offline status not reported: %+v", tr.Status())
	}
}

func TestConcurrentCommandsAreSerializedAndReportNoAckConfidence(t *testing.T) {
	listener := listen(t)
	const callers = 8
	var server sync.WaitGroup
	server.Add(callers)
	go func() {
		for i := 0; i < callers; i++ {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			server.Done()
			_, _ = readFrame(conn)
			_ = conn.Close()
		}
	}()
	tr := newTestTransport(t, listener, 100*time.Millisecond, 1)
	var callersWG sync.WaitGroup
	for i := 0; i < callers; i++ {
		callersWG.Add(1)
		go func(v uint8) {
			defer callersWG.Done()
			if err := tr.SetManual(context.Background(), domain.Channels{v, 0, 0, 0, 0, 0}); err != nil {
				t.Errorf("set manual: %v", err)
			}
		}(uint8(i))
	}
	callersWG.Wait()
	server.Wait()
	status := tr.Status()
	if status.Acknowledgements {
		t.Fatal("ACK confidence must remain false")
	}
	if status.LastCommand != "set_manual" || status.LastAttemptAt == nil || status.LastExchangeAt == nil {
		t.Fatalf("missing status: %+v", status)
	}
}

func TestPushScheduleUsesSingleAttemptAndScheduleCommand(t *testing.T) {
	listener := listen(t)
	got := make(chan []byte, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		frame, _ := readFrame(conn)
		got <- frame
	}()
	tr := newTestTransport(t, listener, 100*time.Millisecond, 4)
	if err := tr.PushSchedule(context.Background(), testSchedule(), domain.Channels{}, contracts.LampAuto); err != nil {
		t.Fatal(err)
	}
	frame := <-got
	if decodeCommand(frame) != cmdAllSet {
		t.Fatalf("command = %04x", decodeCommand(frame))
	}
	if len(frame) != 4+channels+1+domain.ScheduleRows*8+1+3+1 {
		t.Fatalf("unexpected schedule frame length %d", len(frame))
	}
}

func TestConfigValidation(t *testing.T) {
	if _, err := New(Config{SourceIP: "not-an-ip"}); err == nil {
		t.Fatal("expected source IP validation error")
	}
	if _, err := New(Config{Port: 65536}); err == nil {
		t.Fatal("expected port validation error")
	}
	if _, err := New(Config{RetryAttempts: 6}); err == nil {
		t.Fatal("expected retry limit validation error")
	}
}

func TestWriteDeadlineAndSourceBindError(t *testing.T) {
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	tr, err := New(Config{WriteTimeout: 15 * time.Millisecond, RetryAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	err = tr.write(context.Background(), left, make([]byte, 4096))
	if err == nil {
		t.Fatal("expected blocked write to hit its deadline")
	}
	if time.Since(start) > 300*time.Millisecond {
		t.Fatal("write deadline was not applied")
	}

	listener := listen(t)
	port := listener.Addr().(*net.TCPAddr).Port
	transport, err := New(Config{Host: "127.0.0.1", Port: port, SourceIP: "192.0.2.10", ConnectTimeout: 50 * time.Millisecond, RetryAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := transport.SetManual(context.Background(), domain.Channels{}); err == nil {
		t.Fatal("expected unavailable source address bind error")
	}
	if got := transport.Status().LastError; got == "" {
		t.Fatal("source bind error was not exposed in status")
	}
}

func TestRetryBoundedAndStatusOffline(t *testing.T) {
	listener := listen(t)
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	tr, err := New(Config{Host: "127.0.0.1", Port: port, ConnectTimeout: 20 * time.Millisecond, RetryAttempts: 3, RetryBackoff: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	err = tr.SetManual(context.Background(), domain.Channels{})
	if err == nil {
		t.Fatal("expected offline error")
	}
	if time.Since(start) > time.Second {
		t.Fatal("retry exceeded bound")
	}
	status := tr.Status()
	if status.Connection != contracts.ConnectionDisconnected || status.LastError == "" {
		t.Fatalf("bad offline status: %+v", status)
	}
}

func validStateFrame() []byte {
	frame := []byte{response0, response1, 0x10, 0x08}
	frame = append(frame, 0, 0, 0, 0, 0, 0, domain.ScheduleRows)
	for i := 0; i < domain.ScheduleRows; i++ {
		frame = append(frame, byte(i), 0, 1, 2, 3, 4, 5, 6)
	}
	frame = append(frame, 1)
	name := make([]byte, maxNameSize)
	copy(name, "K7Pro")
	frame = append(frame, name...)
	return append(frame, frameEnd)
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	return listener
}

func newTestTransport(t *testing.T, listener net.Listener, readTimeout time.Duration, retries int) *Transport {
	t.Helper()
	port := listener.Addr().(*net.TCPAddr).Port
	tr, err := New(Config{Host: "127.0.0.1", Port: port, ConnectTimeout: 100 * time.Millisecond, ReadTimeout: readTimeout, WriteTimeout: 100 * time.Millisecond, RetryAttempts: retries, RetryBackoff: time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func readFrame(conn net.Conn) ([]byte, error) {
	buf := make([]byte, 0, 220)
	var one [1]byte
	for len(buf) == 0 || buf[len(buf)-1] != frameEnd {
		if _, err := io.ReadFull(conn, one[:]); err != nil {
			return nil, err
		}
		buf = append(buf, one[0])
	}
	return buf, nil
}
