package cbblocker

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrInvalidPollInterval indicates that a poll interval is not positive.
var ErrInvalidPollInterval = errors.New("poll interval must be positive")

// Blocker polls a callback until it succeeds or its context is canceled.
type Blocker struct {
	ctx      context.Context
	callback func(context.Context) error
	duration time.Duration
}

// New polls callback until it returns nil or either the constructor
// context or blocking-call context is canceled. Callbacks must honor their
// context to stop an in-flight call. Blocking-call context values take
// precedence over constructor context values. New returns ErrInvalidPollInterval
// if poll is not positive.
func New(ctx context.Context, callback func(context.Context) error, poll time.Duration) (*Blocker, error) {
	if poll <= 0 {
		return nil, fmt.Errorf("creating callback blocker: %w", ErrInvalidPollInterval)
	}

	return &Blocker{
		ctx:      ctx,
		callback: callback,
		duration: poll,
	}, nil
}

// Blockit closes its completion channel when polling finishes or
// either context is canceled. It sends no value on the channel.
func (b *Blocker) Blockit(ctx context.Context) <-chan struct{} {
	out := make(chan struct{})
	if ctx.Err() != nil || b.ctx.Err() != nil {
		close(out)
		return out
	}

	causeCtx, cancel := context.WithCancelCause(context.Background())
	callbackCtx := &mergedContext{
		Context: causeCtx,
		call:    ctx,
		base:    b.ctx,
		done:    make(chan struct{}),
		cancel:  cancel,
	}
	done := make(chan struct{})

	go func() {
		defer close(done)

		for {
			if ctx.Err() != nil || b.ctx.Err() != nil {
				return
			}

			err := b.callback(callbackCtx)
			if err == nil {
				return
			}

			timer := time.NewTimer(b.duration)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-b.ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
	}()

	go func() {
		defer close(out)

		select {
		case <-ctx.Done():
			callbackCtx.finish(ctx.Err(), context.Cause(ctx))
		case <-b.ctx.Done():
			callbackCtx.finish(b.ctx.Err(), context.Cause(b.ctx))
		case <-done:
			switch {
			case ctx.Err() != nil:
				callbackCtx.finish(ctx.Err(), context.Cause(ctx))
			case b.ctx.Err() != nil:
				callbackCtx.finish(b.ctx.Err(), context.Cause(b.ctx))
			default:
				callbackCtx.finish(context.Canceled, context.Canceled)
			}
		}
	}()

	return out
}

type mergedContext struct {
	context.Context
	call context.Context
	base context.Context

	// A separate done channel makes derived contexts observe this context's Err.
	done   chan struct{}
	cancel context.CancelCauseFunc
	err    error
}

func (c *mergedContext) finish(err, cause error) {
	c.err = err
	c.cancel(cause)
	close(c.done)
}

func (c *mergedContext) Deadline() (time.Time, bool) {
	deadline, ok := c.call.Deadline()
	baseDeadline, baseOK := c.base.Deadline()
	if baseOK && (!ok || baseDeadline.Before(deadline)) {
		return baseDeadline, true
	}

	return deadline, ok
}

func (c *mergedContext) Done() <-chan struct{} {
	return c.done
}

func (c *mergedContext) Err() error {
	select {
	case <-c.done:
		return c.err
	default:
		return nil
	}
}

func (c *mergedContext) Value(key any) any {
	value := c.Context.Value(key)
	if value != nil {
		return value
	}

	value = c.call.Value(key)
	if value != nil {
		return value
	}

	value = c.base.Value(key)
	return value
}
