package enrichment

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"
)

const (
	maxAttempts    = 3
	initialBackoff = 500 * time.Microsecond
)

// Client communicates with the Enrichment Service handles retries for
// communication failures.
type Client struct {
	baseURL    string
	authToken  string
	httpClient *http.Client
}

// NewClient creates a new client with a base URL and an authentication Token.
func NewClient(baseURL, authToken string) *Client {
	httpClient := &http.Client{
		Timeout: 5 * time.Second,
	}

	return &Client{
		baseURL:    baseURL,
		authToken:  authToken,
		httpClient: httpClient,
	}
}

// Enrich sends an Request to the Enrichment Service, checks potential errors,
// and if applicable, retries the request. Only 5xx and network errors are deemed
// to be retryable.
func (c *Client) Enrich(ctx context.Context, request Request) (Response, error) {
	var lastErr error
	backoff := initialBackoff

	for attempt := 1; attempt <= maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return Response{}, err
		}

		response, err := c.enrichOnce(ctx, request)
		if err == nil {
			return response, nil
		}

		lastErr = err

		if ctx.Err() != nil {
			return Response{}, ctx.Err()
		}

		if !isRetryable(err) {
			return Response{}, err
		}

		if attempt == maxAttempts {
			break
		}

		select {
		case <-ctx.Done():
			return Response{}, ctx.Err()

		case <-time.After(backoff):
			backoff *= 2
		}
	}

	return Response{}, fmt.Errorf(
		"enrichment failed after %d attempts: %w",
		maxAttempts,
		lastErr,
	)
}

func (c *Client) enrichOnce(ctx context.Context, request Request) (Response, error) {
	endpoint, err := url.JoinPath(c.baseURL, "enrichment")
	if err != nil {
		return Response{}, fmt.Errorf("invalid enrichment enpoint URL: %w", err)
	}

	payload, err := json.Marshal(request)
	if err != nil {
		return Response{}, fmt.Errorf("invalid enrichment payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return Response{}, fmt.Errorf("failed to create enrichment request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", c.authToken)

	res, err := c.httpClient.Do(req)
	if err != nil {
		return Response{}, fmt.Errorf("failed to send enrichment request: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return Response{}, &HTTPError{
			StatusCode: res.StatusCode,
		}
	}

	var response Response

	err = json.UnmarshalRead(res.Body, &response)
	if err != nil {
		return Response{}, fmt.Errorf("failed to decode analytics response: %w", err)
	}

	return response, nil
}

func isRetryable(err error) bool {
	if errors.Is(err, context.Canceled) {
		return false
	}

	if httpErr, ok := errors.AsType[*HTTPError](err); ok {
		return httpErr.StatusCode >= 500 &&
			httpErr.StatusCode < 600
	}

	_, ok := errors.AsType[net.Error](err)
	return ok
}
