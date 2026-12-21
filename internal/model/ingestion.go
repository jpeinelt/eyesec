package model

// IngestionResult represents the result of the whole
// ingestion pipeline.
type IngestionResult struct {
	Received         int `json:"received"`
	Enriched         int `json:"enriched"`
	EnrichmentFailed int `json:"enrichment_failed"`
	Ingested         int `json:"ingested"`
}
