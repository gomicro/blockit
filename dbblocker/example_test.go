package dbblocker_test

import (
	"context"
	"database/sql"
	"log"

	"github.com/gomicro/blockit/dbblocker"
)

func ExampleNew() {
	ctx := context.Background()

	// An application would use its own *sql.DB instead of this test connector.
	db := sql.OpenDB(pingConnector{ping: func(context.Context) error { return nil }})
	defer func() {
		err := db.Close()
		if err != nil {
			log.Printf("closing database: %v", err)
		}
	}()

	blocker, err := dbblocker.New(ctx, db)
	if err != nil {
		log.Printf("creating database blocker: %v", err)
		return
	}

	done := blocker.Blockit(ctx)
	<-done
	// Output:
}
