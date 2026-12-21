package enrichment

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync/atomic"
	"testing"
)

func TestEnrich(t *testing.T) {
	request := Request{
		ID:       123,
		Asset:    "DC01",
		IP:       netip.MustParseAddr("192.168.1.1"),
		Category: "contentinjection",
	}
	expected := Response{
		ASN:           "ASN537",
		Category:      "T3324",
		CorrelationID: 456,
	}
	token := "test-token"
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost {
				t.Errorf("expected POST, got %q", r.Method)
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}

			if r.URL.Path != "/enrichment" {
				t.Errorf("expected '/enrichment', got %q", r.URL.Path)
				w.WriteHeader(http.StatusNotFound)
				return
			}

			if r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("expected 'application/json', got %q", r.Header.Get("Content-Type"))
				w.WriteHeader(http.StatusUnsupportedMediaType)
				return
			}

			if r.Header.Get("Authorization") != token {
				t.Errorf("expected %q, got %q", token, r.Header.Get("Authorization"))
				w.WriteHeader(http.StatusUnauthorized)
				return
			}

			var received Request
			if err := json.UnmarshalRead(r.Body, &received); err != nil {
				t.Errorf("error when deserializing activities, got %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			if received != request {
				t.Errorf("expected %+v, got %+v", request, received)
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			w.Header().Set("Content-Type", "application/json")

			if err := json.MarshalWrite(w, expected); err != nil {
				t.Errorf("could not serialize response: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusOK)
		},
	))
	defer server.Close()

	client := NewClient(server.URL, "test-token")

	_, err := client.Enrich(context.Background(), request)
	if err != nil {
		t.Errorf("Enrich() returned an error: %v", err)
	}
}

func TestEnrichHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		},
	))
	defer server.Close()

	client := NewClient(server.URL, "test-token")

	if _, err := client.Enrich(context.Background(), Request{}); err == nil {
		t.Errorf("Enrich() should return an error but was successful")
	}
}

func TestEnrichInvalidResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte("invalid json"))
		},
	))
	defer server.Close()

	client := NewClient(server.URL, "test-token")

	if _, err := client.Enrich(context.Background(), Request{}); err == nil {
		t.Errorf("Enrich() should return an error but was successful")
	}
}

func TestEnrichRetries(t *testing.T) {
	tests := []struct {
		name         string
		statusCodes  []int
		wantAttempts int32
		wantErr      bool
	}{
		{
			name: "transient failure followed by success",
			statusCodes: []int{
				http.StatusInternalServerError,
				http.StatusOK,
			},
			wantAttempts: 2,
			wantErr:      false,
		},
		{
			name: "retry attempts exhausted",
			statusCodes: []int{
				http.StatusInternalServerError,
				http.StatusInternalServerError,
				http.StatusInternalServerError,
			},
			wantAttempts: 3,
			wantErr:      true,
		},
		{
			name: "permanent failure",
			statusCodes: []int{
				http.StatusBadRequest,
			},
			wantAttempts: 1,
			wantErr:      true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var attempts atomic.Int32

			server := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					index := int(attempts.Add(1)) - 1

					if index >= len(test.statusCodes) {
						t.Error("unexpected additional retry")
						w.WriteHeader(http.StatusBadRequest)
						return
					}

					status := test.statusCodes[index]

					w.Header().Set("Content-Type", "application/json")
					w.WriteHeader(status)

					if status == http.StatusOK {
						// quick return of a valid record without marshaling
						fmt.Fprint(w, `{
                            "asn": "ASN1337",
                            "category": "T1659",
                            "correlationId": 23578
                        }`)
					}
				},
			))
			defer server.Close()

			client := NewClient(server.URL, "test-token")

			request := Request{
				ID:       1,
				Asset:    "DC01",
				IP:       netip.MustParseAddr("192.168.0.1"),
				Category: "contentinjection",
			}

			_, err := client.Enrich(context.Background(), request)

			if (err != nil) != test.wantErr {
				t.Errorf(
					"Enrich() error = %v, wantErr = %v",
					err,
					test.wantErr,
				)
			}

			if got := attempts.Load(); got != test.wantAttempts {
				t.Errorf(
					"attempts = %d, want %d",
					got,
					test.wantAttempts,
				)
			}
		})
	}
}
