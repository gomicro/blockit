package fileblocker_test

import (
	"context"
	"log"
	"os"
	"time"

	"github.com/gomicro/blockit/fileblocker"
)

func ExampleNew() {
	file, err := os.CreateTemp("", "blockit-example-*")
	if err != nil {
		log.Printf("creating file: %v", err)
		return
	}
	defer os.Remove(file.Name())
	err = file.Close()
	if err != nil {
		log.Printf("closing file: %v", err)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	blocker, err := fileblocker.New(ctx, file.Name(), time.Millisecond)
	if err != nil {
		log.Printf("creating file blocker: %v", err)
		return
	}

	done := blocker.Blockit(ctx)
	<-done
	// Output:
}
