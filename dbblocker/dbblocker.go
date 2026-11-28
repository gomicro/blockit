package dbblocker

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/gomicro/blockit/cbblocker"
)

// New polls db until a ping succeeds or either the constructor or
// blocking-call context is canceled.
func New(ctx context.Context, db *sql.DB) (*cbblocker.Blocker, error) {
	blocker, err := cbblocker.New(ctx, db.PingContext, time.Second)
	if err != nil {
		return nil, fmt.Errorf("creating database blocker: %w", err)
	}

	return blocker, nil
}
