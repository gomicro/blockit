package cbblocker_test

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/gomicro/blockit/cbblocker"
)

func ExampleNew() {
	ctx := context.Background()
	attempts := 0
	check := func(context.Context) error {
		attempts++
		if attempts < 2 {
			return errors.New("not ready")
		}

		return nil
	}

	blocker, err := cbblocker.New(ctx, check, time.Millisecond)
	if err != nil {
		log.Printf("creating blocker: %v", err)
		return
	}

	done := blocker.Blockit(ctx)
	<-done
	// Output:
}
