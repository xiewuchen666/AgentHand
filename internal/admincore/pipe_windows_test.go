//go:build windows

package admincore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
)

func TestDialReadyPipeWaitsForListener(t *testing.T) {
	path := fmt.Sprintf(`\\.\pipe\AgentHand.ReadyTest.%d.%d`, os.Getpid(), time.Now().UnixNano())
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	connection := make(chan error, 1)
	go func() {
		conn, err := dialReadyPipe(ctx, path)
		if conn != nil {
			_ = conn.Close()
		}
		connection <- err
	}()
	select {
	case err := <-connection:
		t.Fatalf("dial returned before the listener opened: %v", err)
	case <-time.After(250 * time.Millisecond):
	}
	listener, err := winio.ListenPipe(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, _ := listener.Accept()
		accepted <- conn
	}()
	if err := <-connection; err != nil {
		t.Fatal(err)
	}
	if conn := <-accepted; conn != nil {
		_ = conn.Close()
	}
}

func TestDialReadyPipeRespectsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := dialReadyPipe(ctx, `\\.\pipe\AgentHand.NonexistentForCancelTest`)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
}

func TestConnectRejectsOrdinaryToken(t *testing.T) {
	if IsElevated() {
		t.Skip("requires a filtered Windows token")
	}
	if err := Connect(context.Background(), nil, io.Discard); err == nil {
		t.Fatal("ordinary token could connect to administrator core")
	}
}
