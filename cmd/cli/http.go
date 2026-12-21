package main

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/jpeinelt/eyesec/internal/model"
)

const ingestPath = "ingest"

func sendRecords(serverURL string, records []model.ActivityLog) (model.IngestionResult, error) {
	payload, err := json.Marshal(records)
	if err != nil {
		return model.IngestionResult{}, fmt.Errorf("activity serialization failed: %w", err)
	}

	// client with a 30min timout, since the whole pipeline is processed synchronously.
	// Processing a larger input file could potentially time out before the all
	// logs are ingested.
	client := &http.Client{
		Timeout: 30 * time.Minute,
	}

	endpoint, err := url.JoinPath(serverURL, ingestPath)
	if err != nil {
		return model.IngestionResult{}, fmt.Errorf("server url is invalid: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return model.IngestionResult{}, fmt.Errorf("can't create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	res, err := client.Do(req)
	if err != nil {
		return model.IngestionResult{}, fmt.Errorf("sending ingestion request: %w", err)
	}
	defer res.Body.Close()

	// server still sends statistics when the ingestion fails
	// so we accept 502
	if res.StatusCode != http.StatusOK &&
		res.StatusCode != http.StatusBadGateway {
		return model.IngestionResult{}, fmt.Errorf(
			"server responded with status %q", res.Status,
		)
	}

	var result model.IngestionResult

	if err := json.UnmarshalRead(res.Body, &result); err != nil {
		return model.IngestionResult{}, fmt.Errorf(
			"failed to decode ingestion result: %w", err,
		)
	}

	if res.StatusCode == http.StatusBadGateway {
		return result, fmt.Errorf("analytics ingestion incomplete")
	}

	return result, nil
}
