package channelblocker_test

import (
	"context"
	"testing"
	"time"

	"github.com/gomicro/blockit"
	"github.com/gomicro/blockit/channelblocker"
)

func TestNewRejectsNilChannel(t *testing.T) {
	t.Parallel()

	blocker, err := channelblocker.New(context.Background(), nil)
	if err == nil || blocker != nil {
		t.Errorf("blocker, error = (%v, %v), want nil blocker and error", blocker, err)
	}
}

func TestClosureSignalsAllWaiters(t *testing.T) {
	t.Parallel()

	signal := make(chan struct{})
	blocker, err := channelblocker.New(t.Context(), signal)
	if err != nil {
		t.Fatalf("creating blocker: %v", err)
	}

	var compatible blockit.Blocker = blocker
	first := compatible.Blockit(t.Context())
	second := compatible.Blockit(t.Context())
	assertOpen(t, first)
	assertOpen(t, second)
	close(signal)
	waitClosed(t, first)
	waitClosed(t, second)
	waitClosed(t, compatible.Blockit(t.Context()))
}

func TestValuesDoNotSignalReadiness(t *testing.T) {
	t.Parallel()

	signal := make(chan struct{})
	blocker, err := channelblocker.New(t.Context(), signal)
	if err != nil {
		t.Fatalf("creating blocker: %v", err)
	}
	done := blocker.Blockit(t.Context())
	for range 2 {
		select {
		case signal <- struct{}{}:
		case <-done:
			t.Fatal("value signaled readiness")
		case <-time.After(time.Second):
			t.Fatal("sent value was not consumed")
		}
	}
	assertOpen(t, done)
	close(signal)
	waitClosed(t, done)
}

func TestCallCancellationDoesNotAffectOtherWaiters(t *testing.T) {
	t.Parallel()

	signal := make(chan struct{})
	blocker, err := channelblocker.New(t.Context(), signal)
	if err != nil {
		t.Fatalf("creating blocker: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	first := blocker.Blockit(ctx)
	second := blocker.Blockit(t.Context())
	cancel()
	waitClosed(t, first)
	assertOpen(t, second)
	close(signal)
	waitClosed(t, second)
}

func TestCancellation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		constructor bool
		already     bool
	}{
		{name: "constructor", constructor: true},
		{name: "call"},
		{name: "constructor already canceled", constructor: true, already: true},
		{name: "call already canceled", already: true},
	}
	for i := range tests {
		tt := tests[i]
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			base, cancelBase := context.WithCancel(context.Background())
			defer cancelBase()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tt.already {
				if tt.constructor {
					cancelBase()
				} else {
					cancel()
				}
			}
			signal := make(chan struct{})
			blocker, err := channelblocker.New(base, signal)
			if err != nil {
				t.Fatalf("creating blocker: %v", err)
			}
			done := blocker.Blockit(ctx)
			if !tt.already {
				assertOpen(t, done)
				if tt.constructor {
					cancelBase()
				} else {
					cancel()
				}
			}
			waitClosed(t, done)
		})
	}
}

func assertOpen(t *testing.T, done <-chan struct{}) {
	t.Helper()

	select {
	case <-done:
		t.Fatal("completion closed before readiness or cancellation")
	default:
	}
}

func waitClosed(t *testing.T, done <-chan struct{}) {
	t.Helper()

	select {
	case value, ok := <-done:
		if ok {
			t.Errorf("completion sent %v instead of closing", value)
		}
	case <-time.After(time.Second):
		t.Fatal("completion did not close")
	}
}
