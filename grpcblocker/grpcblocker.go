// Package grpcblocker waits for a gRPC health service to report serving.
package grpcblocker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gomicro/blockit/cbblocker"

	"google.golang.org/grpc"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
)

var (
	errNilConnection = errors.New("gRPC connection must not be nil")
	errNotServing    = errors.New("gRPC health status is not serving")
)

// New polls the gRPC health service until service reports SERVING or either
// context is canceled. An empty service checks the whole server. Poll must be
// positive. Each check has a five-second timeout. The caller owns conn and
// must close it when finished.
func New(ctx context.Context, conn *grpc.ClientConn, service string, poll time.Duration) (*cbblocker.Blocker, error) {
	if conn == nil {
		return nil, fmt.Errorf("validating connection: %w", errNilConnection)
	}

	p := probe{client: healthpb.NewHealthClient(conn), service: service}
	blocker, err := cbblocker.New(ctx, p.check, poll)
	if err != nil {
		return nil, fmt.Errorf("creating callback blocker: %w", err)
	}

	return blocker, nil
}

type probe struct {
	client  healthpb.HealthClient
	service string
}

func (p probe) check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	request := &healthpb.HealthCheckRequest{Service: p.service}
	response, err := p.client.Check(ctx, request)
	if err != nil {
		return fmt.Errorf("check: requesting health: %v", err)
	}
	if response.GetStatus() != healthpb.HealthCheckResponse_SERVING {
		return fmt.Errorf("check: status %s: %w", response.GetStatus(), errNotServing)
	}

	return nil
}
