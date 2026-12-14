// Package simulator provides an offline TCP peer for transport tests. The
// response layouts mirror repository decoder offsets, not verified lamp ACKs.
package simulator

import (
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

type Mode string

const (
	Success           Mode = "success"
	Delayed           Mode = "delayed"
	Fragmented        Mode = "fragmented"
	BadMagic          Mode = "bad_magic"
	BadTerminator     Mode = "bad_terminator"
	BadLength         Mode = "bad_length"
	Silent            Mode = "silent"
	DisconnectMidBody Mode = "disconnect_mid_body"
)

var readEcho = []byte{0xab, 0xaa, 'K', '7', 'P', 'r', 'o', 0xbb}

// Options scripts one behavior per accepted TCP connection. Once exhausted,
// Mode is used. Delay and FragmentPause are bounded by the test's own deadline.
type Options struct {
	Mode          Mode
	Script        []Mode
	Delay         time.Duration
	FragmentPause time.Duration
	Manual        [6]byte
	Schedule      [][8]byte
	AutoMode      bool
	Name          string
	// RawReadResponse overrides the generated state body for malformed-frame
	// consumer tests. It is still wrapped in the documented model echo only.
	RawReadResponse []byte
	// RequestEvents receives a copy of each decoded request when a buffer slot
	// is immediately available. Tests use it to synchronize blocked I/O checks.
	RequestEvents chan<- []byte
	// Gate holds a silent response open until released or the server closes.
	Gate <-chan struct{}
}

type Server struct {
	listener net.Listener
	opts     Options
	mu       sync.Mutex
	used     int
	closed   chan struct{}
	wg       sync.WaitGroup
	close    sync.Once
	closeErr error
}

// Start binds only to loopback and begins accepting until Close is called.
func Start(opts Options) (*Server, error) {
	if opts.Mode == "" {
		opts.Mode = Success
	}
	if opts.Delay <= 0 {
		opts.Delay = 100 * time.Millisecond
	}
	if opts.FragmentPause <= 0 {
		opts.FragmentPause = 10 * time.Millisecond
	}
	if len(opts.Schedule) > 24 {
		return nil, fmt.Errorf("schedule has %d rows; maximum is 24", len(opts.Schedule))
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listen simulator: %w", err)
	}
	s := &Server{listener: ln, opts: opts, closed: make(chan struct{})}
	s.wg.Add(1)
	go s.accept()
	return s, nil
}

func (s *Server) Addr() string { return s.listener.Addr().String() }

// Close stops accepting and waits for active handlers to exit.
func (s *Server) Close() error {
	s.close.Do(func() {
		close(s.closed)
		s.closeErr = s.listener.Close()
	})
	s.wg.Wait()
	if errors.Is(s.closeErr, net.ErrClosed) {
		return nil
	}
	return s.closeErr
}

func (s *Server) accept() {
	defer s.wg.Done()
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		mode := s.nextMode()
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			defer conn.Close()
			s.serve(conn, mode)
		}()
	}
}

func (s *Server) nextMode() Mode {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.used < len(s.opts.Script) {
		m := s.opts.Script[s.used]
		s.used++
		return m
	}
	s.used++
	return s.opts.Mode
}

func (s *Server) serve(conn net.Conn, mode Mode) {
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	request, err := readFrame(conn)
	if err != nil || len(request) < 5 {
		return
	}
	if s.opts.RequestEvents != nil {
		copyOfRequest := append([]byte(nil), request...)
		select {
		case s.opts.RequestEvents <- copyOfRequest:
		default:
		}
	}
	// Only the read-all reply structure is evidenced in source. Other command
	// responses are intentionally omitted because ACK meanings are unknown.
	if request[2] != 0x10 || request[3] != 0x08 {
		return
	}
	if mode == Silent {
		if s.opts.Gate != nil {
			select {
			case <-s.opts.Gate:
			case <-s.closed:
			}
			return
		}
		select {
		case <-time.After(5 * time.Second):
		case <-s.closed:
		}
		return
	}
	if mode == Delayed {
		select {
		case <-time.After(s.opts.Delay):
		case <-s.closed:
			return
		}
	}
	echo := append([]byte(nil), readEcho...)
	body := s.readResponse()
	if s.opts.RawReadResponse != nil {
		body = append([]byte(nil), s.opts.RawReadResponse...)
	}
	switch mode {
	case BadMagic:
		body[0] = 0
	case BadTerminator:
		body[len(body)-1] = 0
	case BadLength:
		body[10] = 25 // count exceeds the firmware's 24-slot guard
	case DisconnectMidBody:
		_, _ = conn.Write(echo)
		_, _ = conn.Write(body[:len(body)/2])
		return
	}
	if _, err := conn.Write(echo); err != nil {
		return
	}
	if mode == Fragmented {
		for i := 0; i < len(body); i++ {
			if _, err := conn.Write(body[i : i+1]); err != nil {
				return
			}
			select {
			case <-time.After(s.opts.FragmentPause):
			case <-s.closed:
				return
			}
		}
		return
	}
	_, _ = conn.Write(body)
}

func readFrame(r io.Reader) ([]byte, error) {
	buf := make([]byte, 0, 64)
	var one [1]byte
	for len(buf) < 1024 {
		if _, err := io.ReadFull(r, one[:]); err != nil {
			return nil, err
		}
		buf = append(buf, one[0])
		if len(buf) >= 5 && one[0] == 0xbb {
			return buf, nil
		}
	}
	return nil, fmt.Errorf("request exceeds 1024 bytes")
}

func (s *Server) readResponse() []byte {
	count := len(s.opts.Schedule)
	out := make([]byte, 0, 4+6+1+count*8+1+12)
	out = append(out, 0xab, 0xaa, 0x00, 0x00)
	out = append(out, s.opts.Manual[:]...)
	out = append(out, byte(count))
	for _, row := range s.opts.Schedule {
		out = append(out, row[:]...)
	}
	if s.opts.AutoMode {
		out = append(out, 1)
	} else {
		out = append(out, 0)
	}
	name := make([]byte, 11)
	copy(name, s.opts.Name)
	out = append(out, name...)
	return append(out, 0xbb)
}

// StartRefusal returns a loopback address that has just been released. A dial
// should be refused while the OS has no listener on that ephemeral port.
func StartRefusal() (string, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	addr := ln.Addr().String()
	if err := ln.Close(); err != nil {
		return "", err
	}
	return addr, nil
}
