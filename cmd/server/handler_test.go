package main

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jpeinelt/eyesec/internal/analytics"
	"github.com/jpeinelt/eyesec/internal/enrichment"
	"github.com/jpeinelt/eyesec/internal/model"
)

func TestHandleIngest(t *testing.T) {
	tests := []struct {
		name           string
		categories     []string
		wantCalls      int32
		wantBatchSizes []int
	}{
		{
			name:           "all records valid",
			categories:     []string{"phishing", "contentinjection", "validaccounts"},
			wantCalls:      3,
			wantBatchSizes: []int{3},
		},
		{
			name:           "one invalid category",
			categories:     []string{"phishing", "unknown category", "validaccounts"},
			wantCalls:      2,
			wantBatchSizes: []int{2},
		},
		{
			name:           "no valid records",
			categories:     []string{"unknown category"},
			wantCalls:      0,
			wantBatchSizes: nil,
		},
		{
			name:           "single record",
			categories:     []string{"phishing"},
			wantCalls:      1,
			wantBatchSizes: []int{1},
		},
		{
			name:           "exactly one full batch",
			categories:     slices.Repeat([]string{"phishing"}, 20),
			wantCalls:      20,
			wantBatchSizes: []int{20},
		},
		{
			name:           "one record over batch limit",
			categories:     slices.Repeat([]string{"phishing"}, 21),
			wantCalls:      21,
			wantBatchSizes: []int{20, 1},
		},
		{
			name:           "multiple batches",
			categories:     slices.Repeat([]string{"phishing"}, 47),
			wantCalls:      47,
			wantBatchSizes: []int{20, 20, 7},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var enrichmentCalls atomic.Int32
			var batchSizes []int
			var batchMutex sync.Mutex

			enrichmentServer := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					enrichmentCalls.Add(1)

					w.Header().Set("Content-Type", "application/json")
					fmt.Fprint(w, `{
                        "asn": "ASN1337",
                        "category": "T1659",
                        "correlationId": 23578
                    }`)
				},
			))
			defer enrichmentServer.Close()

			analyticsServer := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					var records []analytics.Record

					if err := json.UnmarshalRead(r.Body, &records); err != nil {
						t.Errorf("failed to decode analytics records: %v", err)
						w.WriteHeader(http.StatusBadRequest)
						return
					}

					batchMutex.Lock()
					batchSizes = append(batchSizes, len(records))
					batchMutex.Unlock()

					w.Header().Set("Content-Type", "application/json")
					fmt.Fprintf(w,
						`{"status":"ok","itemsIngested":%d}`,
						len(records),
					)
				},
			))
			defer analyticsServer.Close()

			handler := &Handler{
				enrichmentClient: enrichment.NewClient(
					enrichmentServer.URL,
					"test-token",
				),
				analyticsClient: analytics.NewClient(
					analyticsServer.URL,
					"test-token",
					time.Millisecond,
				),
			}

			records := make([]model.ActivityLog, 0, len(test.categories))

			for i, category := range test.categories {
				records = append(records, model.ActivityLog{
					ID:        int64(i + 1),
					AssetName: "DC01",
					IP:        netip.MustParseAddr("192.168.1.1"),
					CreatedAt: time.Now().UTC(),
					Source:    "cloudflip",
					Category:  category,
				})
			}

			payload, err := json.Marshal(records)
			if err != nil {
				t.Fatalf("failed to marshal records: %v", err)
			}

			req := httptest.NewRequest(
				http.MethodPost,
				"/ingest",
				bytes.NewReader(payload),
			)
			req.Header.Set("Content-Type", "application/json")

			recorder := httptest.NewRecorder()

			handler.handleIngest(recorder, req)

			if recorder.Code != http.StatusOK {
				t.Errorf(
					"unexpected status: %d, body: %s",
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if got := enrichmentCalls.Load(); got != test.wantCalls {
				t.Errorf(
					"enrichment calls = %d, want %d",
					got,
					test.wantCalls,
				)
			}

			batchMutex.Lock()

			if !slices.Equal(batchSizes, test.wantBatchSizes) {
				t.Errorf(
					"analytics batch sizes = %v, want %v",
					batchSizes,
					test.wantBatchSizes,
				)
			}

			batchMutex.Unlock()
		})
	}
}
