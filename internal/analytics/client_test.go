package analytics

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"testing"
	"time"
)

func TestSendBatchSize(t *testing.T) {
	tests := []struct {
		name      string
		batchSize int
		wantErr   bool
	}{
		{
			name:      "empty batch",
			batchSize: 0,
			wantErr:   true,
		},
		{
			name:      "minimum batch",
			batchSize: 1,
			wantErr:   false,
		},
		{
			name:      "maximum batch",
			batchSize: 20,
			wantErr:   false,
		},
		{
			name:      "oversized batch",
			batchSize: 21,
			wantErr:   true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					if test.wantErr {
						t.Error("unexpected HTTP request for invalid batch")
					}

					w.Header().Set("Content-Type", "application/json")
					fmt.Fprintf(w,
						`{"status":"ok","itemsIngested":%d}`,
						test.batchSize,
					)
				},
			))
			defer server.Close()

			client := NewClient(server.URL, "test-token", time.Millisecond)
			records := make([]Record, test.batchSize)

			_, err := client.Send(context.Background(), records)
			if (err != nil) != test.wantErr {
				t.Errorf("Send() error = %v, wantErr = %v",
					err, test.wantErr)
			}
		})
	}
}

func TestSendSuccess(t *testing.T) {
	records := []Record{
		{
			ID:            1,
			Asset:         "DC01",
			IP:            netip.MustParseAddr("192.168.0.1"),
			MitreCategory: "T1659",
			ASN:           "ASN1337",
			CorrelationID: 23578,
		},
	}

	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				t.Errorf("unexpected method: %s", r.Method)
			}

			if r.URL.Path != "/analytics" {
				t.Errorf("unexpected path: %s", r.URL.Path)
			}

			if r.Header.Get("Authorization") != "test-token" {
				t.Error("incorrect authorization header")
			}

			if r.Header.Get("Content-Type") != "application/json" {
				t.Error("incorrect content type")
			}

			var received []Record
			if err := json.UnmarshalRead(r.Body, &received); err != nil {
				t.Errorf("failed to decode request: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			if !slices.Equal(received, records) {
				t.Errorf("received %+v, want %+v", received, records)
			}

			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"status":"ok","itemsIngested":1}`)
		},
	))
	defer server.Close()

	client := NewClient(server.URL, "test-token", time.Millisecond)

	response, err := client.Send(context.Background(), records)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := Response{
		Status:        "ok",
		ItemsIngested: 1,
	}

	if response != expected {
		t.Errorf("got %+v, want %+v", response, expected)
	}
}

func TestSendInvalidResponse(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		body       string
	}{
		{
			name:       "bad request",
			statusCode: http.StatusBadRequest,
		},
		{
			name:       "rate limited",
			statusCode: http.StatusTooManyRequests,
		},
		{
			name:       "internal server error",
			statusCode: http.StatusInternalServerError,
		},
		{
			name:       "malformed JSON",
			statusCode: http.StatusOK,
			body:       `{invalid json`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(test.statusCode)
					fmt.Fprint(w, test.body)
				},
			))
			defer server.Close()

			client := NewClient(server.URL, "test-token", time.Millisecond)
			records := make([]Record, 1)

			_, err := client.Send(context.Background(), records)

			if err == nil {
				t.Error("expected an error, got nil")
			}
		})
	}
}
