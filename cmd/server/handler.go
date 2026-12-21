package main

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"log"
	"net/http"
	"slices"
	"time"

	"github.com/jpeinelt/eyesec/internal/analytics"
	"github.com/jpeinelt/eyesec/internal/enrichment"
	"github.com/jpeinelt/eyesec/internal/model"
)

// Handler coordinates activity log ingestion, enrichment and
// delivery to the Analytics Service.
//
// The clients are shared across incoming requests to reuse HTTP connections
// and enforce a common Analytics rate limit.
type Handler struct {
	enrichmentClient *enrichment.Client
	analyticsClient  *analytics.Client
}

// handleIngest processes activity logs synchronously and returns
// ingestion statistics, including partially successful deliveries.
func (h *Handler) handleIngest(w http.ResponseWriter, r *http.Request) {
	startedAt := time.Now()

	var activityLogs []model.ActivityLog

	err := json.UnmarshalRead(r.Body, &activityLogs)
	if err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if len(activityLogs) == 0 {
		http.Error(w, "no activity logs provided", http.StatusBadRequest)
		return
	}

	result := model.IngestionResult{
		Received: len(activityLogs),
	}

	log.Printf("received %d activity logs", len(activityLogs))

	enrichedRecords := make([]analytics.Record, 0, len(activityLogs))

	for _, activity := range activityLogs {
		if r.Context().Err() != nil {
			return
		}

		enriched, err := h.enrichActivityLog(r.Context(), activity)
		if err != nil {
			result.EnrichmentFailed++

			log.Printf(
				"failed to enrich activity log %d: %v",
				activity.ID,
				err,
			)
			continue
		}

		enrichedRecords = append(enrichedRecords, enriched)
	}
	result.Enriched = len(enrichedRecords)

	ingested, err := h.sendBatches(r.Context(), enrichedRecords)
	result.Ingested = ingested

	if err != nil {
		log.Printf("analytics delivery failed: %v", err)
		writeIngestionResult(w, http.StatusBadGateway, result)
		return
	}

	log.Printf(
		"ingestion completed: received=%d enriched=%d failed=%d ingested=%d duration=%s",
		result.Received,
		result.Enriched,
		result.EnrichmentFailed,
		result.Ingested,
		time.Since(startedAt),
	)

	writeIngestionResult(w, http.StatusOK, result)
}

// enrichActivityLog normalizes an activity's category, retrieves its
// enrichment metadata and constructs the corresponding Analytics record.
func (h *Handler) enrichActivityLog(
	ctx context.Context,
	activityLog model.ActivityLog,
) (analytics.Record, error) {
	normalizedCategory, err := enrichment.NormalizeCategory(activityLog.Category)
	if err != nil {
		return analytics.Record{}, fmt.Errorf("record has unknown category: %w", err)
	}

	request := enrichment.Request{
		ID:       activityLog.ID,
		Asset:    activityLog.AssetName,
		IP:       activityLog.IP,
		Category: normalizedCategory,
	}

	enriched, err := h.enrichmentClient.Enrich(ctx, request)
	if err != nil {
		return analytics.Record{}, fmt.Errorf(
			"enrichment failed for log: %d with %w", activityLog.ID, err,
		)
	}

	analyticsRecord := analytics.Record{
		ID:            activityLog.ID,
		Asset:         activityLog.AssetName,
		IP:            activityLog.IP,
		MitreCategory: enriched.Category,
		ASN:           enriched.ASN,
		CorrelationID: enriched.CorrelationID,
	}

	return analyticsRecord, nil
}

// sendBatches delivers enriched records in batches, stopping at
// the first failed or incomplete delivery since the service does
// not provide idempotency guarantees.
//
// It returns the number of confirmed ingestions even when an error occurs.
func (h *Handler) sendBatches(
	ctx context.Context,
	records []analytics.Record,
) (int, error) {
	totalIngested := 0

	for batch := range slices.Chunk(records, analytics.MaxBatchSize) {
		response, err := h.analyticsClient.Send(ctx, batch)
		if err != nil {
			return totalIngested, fmt.Errorf(
				"failed to send analytics batch: %w", err,
			)
		}

		if response.ItemsIngested < 0 ||
			response.ItemsIngested > len(batch) {
			return totalIngested, fmt.Errorf(
				"invalid analytics ingestion count: %d",
				response.ItemsIngested,
			)
		}

		totalIngested += response.ItemsIngested

		if response.Status != "ok" ||
			response.ItemsIngested != len(batch) {
			return totalIngested, fmt.Errorf(
				"analytics batch ingestion incomplete",
			)
		}
	}

	return totalIngested, nil
}

// writeIngestionResult writes the ingestion statistics as a JSON
// response.
func writeIngestionResult(
	w http.ResponseWriter,
	status int,
	result model.IngestionResult,
) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if err := json.MarshalWrite(w, result); err != nil {
		log.Printf("failed to write ingestion result: %v", err)
	}
}
