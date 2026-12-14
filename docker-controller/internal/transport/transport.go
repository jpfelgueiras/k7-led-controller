package transport

import (
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/contracts"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
)

// Config controls one lamp endpoint. Retries includes the initial attempt and
// is capped to avoid unbounded command replay.
type Config struct {
	Host           string
	Port           int
	SourceIP       string
	ConnectTimeout time.Duration
	ReadTimeout    time.Duration
	WriteTimeout   time.Duration
	RetryAttempts  int
	RetryBackoff   time.Duration
}

func (c Config) normalized() (Config, error) {
	if c.Host == "" {
		c.Host = "192.168.4.1"
	}
	if c.Port == 0 {
		c.Port = 8266
	}
	if c.Port < 1 || c.Port > 65535 {
		return c, fmt.Errorf("lamp port must be between 1 and 65535")
	}
	if c.ConnectTimeout == 0 {
		c.ConnectTimeout = 500 * time.Millisecond
	}
	if c.ReadTimeout == 0 {
		c.ReadTimeout = 5 * time.Second
	}
	if c.WriteTimeout == 0 {
		c.WriteTimeout = 2 * time.Second
	}
	if c.ConnectTimeout < 0 || c.ReadTimeout <= 0 || c.WriteTimeout <= 0 {
		return c, fmt.Errorf("transport timeouts must be positive")
	}
	if c.RetryAttempts == 0 {
		c.RetryAttempts = 2
	}
	if c.RetryAttempts < 1 || c.RetryAttempts > 5 {
		return c, fmt.Errorf("retry attempts must be between 1 and 5")
	}
	if c.RetryBackoff == 0 {
		c.RetryBackoff = 100 * time.Millisecond
	}
	if c.RetryBackoff < 0 {
		return c, fmt.Errorf("retry backoff must not be negative")
	}
	if c.SourceIP != "" && net.ParseIP(c.SourceIP) == nil {
		return c, fmt.Errorf("invalid source IP %q", c.SourceIP)
	}
	if c.Host == "" {
		return c, fmt.Errorf("lamp host is required")
	}
	return c, nil
}

// Transport owns all socket operations and serializes complete command
// exchanges so responses can never be consumed by a competing caller.
type Transport struct {
	config   Config
	owner    chan struct{}
	statusMu sync.RWMutex
	status   contracts.TransportStatus
	now      func() time.Time
}

func New(config Config) (*Transport, error) {
	normalized, err := config.normalized()
	if err != nil {
		return nil, err
	}
	return &Transport{
		config: normalized,
		owner:  make(chan struct{}, 1),
		now:    time.Now,
		status: contracts.TransportStatus{Connection: contracts.ConnectionUnknown},
	}, nil
}

func (t *Transport) Status() contracts.TransportStatus {
	t.statusMu.RLock()
	defer t.statusMu.RUnlock()
	snapshot := t.status
	if t.status.LastExchangeAt != nil {
		at := *t.status.LastExchangeAt
		snapshot.LastExchangeAt = &at
	}
	if t.status.LastAttemptAt != nil {
		at := *t.status.LastAttemptAt
		snapshot.LastAttemptAt = &at
	}
	return snapshot
}

func (t *Transport) ReadState(ctx context.Context) (domain.LampSnapshot, error) {
	var state domain.LampSnapshot
	var parseErr error
	err := t.execute(ctx, cmdAllRead, true, func(ctx context.Context) error {
		conn, err := t.connect(ctx)
		if err != nil {
			return err
		}
		defer conn.Close()
		stopCancel := interruptOnCancel(ctx, conn)
		defer stopCancel()
		if err := t.write(ctx, conn, encodeFrame(cmdAllRead, nil)); err != nil {
			return err
		}
		// Firmware and PC Bridge both consume a model echo before the state
		// response. Locate the response marker in the stream so coalesced echo
		// and state bytes are not accidentally discarded.
		frame, err := t.readStateFrame(ctx, conn)
		if err != nil {
			return fmt.Errorf("read model echo/state response: %w", err)
		}
		// Decode while this command owns the transport so status for a later
		// command cannot be overwritten by this response's parse result.
		state, parseErr = decodeState(frame, t.now())
		if parseErr != nil {
			parseErr = commandError(cmdAllRead, parseErr)
			t.statusMu.Lock()
			t.status.LastError = parseErr.Error()
			t.statusMu.Unlock()
		}
		return nil
	})
	if err != nil {
		return domain.LampSnapshot{}, err
	}
	// A complete TCP response records a connected transport even when the
	// payload is malformed or incomplete. Parse errors do not imply an
	// acknowledgement and do not trigger transport retries.
	return state, parseErr
}

func (t *Transport) SetManual(ctx context.Context, values domain.Channels) error {
	if err := values.Validate(); err != nil {
		return err
	}
	return t.send(ctx, cmdHand, values[:], true, true)
}

func (t *Transport) Preview(ctx context.Context, values domain.Channels) error {
	if err := values.Validate(); err != nil {
		return err
	}
	return t.send(ctx, cmdPreview, values[:], false, true)
}

func (t *Transport) SetMode(ctx context.Context, mode contracts.LampMode) error {
	var value byte
	switch mode {
	case contracts.LampAuto:
		value = 1
	case contracts.LampManual:
		value = 0
	default:
		return fmt.Errorf("unsupported lamp mode %q", mode)
	}
	return t.send(ctx, cmdMode, []byte{value}, true, true)
}

func (t *Transport) SyncClock(ctx context.Context, at time.Time) error {
	return t.send(ctx, cmdSyncTime, encodeTime(at), true, true)
}

func (t *Transport) PushSchedule(ctx context.Context, schedule domain.Schedule, manual domain.Channels, mode contracts.LampMode, at time.Time) error {
	if err := schedule.Validate(); err != nil {
		return err
	}
	if err := manual.Validate(); err != nil {
		return err
	}
	var modeValue byte
	switch mode {
	case contracts.LampAuto:
		modeValue = 1
	case contracts.LampManual:
		modeValue = 0
	default:
		return fmt.Errorf("unsupported lamp mode %q", mode)
	}
	// ALL_SET may persist lamp storage and is deliberately never retried.
	return t.send(ctx, cmdAllSet, encodeSchedule(schedule, manual, modeValue, at), true, false)
}

func (t *Transport) send(ctx context.Context, cmd command, data []byte, drain, retry bool) error {
	return t.execute(ctx, cmd, retry, func(ctx context.Context) error {
		conn, err := t.connect(ctx)
		if err != nil {
			return err
		}
		defer conn.Close()
		stopCancel := interruptOnCancel(ctx, conn)
		defer stopCancel()
		if err := t.write(ctx, conn, encodeFrame(cmd, data)); err != nil {
			return err
		}
		if drain {
			t.drainResponse(ctx, conn)
		}
		return nil
	})
}

func interruptOnCancel(ctx context.Context, conn net.Conn) func() bool {
	return context.AfterFunc(ctx, func() { _ = conn.Close() })
}

func (t *Transport) execute(ctx context.Context, cmd command, retry bool, operation func(context.Context) error) error {
	select {
	case t.owner <- struct{}{}:
	case <-ctx.Done():
		return commandError(cmd, ctx.Err())
	}
	defer func() { <-t.owner }()
	if err := ctx.Err(); err != nil {
		return commandError(cmd, err)
	}

	attempts := 1
	if retry {
		attempts = t.config.RetryAttempts
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		if err := ctx.Err(); err != nil {
			return commandError(cmd, err)
		}
		at := t.now()
		t.statusMu.Lock()
		t.status.LastAttemptAt = &at
		t.status.LastCommand = cmd.String()
		t.status.Connection = contracts.ConnectionDisconnected
		t.status.LastError = ""
		t.statusMu.Unlock()
		err := operation(ctx)
		err = preferContextError(ctx, err)
		if err == nil {
			t.statusMu.Lock()
			t.status.Connection = contracts.ConnectionConnected
			exchangedAt := t.now()
			t.status.LastExchangeAt = &exchangedAt
			t.statusMu.Unlock()
			return nil
		}
		lastErr = err
		if i+1 == attempts || ctx.Err() != nil {
			break
		}
		delay := t.config.RetryBackoff * time.Duration(1<<i)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			lastErr = ctx.Err()
			i = attempts
		case <-timer.C:
		}
	}
	return t.finish(cmd, lastErr, true)
}

func commandError(cmd command, err error) error {
	return fmt.Errorf("lamp %s: %w", cmd, err)
}

func preferContextError(ctx context.Context, operationErr error) error {
	if contextErr := ctx.Err(); contextErr != nil {
		return contextErr
	}
	if contextDeadline, ok := ctx.Deadline(); ok && !time.Now().Before(contextDeadline) {
		return context.DeadlineExceeded
	}
	return operationErr
}

func (t *Transport) finish(cmd command, err error, disconnected bool) error {
	t.statusMu.Lock()
	defer t.statusMu.Unlock()
	if disconnected {
		t.status.Connection = contracts.ConnectionDisconnected
	}
	t.status.LastError = err.Error()
	t.status.LastCommand = cmd.String()
	return fmt.Errorf("lamp %s: %w", cmd, err)
}

func (t *Transport) connect(ctx context.Context) (net.Conn, error) {
	address := net.JoinHostPort(t.config.Host, strconv.Itoa(t.config.Port))
	dialer := net.Dialer{Timeout: t.config.ConnectTimeout}
	if t.config.SourceIP != "" {
		dialer.LocalAddr = &net.TCPAddr{IP: net.ParseIP(t.config.SourceIP)}
	}
	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("connect %s (source %s): %w", address, t.config.SourceIP, err)
	}
	return conn, nil
}

func (t *Transport) write(ctx context.Context, conn net.Conn, packet []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	deadline := time.Now().Add(t.config.WriteTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := conn.SetWriteDeadline(deadline); err != nil {
		return fmt.Errorf("set write deadline: %w", err)
	}
	for len(packet) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := conn.Write(packet)
		if err != nil {
			return fmt.Errorf("write command: %w", err)
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		packet = packet[n:]
	}
	return nil
}

func (t *Transport) readStateFrame(ctx context.Context, conn net.Conn) ([]byte, error) {
	readDeadline := deadline(ctx, t.config.ReadTimeout)
	// Upstream consumes up to 32 bytes as a model echo, but does not document
	// its contents or framing. Scan that bounded prefix for a structurally
	// complete response marker without assigning meaning to the discarded
	// bytes. Retaining the buffer also handles an echo and response coalesced
	// into one TCP read.
	maximumBytes := maxEchoSize + maxFrameSize
	buf := make([]byte, 0, maximumBytes)
	for {
		if frame, ok := locateStateFrame(buf); ok {
			return frame, nil
		}
		if len(buf) == maximumBytes {
			return nil, fmt.Errorf("read state: no bounded response frame within %d bytes", maximumBytes)
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := conn.SetReadDeadline(readDeadline); err != nil {
			return nil, fmt.Errorf("set response read deadline: %w", err)
		}
		chunkSize := min(64, maximumBytes-len(buf))
		chunk := make([]byte, chunkSize)
		n, err := conn.Read(chunk)
		if n > 0 {
			buf = append(buf, chunk[:n]...)
			if frame, ok := locateStateFrame(buf); ok {
				return frame, nil
			}
		}
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, io.ErrNoProgress
		}
	}
}

func locateStateFrame(stream []byte) ([]byte, bool) {
	lastCandidate := min(maxEchoSize, len(stream)-2)
	for start := 0; start <= lastCandidate; start++ {
		if stream[start] != response0 || stream[start+1] != response1 {
			continue
		}
		headerEnd := start + 4 + channels + 1
		if len(stream) < headerEnd {
			continue
		}
		rowCount := int(stream[start+4+channels])
		if rowCount > maxRows {
			continue
		}
		modeEnd := headerEnd + rowCount*8 + 1
		if len(stream) < modeEnd {
			continue
		}
		for nameLength := 0; nameLength <= maxNameSize; nameLength++ {
			terminator := modeEnd + nameLength
			if terminator >= len(stream) {
				break
			}
			if stream[terminator] == frameEnd {
				return stream[start : terminator+1], true
			}
		}
		// In the observed extended layout, BB follows exactly 17 wire name bytes.
		terminator := modeEnd + paddedNameFieldSize
		if terminator < len(stream) && stream[terminator] == frameEnd {
			return stream[start : terminator+1], true
		}
	}
	return nil, false
}

func (t *Transport) drainResponse(ctx context.Context, conn net.Conn) {
	if err := ctx.Err(); err != nil {
		return
	}
	_ = conn.SetReadDeadline(deadline(ctx, 150*time.Millisecond))
	var b [64]byte
	_, _ = conn.Read(b[:]) // Firmware's control response semantics are unknown.
}

func deadline(ctx context.Context, timeout time.Duration) time.Time {
	d := time.Now().Add(timeout)
	if contextDeadline, ok := ctx.Deadline(); ok && contextDeadline.Before(d) {
		return contextDeadline
	}
	return d
}
