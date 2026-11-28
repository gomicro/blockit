package blockit_test

import (
	"context"
	"log"
	"time"

	"github.com/gomicro/blockit"
	"github.com/gomicro/blockit/cbblocker"
)

func ExampleMultiBlocker() {
	ctx := context.Background()

	// Replace these callbacks with checks for the service's dependencies.
	checkDatabase := func(context.Context) error { return nil }
	checkTelemetry := func(context.Context) error { return nil }

	database, err := cbblocker.New(ctx, checkDatabase, time.Second)
	if err != nil {
		log.Printf("creating database blocker: %v", err)
		return
	}

	telemetry, err := cbblocker.New(ctx, checkTelemetry, time.Second)
	if err != nil {
		log.Printf("creating telemetry blocker: %v", err)
		return
	}

	var blockers blockit.MultiBlocker
	blockers.Add(database, telemetry)
	done := blockers.Blockit(ctx)
	<-done
	// Output:
}
