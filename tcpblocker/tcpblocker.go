// Package tcpblocker waits for a TCP endpoint to become reachable.
package tcpblocker

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/gomicro/blockit/cbblocker"
)

var errInvalidAddress = errors.New("address must contain a host and numeric port from 1 to 65535")

// New polls address until a TCP connection succeeds or either context is
// canceled. Address must be a host and numeric port in host:port form; poll
// must be positive. Each connection attempt has a five-second timeout.
// Reachability does not imply application readiness.
func New(ctx context.Context, address string, poll time.Duration) (*cbblocker.Blocker, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" {
		return nil, fmt.Errorf("validating address: %w", errInvalidAddress)
	}

	portNumber, err := strconv.ParseUint(port, 10, 16)
	if err != nil || portNumber == 0 {
		return nil, fmt.Errorf("validating address: %w", errInvalidAddress)
	}

	p := probe{address: address, dialer: net.Dialer{Timeout: 5 * time.Second}}
	blocker, err := cbblocker.New(ctx, p.check, poll)
	if err != nil {
		return nil, fmt.Errorf("creating callback blocker: %w", err)
	}

	return blocker, nil
}

type probe struct {
	address string
	dialer  net.Dialer
}

func (p *probe) check(ctx context.Context) error {
	conn, err := p.dialer.DialContext(ctx, "tcp", p.address)
	if err != nil {
		return fmt.Errorf("check: connecting: %v", err)
	}

	err = conn.Close()
	if err != nil {
		return fmt.Errorf("check: closing connection: %v", err)
	}

	return nil
}
