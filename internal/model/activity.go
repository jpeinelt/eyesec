package model

import (
	"net/netip"
	"time"
)

// ActivityLog represents one entry in user-provided acitivity log.
type ActivityLog struct {
	ID        int64      `json:"id"`
	AssetName string     `json:"asset_name"`
	IP        netip.Addr `json:"ip"`
	CreatedAt time.Time  `json:"created_at"`
	Source    string     `json:"source"`
	Category  string     `json:"category,omitempty"`
}
