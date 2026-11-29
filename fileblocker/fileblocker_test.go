package fileblocker_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/gomicro/blockit/cbblocker"
	"github.com/gomicro/blockit/fileblocker"
)

func TestNewValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		path    string
		poll    time.Duration
		wantErr bool
		pollErr bool
	}{
		{name: "valid", path: "ready", poll: time.Second},
		{name: "empty path", poll: time.Second, wantErr: true},
		{name: "zero interval", path: "ready", wantErr: true, pollErr: true},
		{name: "negative interval", path: "ready", poll: -time.Second, wantErr: true, pollErr: true},
	}

	for i := range tests {
		tt := tests[i]
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			blocker, err := fileblocker.New(context.Background(), tt.path, tt.poll)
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

func TestRegularFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "ready")
	err := os.WriteFile(path, nil, 0600)
	if err != nil {
		t.Fatalf("creating file: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	blocker, err := fileblocker.New(ctx, path, time.Millisecond)
	if err != nil {
		t.Fatalf("creating blocker: %v", err)
	}
	waitClosed(t, blocker.Blockit(ctx))
	err = ctx.Err()
	if err != nil {
		t.Fatalf("blocker canceled before finding file: %v", err)
	}
}

func TestRetriesUntilFileAppears(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "ready")
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	blocker, err := fileblocker.New(ctx, path, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("creating blocker: %v", err)
	}
	done := blocker.Blockit(ctx)
	assertStillWaiting(t, done)
	err = os.WriteFile(path, nil, 0600)
	if err != nil {
		t.Fatalf("creating file: %v", err)
	}
	waitClosed(t, done)
	err = ctx.Err()
	if err != nil {
		t.Fatalf("blocker canceled before finding file: %v", err)
	}
}

func TestDirectoryIsNotReady(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "ready")
	err := os.Mkdir(path, 0700)
	if err != nil {
		t.Fatalf("creating directory: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	blocker, err := fileblocker.New(ctx, path, time.Millisecond)
	if err != nil {
		t.Fatalf("creating blocker: %v", err)
	}
	done := blocker.Blockit(ctx)
	assertStillWaiting(t, done)
	err = os.Remove(path)
	if err != nil {
		t.Fatalf("removing directory: %v", err)
	}
	err = os.WriteFile(path, nil, 0600)
	if err != nil {
		t.Fatalf("creating file: %v", err)
	}
	waitClosed(t, done)
	err = ctx.Err()
	if err != nil {
		t.Fatalf("blocker canceled before finding file: %v", err)
	}
}

func TestSymlinkToRegularFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	link := filepath.Join(dir, "link")
	err := os.Symlink(target, link)
	if err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink unavailable: %v", err)
		}
		t.Fatalf("creating symlink: %v", err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	blocker, err := fileblocker.New(ctx, link, 10*time.Millisecond)
	if err != nil {
		t.Fatalf("creating blocker: %v", err)
	}
	done := blocker.Blockit(ctx)
	assertStillWaiting(t, done)
	err = os.WriteFile(target, nil, 0600)
	if err != nil {
		t.Fatalf("creating target: %v", err)
	}
	waitClosed(t, done)
	err = ctx.Err()
	if err != nil {
		t.Fatalf("blocker canceled before finding target: %v", err)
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

			base, cancelBase := context.WithCancel(context.Background())
			defer cancelBase()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			path := filepath.Join(t.TempDir(), "missing")
			blocker, err := fileblocker.New(base, path, time.Hour)
			if err != nil {
				t.Fatalf("creating blocker: %v", err)
			}
			done := blocker.Blockit(ctx)
			assertStillWaiting(t, done)
			if tt.constructor {
				cancelBase()
			} else {
				cancel()
			}
			waitClosed(t, done)
		})
	}
}

func assertStillWaiting(t *testing.T, done <-chan struct{}) {
	t.Helper()

	select {
	case <-done:
		t.Fatal("blocker completed before readiness or cancellation")
	case <-time.After(50 * time.Millisecond):
	}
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
