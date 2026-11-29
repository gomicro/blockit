package tcpblocker_test

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/gomicro/blockit/cbblocker"
	"github.com/gomicro/blockit/tcpblocker"
)

func TestNewValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		address string
		poll    time.Duration
		wantErr bool
		pollErr bool
	}{
		{name: "hostname", address: "example.test:443", poll: time.Second},
		{name: "ipv4", address: "127.0.0.1:80", poll: time.Second},
		{name: "ipv6", address: "[::1]:443", poll: time.Second},
		{name: "empty", address: "", poll: time.Second, wantErr: true},
		{name: "missing port", address: "example.test", poll: time.Second, wantErr: true},
		{name: "missing host", address: ":80", poll: time.Second, wantErr: true},
		{name: "missing port value", address: "example.test:", poll: time.Second, wantErr: true},
		{name: "unbracketed ipv6", address: "::1:80", poll: time.Second, wantErr: true},
		{name: "named port", address: "example.test:http", poll: time.Second, wantErr: true},
		{name: "zero port", address: "example.test:0", poll: time.Second, wantErr: true},
		{name: "port too high", address: "example.test:65536", poll: time.Second, wantErr: true},
		{name: "zero interval", address: "example.test:80", wantErr: true, pollErr: true},
		{name: "negative interval", address: "example.test:80", poll: -time.Second, wantErr: true, pollErr: true},
	}

	for i := range tests {
		tt := tests[i]
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			blocker, err := tcpblocker.New(context.Background(), tt.address, tt.poll)
			if tt.wantErr {
				if err == nil || blocker != nil {
					t.Errorf("blocker, error = (%v, %v), want nil blocker and error", blocker, err)
				}
				if tt.pollErr && !errors.Is(err, cbblocker.ErrInvalidPollInterval) {
					t.Errorf("error = %v, want invalid poll interval", err)
				}
				return
			}

			if err != nil {
				t.Fatalf("creating blocker: %v", err)
			}
			if blocker == nil {
				t.Fatal("valid configuration returned a nil blocker")
			}
		})
	}
}

func TestConnectAndClose(t *testing.T) {
	t.Parallel()

	listener := listen(t, "127.0.0.1:0")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	blocker, err := tcpblocker.New(ctx, listener.Addr().String(), time.Millisecond)
	if err != nil {
		t.Fatalf("creating blocker: %v", err)
	}

	waitClosed(t, blocker.Blockit(ctx))
	err = ctx.Err()
	if err != nil {
		t.Fatalf("blocker canceled before connecting: %v", err)
	}

	tcpListener, ok := listener.(*net.TCPListener)
	if !ok {
		t.Fatal("expected a TCP listener")
	}
	err = tcpListener.SetDeadline(time.Now().Add(time.Second))
	if err != nil {
		t.Fatalf("setting listener deadline: %v", err)
	}
	conn, err := listener.Accept()
	if err != nil {
		t.Fatalf("accepting connection: %v", err)
	}
	t.Cleanup(func() {
		err := conn.Close()
		if err != nil {
			t.Errorf("closing accepted connection: %v", err)
		}
	})
	err = conn.SetReadDeadline(time.Now().Add(time.Second))
	if err != nil {
		t.Fatalf("setting read deadline: %v", err)
	}
	buf := make([]byte, 1)
	n, err := conn.Read(buf)
	if n != 0 || !errors.Is(err, io.EOF) {
		t.Errorf("read = (%d, %v), want EOF after probe closes", n, err)
	}
}

func TestRetriesUntilListening(t *testing.T) {
	t.Parallel()

	reservation := listen(t, "127.0.0.1:0")
	address := reservation.Addr().String()
	err := reservation.Close()
	if err != nil {
		t.Fatalf("closing reservation: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	blocker, err := tcpblocker.New(ctx, address, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("creating blocker: %v", err)
	}
	done := blocker.Blockit(ctx)
	select {
	case <-done:
		t.Fatal("blocker completed before a listener was available")
	case <-time.After(50 * time.Millisecond):
	}

	listen(t, address)
	waitClosed(t, done)
	err = ctx.Err()
	if err != nil {
		t.Fatalf("blocker canceled before connecting: %v", err)
	}
}

func TestCancellation(t *testing.T) {
	t.Parallel()

	reservation := listen(t, "127.0.0.1:0")
	address := reservation.Addr().String()
	err := reservation.Close()
	if err != nil {
		t.Fatalf("closing reservation: %v", err)
	}

	tests := []struct {
		name        string
		constructor bool
	}{
		{name: "constructor", constructor: true},
		{name: "call"},
	}
	for i := range tests {
		tt := tests[i]
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			base, cancelBase := context.WithCancel(context.Background())
			defer cancelBase()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			blocker, err := tcpblocker.New(base, address, time.Hour)
			if err != nil {
				t.Fatalf("creating blocker: %v", err)
			}
			done := blocker.Blockit(ctx)
			select {
			case <-done:
				t.Fatal("blocker completed before cancellation")
			case <-time.After(50 * time.Millisecond):
			}
			if tt.constructor {
				cancelBase()
			} else {
				cancel()
			}
			waitClosed(t, done)
		})
	}
}

func listen(t *testing.T, address string) net.Listener {
	t.Helper()

	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatalf("opening listener: %v", err)
	}
	t.Cleanup(func() {
		err := listener.Close()
		if err != nil && !errors.Is(err, net.ErrClosed) {
			t.Errorf("closing listener: %v", err)
		}
	})
	return listener
}

func waitClosed(t *testing.T, done <-chan struct{}) {
	t.Helper()

	select {
	case value, ok := <-done:
		if ok {
			t.Errorf("completion sent %v instead of closing", value)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("completion did not close")
	}
}
