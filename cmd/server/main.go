// Command server provides an HTTP endpoint for ingesting activity logs,
// enriching them and forwarding them to the Analytics Service.
//
// Processing is synchronous, allowing callers to receive the final
// ingestion statistics in the HTTP response.
package main

import (
	"errors"
	"log"
	"net/http"
	"os"

	"github.com/joho/godotenv"
	"github.com/jpeinelt/eyesec/internal/analytics"
	"github.com/jpeinelt/eyesec/internal/enrichment"
)

func main() {
	err := godotenv.Load(".env.server")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Fatalf("loading server configuration: %q", err)
	}

	serverAddress := os.Getenv("SERVER_ADDR")
	if serverAddress == "" {
		// Restrict network exposure by default because the
		// ingestion endpoint is unauthenticated.
		serverAddress = "127.0.0.1:8080"
	}

	enrichmentURL := os.Getenv("ENRICHMENT_URL")
	if enrichmentURL == "" {
		log.Fatalln("no URL for enrichment service provided")
	}

	enrichmentAuthToken := os.Getenv("ENRICHMENT_AUTH_TOKEN")
	if enrichmentAuthToken == "" {
		log.Fatalln("no auth token for enrichment service provided")
	}

	analyticsURL := os.Getenv("ANALYTICS_URL")
	if enrichmentURL == "" {
		log.Fatalln("no URL for analytics service provided")
	}

	analyticsAuthToken := os.Getenv("ANALYTICS_AUTH_TOKEN")
	if enrichmentAuthToken == "" {
		log.Fatalln("no auth token for analytics service provided")
	}

	// Initialize downstream clients once to reuse HTTP connections and
	// enforce a shared Analytics rate limit across ingestion requests.
	handler := Handler{
		enrichmentClient: enrichment.NewClient(
			enrichmentURL,
			enrichmentAuthToken,
		),
		analyticsClient: analytics.NewClient(
			analyticsURL,
			analyticsAuthToken,
			analytics.RateInterval,
		),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /ingest", handler.handleIngest)

	err = http.ListenAndServe(serverAddress, mux)
	if err != nil {
		log.Println(err)
	}
}
