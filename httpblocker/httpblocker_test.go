package httpblocker_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gomicro/blockit"
	"github.com/gomicro/blockit/cbblocker"
	"github.com/gomicro/blockit/httpblocker"

	"github.com/gomicro/bogus"
)

func waitClosed(t *testing.T, done <-chan struct{}, timeout time.Duration) {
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

func waitSignal(t *testing.T, signal <-chan struct{}) {
	t.Helper()

	select {
	case <-signal:
	case <-time.After(time.Second):
		t.Fatal("expected signal did not arrive")
	}
}

func TestNewValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		url      string
		client   *http.Client
		poll     time.Duration
		statuses []int
		wantErr  bool
		pollErr  bool
	}{
		{name: "valid", url: "https://example.test/ready", client: &http.Client{}, poll: time.Second, statuses: []int{200, 204}},
		{name: "nil client", url: "https://example.test", poll: time.Second, statuses: []int{200}, wantErr: true},
		{name: "empty statuses", url: "https://example.test", client: &http.Client{}, poll: time.Second, wantErr: true},
		{name: "status too low", url: "https://example.test", client: &http.Client{}, poll: time.Second, statuses: []int{99}, wantErr: true},
		{name: "status too high", url: "https://example.test", client: &http.Client{}, poll: time.Second, statuses: []int{600}, wantErr: true},
		{name: "zero interval", url: "https://example.test", client: &http.Client{}, statuses: []int{200}, wantErr: true, pollErr: true},
		{name: "negative interval", url: "https://example.test", client: &http.Client{}, poll: -time.Second, statuses: []int{200}, wantErr: true, pollErr: true},
		{name: "missing scheme", url: "example.test", client: &http.Client{}, poll: time.Second, statuses: []int{200}, wantErr: true},
		{name: "wrong scheme", url: "ftp://example.test", client: &http.Client{}, poll: time.Second, statuses: []int{200}, wantErr: true},
		{name: "missing host", url: "http:///ready", client: &http.Client{}, poll: time.Second, statuses: []int{200}, wantErr: true},
		{name: "malformed URL", url: "http://[::1", client: &http.Client{}, poll: time.Second, statuses: []int{200}, wantErr: true},
		{name: "invalid port", url: "http://example.test:65536", client: &http.Client{}, poll: time.Second, statuses: []int{200}, wantErr: true},
	}

	for i := range tests {
		tt := tests[i]
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			blocker, err := httpblocker.NewWithClient(context.Background(), tt.client, tt.url, tt.poll, tt.statuses...)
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

func TestNewRequiresStatuses(t *testing.T) {
	t.Parallel()

	blocker, err := httpblocker.New(context.Background(), "http://example.test", time.Second)
	if err == nil || blocker != nil {
		t.Errorf("blocker, error = (%v, %v), want nil blocker and error", blocker, err)
	}
}

type trackingBody struct {
	io.Reader
	closed *atomic.Int32
}

func (b trackingBody) Close() error {
	b.closed.Add(1)
	return nil
}

type sequenceTransport struct {
	attempts atomic.Int32
	closed   atomic.Int32
	methods  chan string
}

func (t *sequenceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	attempt := t.attempts.Add(1)
	t.methods <- req.Method
	if attempt == 1 {
		return nil, errors.New("connection failed")
	}

	status := http.StatusServiceUnavailable
	if attempt >= 3 {
		status = http.StatusNoContent
	}

	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       trackingBody{Reader: strings.NewReader("response"), closed: &t.closed},
		Request:    req,
	}, nil
}

func TestRetriesFailuresAndClosesBodies(t *testing.T) {
	t.Parallel()

	transport := &sequenceTransport{methods: make(chan string, 3)}
	client := &http.Client{Transport: transport}
	statuses := []int{http.StatusNoContent}
	blocker, err := httpblocker.NewWithClient(t.Context(), client, "https://example.test/ready", time.Millisecond, statuses...)
	if err != nil {
		t.Fatalf("creating blocker: %v", err)
	}

	statuses[0] = http.StatusServiceUnavailable
	done := blocker.Blockit(t.Context())
	waitClosed(t, done, time.Second)

	if got := transport.attempts.Load(); got != 3 {
		t.Errorf("attempts = %d, want 3", got)
	}
	if got := transport.closed.Load(); got != 2 {
		t.Errorf("closed bodies = %d, want 2", got)
	}
	for range 3 {
		select {
		case method := <-transport.methods:
			if method != http.MethodGet {
				t.Errorf("method = %q, want GET", method)
			}
		default:
			t.Fatal("expected another request")
		}
	}
}

type blockingTransport struct {
	started chan struct{}
	stopped chan struct{}
}

func (t *blockingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	close(t.started)
	<-req.Context().Done()
	close(t.stopped)
	return nil, req.Context().Err()
}

func TestContextCancellation(t *testing.T) {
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

			base, cancelBase := context.WithCancel(context.Background())
			defer cancelBase()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			transport := &blockingTransport{started: make(chan struct{}), stopped: make(chan struct{})}
			client := &http.Client{Transport: transport}
			blocker, err := httpblocker.NewWithClient(base, client, "https://example.test", time.Second, http.StatusOK)
			if err != nil {
				t.Fatalf("creating blocker: %v", err)
			}

			done := blocker.Blockit(ctx)
			waitSignal(t, transport.started)
			if tt.constructor {
				cancelBase()
			} else {
				cancel()
			}
			waitClosed(t, done, time.Second)
			waitSignal(t, transport.stopped)
		})
	}
}

type notifiedBody struct {
	io.Reader
	closed chan struct{}
}

func (b notifiedBody) Close() error {
	close(b.closed)
	return nil
}

type rejectedTransport struct {
	attempts atomic.Int32
	closed   chan struct{}
}

func (t *rejectedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	t.attempts.Add(1)
	return &http.Response{
		StatusCode: http.StatusServiceUnavailable,
		Header:     make(http.Header),
		Body:       notifiedBody{Reader: strings.NewReader(""), closed: t.closed},
		Request:    req,
	}, nil
}

func TestCancellationAfterRejectedStatus(t *testing.T) {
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

			base, cancelBase := context.WithCancel(context.Background())
			defer cancelBase()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			transport := &rejectedTransport{closed: make(chan struct{})}
			client := &http.Client{Transport: transport}
			blocker, err := httpblocker.NewWithClient(base, client, "https://example.test", time.Hour, http.StatusOK)
			if err != nil {
				t.Fatalf("creating blocker: %v", err)
			}

			done := blocker.Blockit(ctx)
			waitSignal(t, transport.closed)
			if tt.constructor {
				cancelBase()
			} else {
				cancel()
			}
			waitClosed(t, done, time.Second)
			if got := transport.attempts.Load(); got != 1 {
				t.Errorf("attempts = %d, want 1", got)
			}
		})
	}
}

func TestRedirectHandling(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		custom    bool
		accepted  int
		wantFinal int
	}{
		{name: "default follows", accepted: http.StatusNoContent, wantFinal: 1},
		{name: "custom stops", custom: true, accepted: http.StatusFound},
	}
	for i := range tests {
		tt := tests[i]
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := bogus.New()
			t.Cleanup(server.Close)

			redirect := server.AddPath("/")
			redirect.SetMethods(http.MethodGet)
			redirect.SetStatus(http.StatusFound)
			redirect.SetHeaders(map[string]string{"Location": "/ready"})
			ready := server.AddPath("/ready")
			ready.SetMethods(http.MethodGet)
			ready.SetStatus(http.StatusNoContent)
			host, port := server.HostPort()
			serverURL := "http://" + net.JoinHostPort(host, port)

			client := &http.Client{
				Timeout: 2 * time.Second,
				CheckRedirect: func(*http.Request, []*http.Request) error {
					return http.ErrUseLastResponse
				},
			}
			var blocker blockit.Blocker
			var err error
			if tt.custom {
				blocker, err = httpblocker.NewWithClient(t.Context(), client, serverURL, time.Millisecond, tt.accepted)
			} else {
				blocker, err = httpblocker.New(t.Context(), serverURL, time.Millisecond, tt.accepted)
			}
			if err != nil {
				t.Fatalf("creating blocker: %v", err)
			}

			waitClosed(t, blocker.Blockit(t.Context()), time.Second)
			if got := ready.Hits(); got != tt.wantFinal {
				t.Errorf("final endpoint calls = %d, want %d", got, tt.wantFinal)
			}
			if client.Timeout != 2*time.Second {
				t.Errorf("caller client timeout = %v, want 2s", client.Timeout)
			}
		})
	}
}

func TestDefaultClientTimeout(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	firstCanceled := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if attempts.Add(1) == 1 {
			<-req.Context().Done()
			close(firstCanceled)
			return
		}

		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	blocker, err := httpblocker.New(ctx, server.URL, time.Millisecond, http.StatusOK)
	if err != nil {
		t.Fatalf("creating blocker: %v", err)
	}

	started := time.Now()
	done := blocker.Blockit(context.Background())
	waitClosed(t, done, 8*time.Second)
	waitSignal(t, firstCanceled)
	if elapsed := time.Since(started); elapsed < 4*time.Second {
		t.Errorf("default timeout elapsed = %v, want about 5s", elapsed)
	}
	if got := attempts.Load(); got != 2 {
		t.Errorf("attempts = %d, want 2", got)
	}
}

func TestCallerClientTimeout(t *testing.T) {
	t.Parallel()

	var attempts atomic.Int32
	firstCanceled := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if attempts.Add(1) == 1 {
			<-req.Context().Done()
			close(firstCanceled)
			return
		}

		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)
	client := &http.Client{Timeout: 50 * time.Millisecond}
	blocker, err := httpblocker.NewWithClient(t.Context(), client, server.URL, time.Millisecond, http.StatusOK)
	if err != nil {
		t.Fatalf("creating blocker: %v", err)
	}

	done := blocker.Blockit(t.Context())
	waitClosed(t, done, time.Second)
	waitSignal(t, firstCanceled)
	if got := attempts.Load(); got != 2 {
		t.Errorf("attempts = %d, want 2", got)
	}
	if client.Timeout != 50*time.Millisecond {
		t.Errorf("caller client timeout = %v, want 50ms", client.Timeout)
	}
}
