package grpcblocker_test

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gomicro/blockit/cbblocker"
	"github.com/gomicro/blockit/grpcblocker"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func TestNewValidation(t *testing.T) {
	t.Parallel()

	conn := newServer(t, health.NewServer())
	tests := []struct {
		name    string
		conn    *grpc.ClientConn
		poll    time.Duration
		wantErr bool
		pollErr bool
	}{
		{name: "valid", conn: conn, poll: time.Second},
		{name: "nil connection", poll: time.Second, wantErr: true},
		{name: "zero interval", conn: conn, wantErr: true, pollErr: true},
		{name: "negative interval", conn: conn, poll: -time.Second, wantErr: true, pollErr: true},
	}
	for i := range tests {
		tt := tests[i]
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			blocker, err := grpcblocker.New(t.Context(), tt.conn, "", tt.poll)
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

func TestServingAndCallerOwnedConnection(t *testing.T) {
	t.Parallel()

	server := health.NewServer()
	server.SetServingStatus("example.service", healthpb.HealthCheckResponse_SERVING)
	conn := newServer(t, server)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	blocker, err := grpcblocker.New(ctx, conn, "example.service", time.Millisecond)
	if err != nil {
		t.Fatalf("creating blocker: %v", err)
	}
	waitClosed(t, blocker.Blockit(ctx))
	err = ctx.Err()
	if err != nil {
		t.Fatalf("blocker canceled before serving: %v", err)
	}

	client := healthpb.NewHealthClient(conn)
	resp, err := client.Check(ctx, &healthpb.HealthCheckRequest{Service: "example.service"})
	if err != nil {
		t.Fatalf("checking caller-owned connection: %v", err)
	}
	if resp.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		t.Errorf("status = %v, want SERVING", resp.GetStatus())
	}
}

func TestEmptyServiceChecksServer(t *testing.T) {
	t.Parallel()

	conn := newServer(t, health.NewServer())
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	blocker, err := grpcblocker.New(ctx, conn, "", time.Millisecond)
	if err != nil {
		t.Fatalf("creating blocker: %v", err)
	}
	waitClosed(t, blocker.Blockit(ctx))
	err = ctx.Err()
	if err != nil {
		t.Fatalf("blocker canceled before server was serving: %v", err)
	}
}

func TestRetriesUntilServing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		initial healthpb.HealthCheckResponse_ServingStatus
		missing bool
	}{
		{name: "not serving", initial: healthpb.HealthCheckResponse_NOT_SERVING},
		{name: "unknown", initial: healthpb.HealthCheckResponse_UNKNOWN},
		{name: "service unknown", initial: healthpb.HealthCheckResponse_SERVICE_UNKNOWN},
		{name: "missing service", missing: true},
	}
	for i := range tests {
		tt := tests[i]
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := &recordingHealth{server: health.NewServer(), requests: make(chan string, 1)}
			if !tt.missing {
				server.server.SetServingStatus("example.service", tt.initial)
			}
			conn := newServer(t, server)
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			blocker, err := grpcblocker.New(ctx, conn, "example.service", 10*time.Millisecond)
			if err != nil {
				t.Fatalf("creating blocker: %v", err)
			}
			done := blocker.Blockit(ctx)
			select {
			case service := <-server.requests:
				if service != "example.service" {
					t.Errorf("requested service = %q, want example.service", service)
				}
			case <-time.After(time.Second):
				t.Fatal("health check did not arrive")
			}
			select {
			case <-done:
				t.Fatal("blocker completed before service became healthy")
			default:
			}
			server.server.SetServingStatus("example.service", healthpb.HealthCheckResponse_SERVING)
			waitClosed(t, done)
			err = ctx.Err()
			if err != nil {
				t.Fatalf("blocker canceled before service became healthy: %v", err)
			}
		})
	}
}

func TestCancellation(t *testing.T) {
	t.Parallel()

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

			server := &blockingHealth{started: make(chan struct{}), canceled: make(chan struct{})}
			conn := newServer(t, server)
			base, cancelBase := context.WithCancel(context.Background())
			defer cancelBase()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			blocker, err := grpcblocker.New(base, conn, "", time.Hour)
			if err != nil {
				t.Fatalf("creating blocker: %v", err)
			}
			done := blocker.Blockit(ctx)
			waitSignal(t, server.started, time.Second)
			if tt.constructor {
				cancelBase()
			} else {
				cancel()
			}
			waitClosed(t, done)
			waitSignal(t, server.canceled, time.Second)
		})
	}
}

func TestCheckTimeoutAndRetry(t *testing.T) {
	t.Parallel()

	server := &blockingHealth{started: make(chan struct{}), canceled: make(chan struct{})}
	conn := newServer(t, server)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	blocker, err := grpcblocker.New(ctx, conn, "", time.Millisecond)
	if err != nil {
		t.Fatalf("creating blocker: %v", err)
	}
	started := time.Now()
	done := blocker.Blockit(ctx)
	waitSignal(t, server.started, time.Second)
	waitClosedWithin(t, done, 7*time.Second)
	waitSignal(t, server.canceled, time.Second)
	err = ctx.Err()
	if err != nil {
		t.Fatalf("blocker canceled before retry: %v", err)
	}
	if elapsed := time.Since(started); elapsed < 4*time.Second {
		t.Errorf("check timeout elapsed = %v, want about 5s", elapsed)
	}
	if got := server.attempts.Load(); got != 2 {
		t.Errorf("attempts = %d, want 2", got)
	}
}

type recordingHealth struct {
	healthpb.UnimplementedHealthServer
	server   *health.Server
	requests chan string
}

func (s *recordingHealth) Check(ctx context.Context, req *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error) {
	resp, err := s.server.Check(ctx, req)
	select {
	case s.requests <- req.GetService():
	default:
	}
	return resp, err
}

type blockingHealth struct {
	healthpb.UnimplementedHealthServer
	attempts atomic.Int32
	started  chan struct{}
	canceled chan struct{}
}

func (s *blockingHealth) Check(ctx context.Context, req *healthpb.HealthCheckRequest) (*healthpb.HealthCheckResponse, error) {
	if s.attempts.Add(1) == 1 {
		close(s.started)
		<-ctx.Done()
		close(s.canceled)
		return nil, ctx.Err()
	}
	return &healthpb.HealthCheckResponse{Status: healthpb.HealthCheckResponse_SERVING}, nil
}

func newServer(t *testing.T, service healthpb.HealthServer) *grpc.ClientConn {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("opening listener: %v", err)
	}
	server := grpc.NewServer()
	healthpb.RegisterHealthServer(server, service)
	stopped := make(chan error, 1)
	go func() {
		stopped <- server.Serve(listener)
	}()
	t.Cleanup(func() {
		server.Stop()
		err := <-stopped
		if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			t.Errorf("serving gRPC: %v", err)
		}
	})

	conn, err := grpc.NewClient("passthrough:///"+listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("creating connection: %v", err)
	}
	t.Cleanup(func() {
		err := conn.Close()
		if err != nil {
			t.Errorf("closing connection: %v", err)
		}
	})
	return conn
}

func waitClosed(t *testing.T, done <-chan struct{}) {
	t.Helper()

	waitClosedWithin(t, done, 3*time.Second)
}

func waitClosedWithin(t *testing.T, done <-chan struct{}, timeout time.Duration) {
	t.Helper()

	select {
	case value, ok := <-done:
		if ok {
			t.Errorf("completion sent %v instead of closing", value)
		}
	case <-time.After(timeout):
		t.Fatal("completion did not close")
	}
}

func waitSignal(t *testing.T, signal <-chan struct{}, timeout time.Duration) {
	t.Helper()

	select {
	case <-signal:
	case <-time.After(timeout):
		t.Fatal("signal did not arrive")
	}
}
