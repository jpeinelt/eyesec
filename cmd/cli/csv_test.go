package main

import (
	"net/netip"
	"testing"
	"time"

	"github.com/jpeinelt/eyesec/internal/model"
)

func TestParseRecord(t *testing.T) {
	id := "14379"
	var validID int64 = 14379
	name := "my_server"
	ip := "192.168.1.1"
	validIP := netip.MustParseAddr(ip)
	date := "27/02/2024 00:00"
	validDate := time.Date(2024, time.February, 27, 0, 0, 0, 0, time.UTC)
	source := "cloudflip"
	category := "injection"

	tests := []struct {
		name    string
		input   []string
		want    model.ActivityLog
		wantErr bool
	}{
		{
			name: "invalid ID",
			input: []string{
				"abc", name, ip, date, source,
			},
			wantErr: true,
		},
		{
			name: "valid with category",
			input: []string{
				id, name, ip, date, source, category,
			},
			want: model.ActivityLog{
				ID:        validID,
				AssetName: name,
				IP:        validIP,
				CreatedAt: validDate,
				Source:    source,
				Category:  category,
			},
		},
		{
			name: "valid without category",
			input: []string{
				id, name, ip, date, source,
			},
			want: model.ActivityLog{
				ID:        validID,
				AssetName: name,
				IP:        validIP,
				CreatedAt: validDate,
				Source:    source,
			},
		},
		{
			name: "invalid too few fields",
			input: []string{
				id, name, date, source,
			},
			wantErr: true,
		},
		{
			name: "invalid too many fields",
			input: []string{
				id, name, ip, date, source, category, category,
			},
			wantErr: true,
		},
		{
			name: "invalid IP",
			input: []string{
				id, name, "NAN", date, source,
			},
			wantErr: true,
		},
		{
			name: "invalid created_utc field",
			input: []string{
				id, name, ip, "34.13.1900 3:000", source,
			},
			wantErr: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseRecord(test.input)
			if (err != nil) != test.wantErr {
				t.Fatalf("wantErr = %t, got error = %v", test.wantErr, err)
			}
			if got != test.want {
				t.Fatalf("Expected %+v, got %+v", test.want, got)
			}
		})
	}
}
