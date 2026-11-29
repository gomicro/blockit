// Package fileblocker waits for a regular file to appear.
package fileblocker

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/gomicro/blockit/cbblocker"
)

var (
	errEmptyPath  = errors.New("file path must not be empty")
	errNotRegular = errors.New("path is not a regular file")
)

// New polls path until it identifies a regular file or either context is
// canceled. Symbolic links are followed. Path must not be empty and poll must
// be positive. This does not check the file's contents or readability.
// Cancellation cannot interrupt an in-progress filesystem operation.
func New(ctx context.Context, path string, poll time.Duration) (*cbblocker.Blocker, error) {
	if path == "" {
		return nil, fmt.Errorf("validating path: %w", errEmptyPath)
	}

	p := probe{path: path}
	blocker, err := cbblocker.New(ctx, p.check, poll)
	if err != nil {
		return nil, fmt.Errorf("creating callback blocker: %w", err)
	}

	return blocker, nil
}

type probe struct {
	path string
}

func (p probe) check(ctx context.Context) error {
	err := ctx.Err()
	if err != nil {
		return fmt.Errorf("check: context canceled: %w", err)
	}

	info, err := os.Stat(p.path)
	if err != nil {
		return fmt.Errorf("check: stating file: %v", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("check: checking file type: %w", errNotRegular)
	}

	return nil
}
