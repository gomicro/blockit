// Package channelblocker waits for a readiness channel to close.
package channelblocker

import (
	"context"
	"errors"
	"fmt"
)

var errNilChannel = errors.New("readiness channel must not be nil")

// Blocker waits for a shared readiness channel to close.
type Blocker struct {
	ctx    context.Context
	signal <-chan struct{}
}

// New waits for signal to close or either context to be canceled. Values sent
// on signal are consumed and ignored; only closure signals readiness. Signal
// must not be nil.
func New(ctx context.Context, signal <-chan struct{}) (*Blocker, error) {
	if signal == nil {
		return nil, fmt.Errorf("validating readiness channel: %w", errNilChannel)
	}

	return &Blocker{ctx: ctx, signal: signal}, nil
}

// Blockit closes its completion channel when signal closes or either context
// is canceled. It sends no value on the completion channel.
func (b *Blocker) Blockit(ctx context.Context) <-chan struct{} {
	done := make(chan struct{})
	if b.ctx.Err() != nil || ctx.Err() != nil {
		close(done)
		return done
	}

	go func() {
		defer close(done)

		for {
			select {
			case <-b.ctx.Done():
				return
			case <-ctx.Done():
				return
			case _, open := <-b.signal:
				if !open {
					return
				}
			}
		}
	}()

	return done
}
