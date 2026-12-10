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
		c.ConnectTimeout = 2 * time.Second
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
	config Config
	mu     sync.Mutex
	status contracts.TransportStatus
	now    func() time.Time
}

func New(config Config) (*Transport, error) {
	normalized, err := config.normalized()
	if err != nil {
		return nil, err
	}
	return &Transport{config: normalized, now: time.Now, status: contracts.TransportStatus{Connection: contracts.ConnectionUnknown}}, nil
}

func (t *Transport) Status() contracts.TransportStatus {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.status
}

func (t *Transport) ReadState(ctx context.Context) (domain.LampSnapshot, error) {
	var result domain.LampSnapshot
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
		result, err = decodeState(frame, t.now())
		return err
	})
	return result, err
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

func (t *Transport) PushSchedule(ctx context.Context, schedule domain.Schedule, manual domain.Channels, mode contracts.LampMode) error {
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
	return t.send(ctx, cmdAllSet, encodeSchedule(schedule, manual, modeValue, t.now()), true, false)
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
	return context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Now()) })
}

func (t *Transport) execute(ctx context.Context, cmd command, retry bool, operation func(context.Context) error) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	attempts := 1
	if retry {
		attempts = t.config.RetryAttempts
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		if err := ctx.Err(); err != nil {
			return t.finish(cmd, err, false)
		}
		at := t.now()
		t.status.LastAttemptAt = &at
		t.status.LastCommand = cmd.String()
		t.status.Connection = contracts.ConnectionDisconnected
		err := operation(ctx)
		if err == nil {
			t.status.Connection = contracts.ConnectionConnected
			exchangedAt := t.now()
			t.status.LastExchangeAt = &exchangedAt
			t.status.LastError = ""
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

func (t *Transport) finish(cmd command, err error, disconnected bool) error {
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
	deadline := time.Now().Add(t.config.WriteTimeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := conn.SetWriteDeadline(deadline); err != nil {
		return fmt.Errorf("set write deadline: %w", err)
	}
	for len(packet) > 0 {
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
	buf := make([]byte, 64)
	var frame []byte
	readDeadline := deadline(ctx, t.config.ReadTimeout)
	for len(frame) < 2 {
		if err := conn.SetReadDeadline(readDeadline); err != nil {
			return nil, err
		}
		n, err := conn.Read(buf)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, io.ErrNoProgress
		}
		chunk := append(frame, buf[:n]...)
		start := -1
		for i := 0; i+1 < len(chunk); i++ {
			if chunk[i] == response0 && chunk[i+1] == response1 {
				start = i
				break
			}
		}
		if start >= 0 {
			frame = append([]byte(nil), chunk[start:]...)
			break
		}
		frame = nil
		if len(chunk) > 0 && chunk[len(chunk)-1] == response0 {
			frame = []byte{response0}
		}
	}
	frameSize := 4 + channels + 1 + domain.ScheduleRows*8 + 1 + maxNameSize + 1
	if len(frame) > frameSize {
		return nil, fmt.Errorf("state response exceeded %d bytes", frameSize)
	}
	have := len(frame)
	frame = append(frame, make([]byte, frameSize-len(frame))...)
	if err := conn.SetReadDeadline(readDeadline); err != nil {
		return nil, err
	}
	if _, err := io.ReadFull(conn, frame[have:]); err != nil {
		return nil, err
	}
	return frame, nil
}

func (t *Transport) drainResponse(ctx context.Context, conn net.Conn) {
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
