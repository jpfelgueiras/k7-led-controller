package audit

import (
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/bitbarista/k7-led-controller/docker-controller/internal/domain"
	"github.com/bitbarista/k7-led-controller/docker-controller/internal/transport"
)

// TestProductionTransportCancellationDoesNotPromoteAttemptToAcknowledgement
// drives the production socket transport against a peer that accepts bytes and
// never reports an application response. Drained/closed TCP is not lamp ACK.
func TestProductionTransportCancellationDoesNotPromoteAttemptToAcknowledgement(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	seen := make(chan []byte, 1)
	peerDone := make(chan struct{})
	go func() {
		defer close(peerDone)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(time.Second))
		frame := make([]byte, 11)
		if _, err = io.ReadFull(conn, frame); err == nil {
			seen <- frame
		}
		<-time.After(150 * time.Millisecond)
	}()
	host, portText, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	client, err := transport.New(transport.Config{Host: host, Port: port, ConnectTimeout: 200 * time.Millisecond, ReadTimeout: time.Second, WriteTimeout: time.Second, RetryAttempts: 1})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	started := time.Now()
	err = client.SetManual(ctx, domain.Channels{1, 2, 3, 4, 5, 6})
	if err == nil || (!errors.Is(err, context.DeadlineExceeded)) {
		t.Fatalf("SetManual error=%v, want context deadline", err)
	}
	if time.Since(started) > 300*time.Millisecond {
		t.Fatalf("cancelled write took %v", time.Since(started))
	}
	select {
	case frame := <-seen:
		if len(frame) != 11 || frame[2] != 0x10 {
			t.Fatalf("peer saw unexpected frame %x", frame)
		}
	case <-time.After(time.Second):
		t.Fatal("production transport did not write command")
	}
	if client.Status().Acknowledgements {
		t.Fatal("TCP write/drain was treated as verified lamp acknowledgement")
	}
	<-peerDone
}
