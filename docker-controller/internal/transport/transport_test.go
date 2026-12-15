package transport

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

// fixtureModelEcho comes from the provisional loopback simulator fixture; it
// is test input only and is not treated as verified hardware echo behavior.
var fixtureModelEcho = []byte{response0, response1, 'K', '7', 'P', 'r', 'o', frameEnd}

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
	if !state.ObservedAt.Equal(time.Unix(1, 0)) {
		t.Fatalf("observed time = %s", state.ObservedAt)
	}
	fillerResponse := append([]byte(nil), frame...)
	fillerResponse[2], fillerResponse[3] = 0x12, 0x34
	if _, err := decodeState(fillerResponse, time.Time{}); err != nil {
		t.Fatalf("upstream response filler was treated as a response command: %v", err)
	}
	for name, mutate := range map[string]func([]byte) []byte{
		"magic":                func(b []byte) []byte { b[0] = 0; return b },
		"terminator":           func(b []byte) []byte { b[len(b)-1] = 0; return b },
		"truncated terminator": func(b []byte) []byte { return b[:len(b)-1] },
		"oversized count":      func(b []byte) []byte { b[10] = 25; return b },
		"channel bounds":       func(b []byte) []byte { b[4] = 101; return b },
		"row time":             func(b []byte) []byte { b[11] = 24; return b },
		"oversized name": func(b []byte) []byte {
			return stateFrame(domain.ScheduleRows, []byte("K7Pro1234567"))
		},
		"unknown model": func(b []byte) []byte {
			return stateFrame(domain.ScheduleRows, []byte("UnknownName"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			copyOf := append([]byte(nil), frame...)
			if _, err := decodeState(mutate(copyOf), time.Time{}); err == nil {
				t.Fatal("expected malformed frame error")
			}
		})
	}
}

func TestDecodeStateAcceptsEveryBoundedScheduleRowCount(t *testing.T) {
	for count := 0; count <= domain.ScheduleRows; count++ {
		t.Run(strings.Repeat("r", count), func(t *testing.T) {
			frame := stateFrame(count, []byte("K7Pro"))
			state, err := decodeState(frame, time.Time{})
			if count == domain.ScheduleRows {
				if err != nil {
					t.Fatal(err)
				}
				if state.Schedule[23].MinuteOfDay != 1380 {
					t.Fatalf("last row time = %d", state.Schedule[23].MinuteOfDay)
				}
				return
			}
			if !errors.Is(err, contracts.ErrIncompleteSchedule) {
				t.Fatalf("row count %d error = %v, want ErrIncompleteSchedule", count, err)
			}
			if state != (domain.LampSnapshot{}) {
				t.Fatalf("partial state escaped with incomplete schedule: %+v", state)
			}
		})
	}

	tooMany := stateFrame(0, []byte("K7Pro"))
	tooMany[10] = domain.ScheduleRows + 1
	if _, err := decodeState(tooMany, time.Time{}); err == nil || errors.Is(err, contracts.ErrIncompleteSchedule) {
		t.Fatalf("row count above bound error = %v", err)
	}
}

func TestDecodeStateAcceptsVariableBoundedModelNameLengths(t *testing.T) {
	for length := 0; length <= maxNameSize; length++ {
		name := []byte(strings.Repeat("x", max(0, length-5)) + "K7Pro")
		if length < 5 {
			name = []byte("K7Pro")[:length]
		}
		frame := stateFrame(domain.ScheduleRows-1, name)
		_, err := decodeState(frame, time.Time{})
		if length < 5 {
			if err == nil || !strings.Contains(err.Error(), "unrecognized device model/name") {
				t.Fatalf("name length %d error = %v, want model validation error", length, err)
			}
			continue
		}
		if !errors.Is(err, contracts.ErrIncompleteSchedule) {
			t.Fatalf("name length %d error = %v, expected incomplete schedule after bounded parse", length, err)
		}
		if length >= 5 {
			fullFrame := stateFrame(domain.ScheduleRows, name)
			state, err := decodeState(fullFrame, time.Time{})
			if err != nil {
				t.Fatalf("name length %d: %v", length, err)
			}
			if len(state.Name) != length {
				t.Fatalf("name length %d parsed as %d (%q)", length, len(state.Name), state.Name)
			}
		}
	}
}

func TestReadStateAcceptsPaddedWireName(t *testing.T) {
	const name = "K7_Pro00000"
	frame := stateFrame(domain.ScheduleRows, append([]byte(name), make([]byte, 6)...))
	frame[2], frame[3] = 0x10, 0x08
	// The observed four-byte prelude also starts with the state marker.
	stream := append([]byte{response0, response1, 0xa5, 0xa1}, frame...)
	for label, chunks := range map[string][][]byte{
		"coalesced": {stream},
		"fragmented": {stream[:1], stream[1:4], stream[4:19], stream[19 : len(stream)-7],
			stream[len(stream)-7 : len(stream)-1], stream[len(stream)-1:]},
	} {
		t.Run(label, func(t *testing.T) {
			listener := listen(t)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				request, err := readFrame(conn)
				if err != nil || string(request) != string(encodeFrame(cmdAllRead, nil)) {
					return
				}
				for i, chunk := range chunks {
					if i > 0 {
						time.Sleep(5 * time.Millisecond)
					}
					if _, err := conn.Write(chunk); err != nil {
						return
					}
				}
			}()
			tr := newTestTransport(t, listener, 500*time.Millisecond, 1)
			state, err := tr.ReadState(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if state.Model != domain.ModelPro || state.Name != name || !state.AutoMode || state.Schedule != testSchedule() {
				t.Fatalf("unexpected state: %+v", state)
			}
		})
	}
}

func TestDecodeStateRejectsMalformedPaddedWireName(t *testing.T) {
	name := []byte("K7_Pro00000")
	padded := append(append([]byte(nil), name...), make([]byte, 6)...)
	frame := stateFrame(domain.ScheduleRows, padded)
	if _, ok := locateStateFrame(frame[:len(frame)-1]); ok {
		t.Fatal("locator accepted a missing terminator")
	}
	for label, mutate := range map[string]func([]byte) []byte{
		"nonzero padding":       func(b []byte) []byte { b[len(b)-2] = 'x'; return b },
		"overlong logical name": func(b []byte) []byte { b[len(b)-7] = 'x'; return b },
		"short padded field":    func(b []byte) []byte { return stateFrame(domain.ScheduleRows, padded[:16]) },
		"oversized field":       func(b []byte) []byte { return stateFrame(domain.ScheduleRows, append(padded, 0)) },
		"truncated terminator":  func(b []byte) []byte { return b[:len(b)-1] },
		"row out of order":      func(b []byte) []byte { b[19] = 0; return b },
		"invalid channel":       func(b []byte) []byte { b[13] = 101; return b },
	} {
		t.Run(label, func(t *testing.T) {
			if state, err := decodeState(mutate(append([]byte(nil), frame...)), time.Time{}); err == nil || state != (domain.LampSnapshot{}) {
				t.Fatalf("invalid frame escaped validation: %v", err)
			}
		})
	}
	incomplete := stateFrame(domain.ScheduleRows-1, padded)
	if _, err := decodeState(incomplete, time.Time{}); !errors.Is(err, contracts.ErrIncompleteSchedule) {
		t.Fatalf("expected incomplete schedule error, got %v", err)
	}
	fullField := stateFrame(domain.ScheduleRows, padded)
	fullField[203] = 0
	if state, err := decodeState(fullField, time.Time{}); err != nil || state.AutoMode {
		t.Fatalf("expected Manual mode, got %v, %v", state.AutoMode, err)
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
		request, err := readFrame(conn)
		if err != nil || decodeCommand(request) != cmdAllRead {
			return
		}
		frame := validStateFrame()
		combined := append(append([]byte(nil), fixtureModelEcho...), frame[:7]...)
		_, _ = conn.Write(combined)
		time.Sleep(5 * time.Millisecond)
		_, _ = conn.Write(frame[7:])
	}()
	tr := newTestTransport(t, listener, 500*time.Millisecond, 1)
	state, err := tr.ReadState(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if state.Model != domain.ModelPro || state.Schedule[0].Channels != (domain.Channels{1, 2, 3, 4, 5, 6}) {
		t.Fatalf("bad state: %+v", state)
	}
}

func TestReadStateDoesNotInterpretUnverifiedEchoBytes(t *testing.T) {
	for name, prefix := range map[string][]byte{
		"no echo":          nil,
		"unmarked echo":    {0xaa, 0xa5, 0x10, 0x08, frameEnd, 0x12, 0x34},
		"marker-like echo": fixtureModelEcho,
		"embedded marker":  {response0, response1, 0, 0, 0, 0, 0, 0, 0, 0, 25},
	} {
		t.Run(name, func(t *testing.T) {
			listener := listen(t)
			go func() {
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				request, err := readFrame(conn)
				if err != nil || decodeCommand(request) != cmdAllRead {
					return
				}
				if len(prefix) > 0 {
					_, _ = conn.Write(prefix)
				}
				_, _ = conn.Write(validStateFrame())
			}()
			tr := newTestTransport(t, listener, 500*time.Millisecond, 1)
			state, err := tr.ReadState(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if state.Model != domain.ModelPro {
				t.Fatalf("model = %q", state.Model)
			}
		})
	}
}

func TestReadStateRejectsOversizedResponsePrefix(t *testing.T) {
	listener := listen(t)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = readFrame(conn)
		_, _ = conn.Write(make([]byte, maxEchoSize+maxFrameSize+1))
	}()
	tr := newTestTransport(t, listener, 500*time.Millisecond, 1)
	if _, err := tr.ReadState(context.Background()); err == nil || !strings.Contains(err.Error(), "no bounded response frame") {
		t.Fatalf("oversized response prefix error = %v", err)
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
		_, _ = conn.Write(fixtureModelEcho)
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
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("read error = %v, want context cancellation", err)
		}
	case <-time.After(300 * time.Millisecond):
		t.Fatal("cancellation did not release command owner")
	}
}

func TestReadStateDeadlineCancellationIsNotOverwritten(t *testing.T) {
	listener := listen(t)
	connected := make(chan struct{})
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = readFrame(conn)
		_, _ = conn.Write(fixtureModelEcho)
		close(connected)
		var b [1]byte
		_, _ = conn.Read(b[:])
	}()
	tr := newTestTransport(t, listener, time.Second, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	start := time.Now()
	done := make(chan error, 1)
	go func() { _, err := tr.ReadState(ctx); done <- err }()
	<-connected
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("read error = %v, want context deadline", err)
		}
	case <-time.After(300 * time.Millisecond):
		t.Fatal("context deadline was overwritten by a later socket deadline")
	}
	if time.Since(start) > 250*time.Millisecond {
		t.Fatal("deadline cancellation did not interrupt the read promptly")
	}
}

func TestReadStateReturnsIncompleteScheduleWithoutBlockingStatus(t *testing.T) {
	listener := listen(t)
	requestRead := make(chan struct{})
	continueRead := make(chan struct{})
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = readFrame(conn)
		_, _ = conn.Write(fixtureModelEcho)
		close(requestRead)
		<-continueRead
		_, _ = conn.Write(stateFrame(domain.ScheduleRows-1, []byte("K7Pro")))
	}()
	tr := newTestTransport(t, listener, 2*time.Second, 1)
	readDone := make(chan error, 1)
	go func() { _, err := tr.ReadState(context.Background()); readDone <- err }()
	<-requestRead
	start := time.Now()
	status := tr.Status()
	if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
		t.Fatalf("status blocked for %s during lamp read", elapsed)
	}
	if status.LastCommand != "read_state" || status.LastAttemptAt == nil {
		t.Fatalf("status snapshot missing in-flight attempt: %+v", status)
	}
	close(continueRead)
	if err := <-readDone; !errors.Is(err, contracts.ErrIncompleteSchedule) {
		t.Fatalf("incomplete state error = %v", err)
	}
	finalStatus := tr.Status()
	if finalStatus.Connection != contracts.ConnectionConnected || finalStatus.LastExchangeAt == nil {
		t.Fatalf("completed TCP response with parse error must remain transport-connected: %+v", finalStatus)
	}
	if !strings.Contains(finalStatus.LastError, contracts.ErrIncompleteSchedule.Error()) {
		t.Fatalf("parse error missing from transport status: %+v", finalStatus)
	}
}

func TestCanceledQueuedCommandDoesNotReachLamp(t *testing.T) {
	listener := listen(t)
	tr := newTestTransport(t, listener, 100*time.Millisecond, 1)
	tr.owner <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	started := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		close(started)
		done <- tr.SetManual(ctx, domain.Channels{})
	}()
	<-started
	time.Sleep(10 * time.Millisecond)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("queued command error = %v", err)
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("queued command did not return after cancellation")
	}
	<-tr.owner
	_ = listener.(*net.TCPListener).SetDeadline(time.Now().Add(60 * time.Millisecond))
	if conn, err := listener.Accept(); err == nil {
		_ = conn.Close()
		t.Fatal("canceled command connected after command owner was released")
	} else if !isTimeout(err) {
		t.Fatalf("listener accept error = %v", err)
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
		_, _ = conn.Write(fixtureModelEcho)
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

func TestClockAndSchedulePayloadsUseUTC(t *testing.T) {
	location := time.FixedZone("UTC+05:30", 5*60*60+30*60)
	at := time.Date(2025, time.March, 4, 1, 2, 3, 0, location)
	if got, want := encodeTime(at), []byte{19, 32, 3}; string(got) != string(want) {
		t.Fatalf("clock payload = %v, want UTC %v", got, want)
	}
	data := encodeSchedule(testSchedule(), domain.Channels{}, 1, at)
	clockOffset := channels + 1 + domain.ScheduleRows*8 + 1
	if got, want := data[clockOffset:], []byte{19, 32, 3}; string(got) != string(want) {
		t.Fatalf("schedule clock payload = %v, want UTC %v", got, want)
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
			_, _ = readFrame(conn)
			_ = conn.Close()
			server.Done()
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
	at := time.Date(2026, 12, 14, 1, 23, 45, 0, time.FixedZone("fixture", 3600))
	if err := tr.PushSchedule(context.Background(), testSchedule(), domain.Channels{}, contracts.LampAuto, at); err != nil {
		t.Fatal(err)
	}
	frame := <-got
	if decodeCommand(frame) != cmdAllSet {
		t.Fatalf("command = %04x", decodeCommand(frame))
	}
	if len(frame) != 4+channels+1+domain.ScheduleRows*8+1+3+1 {
		t.Fatalf("unexpected schedule frame length %d", len(frame))
	}
	if got := frame[len(frame)-4 : len(frame)-1]; got[0] != 0 || got[1] != 23 || got[2] != 45 {
		t.Fatalf("ALL_SET clock = %v, want UTC 00:23:45", got)
	}
}

func TestConfigValidation(t *testing.T) {
	defaults, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := defaults.config.ConnectTimeout, 500*time.Millisecond; got != want {
		t.Fatalf("default connect timeout = %s, want %s", got, want)
	}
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

func TestStatusSnapshotDoesNotExposeMutableTimestamps(t *testing.T) {
	tr, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	attempt := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
	exchange := attempt.Add(time.Second)
	tr.statusMu.Lock()
	tr.status.LastAttemptAt = &attempt
	tr.status.LastExchangeAt = &exchange
	tr.statusMu.Unlock()

	snapshot := tr.Status()
	*snapshot.LastAttemptAt = time.Time{}
	*snapshot.LastExchangeAt = time.Time{}
	current := tr.Status()
	if !current.LastAttemptAt.Equal(attempt) || !current.LastExchangeAt.Equal(exchange) {
		t.Fatalf("mutating returned status changed internal timestamps: %+v", current)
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

func validStateFrame() []byte { return stateFrame(domain.ScheduleRows, []byte("K7Pro")) }

func stateFrame(rowCount int, modelName []byte) []byte {
	frame := []byte{response0, response1, 0, 0, 0, 0, 0, 0, 0, 0, byte(rowCount)}
	for i := 0; i < rowCount; i++ {
		frame = append(frame, byte(i), 0, 1, 2, 3, 4, 5, 6)
	}
	frame = append(frame, 1)
	frame = append(frame, modelName...)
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

func isTimeout(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}
