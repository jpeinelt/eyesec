package analytics

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/time/rate"
)

// Maximum of records that can be processed per batch.
const (
	// MaxBatchSize is the maximum number of records accepted
	// by the Analytics Service in a single request.
	MaxBatchSize = 20

	// RateInterval is the rate limit with which the Analytics Service
	// accepts requests.
	RateInterval = 10 * time.Second
)

// Client communicates with the Analytics Service and enforces
// its rate limit across concurrent ingestion requests.
type Client struct {
	baseURL    string
	authToken  string
	httpClient *http.Client
	limiter    *rate.Limiter
}

// NewClient creates a new client for the Analytics service with a base url,
// an authentication token and a rate interval.
func NewClient(baseURL, authToken string, rateInterval time.Duration) *Client {
	httpClient := &http.Client{
		Timeout: 5 * time.Second,
	}

	return &Client{
		baseURL:    baseURL,
		authToken:  authToken,
		httpClient: httpClient,
		limiter:    rate.NewLimiter(rate.Every(rateInterval), 1),
	}
}

// Send sends batches of records with a maximum size of `MaxBatchSize` to the
// Analytics service.
func (c *Client) Send(ctx context.Context, records []Record) (Response, error) {
	if len(records) < 1 || len(records) > MaxBatchSize {
		return Response{}, fmt.Errorf("invalid analytics batch size: got %d, expected 1-%d",
			len(records),
			MaxBatchSize)
	}

	endpoint, err := url.JoinPath(c.baseURL, "analytics")
	if err != nil {
		return Response{}, fmt.Errorf("invalid analytics endpoint URL: %w", err)
	}

	payload, err := json.Marshal(records)
	if err != nil {
		return Response{}, fmt.Errorf("invalid analytics payload: %w", err)
	}

	if err := c.limiter.Wait(ctx); err != nil {
		return Response{}, fmt.Errorf(
			"failed to wait for analytics rate limiter: %w", err,
		)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		endpoint,
		bytes.NewReader(payload),
	)
	if err != nil {
		return Response{}, fmt.Errorf("failed to create analytics request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", c.authToken)

	res, err := c.httpClient.Do(req)
	if err != nil {
		return Response{}, fmt.Errorf("failed to send analytics request: %w", err)
	}
	defer res.Body.Close()

	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return Response{}, fmt.Errorf("server responded with status %q", res.Status)
	}

	var response Response

	err = json.UnmarshalRead(res.Body, &response)
	if err != nil {
		return Response{}, fmt.Errorf("failed to decode analytics response: %w", err)
	}

	return response, nil
}
