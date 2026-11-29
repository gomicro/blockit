package httpblocker

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/gomicro/blockit/cbblocker"
)

var (
	errInvalidURL    = errors.New("url must have a valid http or https scheme and host")
	errInvalidStatus = errors.New("at least one status between 100 and 599 is required")
	errNilClient     = errors.New("http client must not be nil")
	errUnexpected    = errors.New("http status was not accepted")
)

// New polls target using GET until it returns an accepted status or a context
// is canceled. Its client follows redirects and has a five-second timeout.
// Poll must be positive, and statuses must contain at least one code from 100 to 599.
func New(ctx context.Context, target string, poll time.Duration, statuses ...int) (*cbblocker.Blocker, error) {
	client := &http.Client{Timeout: 5 * time.Second}
	blocker, err := NewWithClient(ctx, client, target, poll, statuses...)
	if err != nil {
		return nil, fmt.Errorf("creating HTTP blocker: %w", err)
	}

	return blocker, nil
}

// NewWithClient polls target using the supplied client's timeout and redirect
// settings. Poll must be positive, and statuses must contain at least one code
// from 100 to 599.
func NewWithClient(ctx context.Context, client *http.Client, target string, poll time.Duration, statuses ...int) (*cbblocker.Blocker, error) {
	if client == nil {
		return nil, fmt.Errorf("validating client: %w", errNilClient)
	}

	parsed, err := url.Parse(target)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return nil, fmt.Errorf("validating URL: %w", errInvalidURL)
	}
	port := parsed.Port()
	if port != "" {
		portNumber, err := strconv.Atoi(port)
		if err != nil || portNumber > 65535 {
			return nil, fmt.Errorf("validating URL: %w", errInvalidURL)
		}
	}

	if len(statuses) == 0 {
		return nil, fmt.Errorf("validating accepted statuses: %w", errInvalidStatus)
	}
	accepted := make(map[int]bool, len(statuses))
	for i := range statuses {
		status := statuses[i]
		if status < 100 || status > 599 {
			return nil, fmt.Errorf("validating accepted status %d: %w", status, errInvalidStatus)
		}
		accepted[status] = true
	}

	p := probe{client: client, target: target, accepted: accepted}
	blocker, err := cbblocker.New(ctx, p.check, poll)
	if err != nil {
		return nil, fmt.Errorf("creating callback blocker: %w", err)
	}

	return blocker, nil
}

type probe struct {
	client   *http.Client
	target   string
	accepted map[int]bool
}

func (p probe) check(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.target, nil)
	if err != nil {
		return fmt.Errorf("check: creating request: %w", err)
	}

	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("check: sending request: %v", err)
	}

	err = resp.Body.Close()
	if err != nil {
		return fmt.Errorf("check: closing response: %v", err)
	}

	if !p.accepted[resp.StatusCode] {
		return fmt.Errorf("check: status %d: %w", resp.StatusCode, errUnexpected)
	}

	return nil
}
