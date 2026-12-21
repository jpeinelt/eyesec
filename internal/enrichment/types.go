package enrichment

import (
	"fmt"
	"net/netip"
)

// Request represents the body to the Enrichment service.
// The information comes from an activity logs.
type Request struct {
	ID       int64      `json:"id"`
	Asset    string     `json:"asset"`
	IP       netip.Addr `json:"ip"`
	Category string     `json:"category"`
}

// Response contains the enrichment metadata for an activity record.
type Response struct {
	ASN           string `json:"asn"`
	Category      string `json:"category"` // MITRE technique identifier.
	CorrelationID int    `json:"correlationId"`
}

// HTTPError wraps the StatusCode of a service response.
type HTTPError struct {
	StatusCode int
}

func (e *HTTPError) Error() string {
	return fmt.Sprintf("enrichment server responded with HTTP %d", e.StatusCode)
}
