// Command cli reads activity logs from a CSV file, validates the records
// and submits them to the ingestion microservice.
//
// CSV parsing and server-side ingestion results are reported separately
// to distinguish input validation failures from downstream failures.
package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/joho/godotenv"
)

func main() {
	// Loading the dotenv file is optional, allowing configuration through
	// environment variables in automated and containerized environments.
	err := godotenv.Load(".env.cli")
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Fatalf("loading client configuration: %q", err)
	}

	ingestionURL := os.Getenv("INGESTION_URL")
	if ingestionURL == "" {
		ingestionURL = "http://localhost:8080"
	}

	// Read filePath flag
	var filePath string
	flag.StringVar(&filePath, "file", "", "path to a CSV file")
	flag.Parse()
	if filePath == "" {
		log.Fatal("need the path to a csv file with --file <path to csv>")
	}

	file, err := os.Open(filePath)
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()

	fmt.Printf("File loaded %q\n", file.Name())

	res, err := parseCSV(file)
	if err != nil {
		log.Fatalf("Could not read the file: %v", err)
	}

	fmt.Println("Successfully parsed records:", len(res.Records))
	fmt.Println("Rejected records:", len(res.Rejected))
	for _, rejected := range res.Rejected {
		fmt.Fprintf(os.Stderr, "Record: %d, Issue: %q\n",
			rejected.RecordNumber,
			rejected.Err)
	}

	fmt.Println("Uploading...")

	result, err := sendRecords(ingestionURL, res.Records)

	// Report available ingestion statistics before handling the error,
	// since downstream failures may occur after partial delivery.
	if result.Received > 0 {
		fmt.Printf("\nIngestion results:\n")
		fmt.Printf("  Records received:     %d\n", result.Received)
		fmt.Printf("  Successfully enriched: %d\n", result.Enriched)
		fmt.Printf("  Enrichment failures:   %d\n", result.EnrichmentFailed)
		fmt.Printf("  Confirmed ingested:    %d\n", result.Ingested)
	}

	if err != nil {
		log.Fatalf("ingestion failed: %v", err)
	}

	if result.Ingested != result.Received {
		log.Printf("warning: not all submitted records were ingested")
	}
}
