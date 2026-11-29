package grpcblocker_test

import (
	"context"
	"log"
	"net"
	"time"

	"github.com/gomicro/blockit/grpcblocker"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

func ExampleNew() {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Printf("opening listener: %v", err)
		return
	}
	server := grpc.NewServer()
	healthpb.RegisterHealthServer(server, health.NewServer())
	stopped := make(chan error, 1)
	go func() {
		stopped <- server.Serve(listener)
	}()
	defer func() {
		server.Stop()
		err := <-stopped
		if err != nil {
			log.Printf("serving gRPC: %v", err)
		}
	}()

	conn, err := grpc.NewClient("passthrough:///"+listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		log.Printf("creating connection: %v", err)
		return
	}
	defer conn.Close()

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	blocker, err := grpcblocker.New(ctx, conn, "", time.Millisecond)
	if err != nil {
		log.Printf("creating gRPC blocker: %v", err)
		return
	}
	<-blocker.Blockit(ctx)
	// Output:
}
