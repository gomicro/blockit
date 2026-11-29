package channelblocker_test

import (
	"context"
	"log"

	"github.com/gomicro/blockit/channelblocker"
)

func ExampleNew() {
	ready := make(chan struct{})
	close(ready)

	blocker, err := channelblocker.New(context.Background(), ready)
	if err != nil {
		log.Printf("creating channel blocker: %v", err)
		return
	}

	done := blocker.Blockit(context.Background())
	<-done
	// Output:
}
