package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jpeinelt/eyesec/internal/model"
)

func TestSendRecords(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		body       string
		want       model.IngestionResult
		wantErr    bool
	}{
		{
			name:       "successful ingestion",
			statusCode: http.StatusOK,
			body: `{
                "received": 3,
                "enriched": 3,
                "enrichment_failed": 0,
                "ingested": 3
            }`,
			want: model.IngestionResult{
				Received: 3,
				Enriched: 3,
				Ingested: 3,
			},
		},
		{
			name:       "partial analytics ingestion",
			statusCode: http.StatusBadGateway,
			body: `{
                "received": 3,
                "enriched": 3,
                "enrichment_failed": 0,
                "ingested": 2
            }`,
			want: model.IngestionResult{
				Received: 3,
				Enriched: 3,
				Ingested: 2,
			},
			wantErr: true,
		},
		{
			name:       "server error",
			statusCode: http.StatusInternalServerError,
			wantErr:    true,
		},
		{
			name:       "malformed response",
			statusCode: http.StatusOK,
			body:       `{invalid json`,
			wantErr:    true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(test.statusCode)
					fmt.Fprint(w, test.body)
				},
			))
			defer server.Close()

			records := make([]model.ActivityLog, 3)

			result, err := sendRecords(server.URL, records)

			if (err != nil) != test.wantErr {
				t.Errorf(
					"sendRecords() error = %v, wantErr = %v",
					err,
					test.wantErr,
				)
			}

			if result != test.want {
				t.Errorf(
					"sendRecords() result = %+v, want %+v",
					result,
					test.want,
				)
			}
		})
	}
}

func TestSendRecordsConnectionError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		},
	))
	server.Close()

	_, err := sendRecords(server.URL, make([]model.ActivityLog, 0))
	if err == nil {
		t.Fatal("expected a connection error, got nil")
	}
}
