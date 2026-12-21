package analytics

import "net/netip"

// Request represents a single analytics item communicated to
// the Analytics service.
type Record struct {
	ID            int64      `json:"id"`
	Asset         string     `json:"asset"`
	IP            netip.Addr `json:"ip"`
	MitreCategory string     `json:"category"`
	ASN           string     `json:"asn"`
	CorrelationID int        `json:"correlationId"`
}

// Response provides the return status and number of ingested items
// from the Analytics service.
type Response struct {
	Status        string `json:"status"`
	ItemsIngested int    `json:"itemsIngested"`
}
