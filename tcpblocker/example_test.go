package tcpblocker_test

import (
	"context"
	"log"
	"net"
	"time"

	"github.com/gomicro/blockit/tcpblocker"
)

func ExampleNew() {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Printf("opening listener: %v", err)
		return
	}
	defer listener.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	blocker, err := tcpblocker.New(ctx, listener.Addr().String(), time.Millisecond)
	if err != nil {
		log.Printf("creating TCP blocker: %v", err)
		return
	}

	done := blocker.Blockit(ctx)
	<-done
	// Output:
}
