package integration

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jpeinelt/eyesec/internal/analytics"
)

func TestFullIngestionFlow(t *testing.T) {
	ctx, cancel := context.WithTimeout(
		context.Background(),
		60*time.Second,
	)
	defer cancel()

	var enrichmentCalls atomic.Int32
	var ingestedRecords atomic.Int32

	// Mock Enrichment Service.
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

	// Mock Analytics Service.
	analyticsServer := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			var records []analytics.Record

			if err := json.UnmarshalRead(r.Body, &records); err != nil {
				t.Errorf("failed to decode analytics request: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			ingestedRecords.Add(int32(len(records)))

			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w,
				`{"status":"ok","itemsIngested":%d}`,
				len(records),
			)
		},
	))
	defer analyticsServer.Close()

	// Create a temporary CSV file.
	tempDir := t.TempDir()
	csvPath := filepath.Join(tempDir, "activities.csv")

	csv := `id;asset_name;ip;created_at;source;category
1;DC01;192.168.0.1;27/02/2024 00:00;cloudflip;content injection
2;DC02;192.168.0.2;27/02/2024 00:00;cloudflip;phising
3;DC03;192.168.0.3;27/02/2024 00:00;cloudflip;unknown category
`

	if err := os.WriteFile(csvPath, []byte(csv), 0600); err != nil {
		t.Fatalf("failed to create CSV file: %v", err)
	}

	// Find an available local port for the microservice.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to allocate server port: %v", err)
	}

	serverAddr := listener.Addr().String()
	listener.Close()

	// Build both executables.
	serverBinary := filepath.Join(tempDir, "server")
	cliBinary := filepath.Join(tempDir, "cli")

	buildBinary(t, ctx, serverBinary, "./cmd/server")
	buildBinary(t, ctx, cliBinary, "./cmd/cli")

	// Start the microservice with mocked downstream URLs.
	serverCmd := exec.CommandContext(ctx, serverBinary)

	serverCmd.Dir = tempDir
	serverCmd.Env = append(os.Environ(),
		"SERVER_ADDR="+serverAddr,
		"ENRICHMENT_URL="+enrichmentServer.URL,
		"ENRICHMENT_AUTH_TOKEN=test-token",
		"ANALYTICS_URL="+analyticsServer.URL,
		"ANALYTICS_AUTH_TOKEN=test-token",
	)

	serverCmd.Stdout = os.Stdout
	serverCmd.Stderr = os.Stderr

	if err := serverCmd.Start(); err != nil {
		t.Fatalf("failed to start server: %v", err)
	}

	defer func() {
		serverCmd.Process.Kill()
		serverCmd.Wait()
	}()

	waitForServer(t, ctx, serverAddr)

	// Run the real CLI against the real microservice.
	cliCmd := exec.CommandContext(
		ctx,
		cliBinary,
		"--file",
		csvPath,
	)

	cliCmd.Dir = tempDir
	cliCmd.Env = append(os.Environ(),
		"INGESTION_URL=http://"+serverAddr,
	)

	output, err := cliCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("CLI failed: %v\n%s", err, output)
	}

	t.Logf("CLI output:\n%s", output)

	// Verify that the unsupported category was skipped.
	if got := enrichmentCalls.Load(); got != 2 {
		t.Errorf("enrichment calls = %d, want 2", got)
	}

	if got := ingestedRecords.Load(); got != 2 {
		t.Errorf("ingested records = %d, want 2", got)
	}

	if !strings.Contains(string(output), "Confirmed ingested:") {
		t.Error("CLI did not report ingestion results")
	}
}

func buildBinary(
	t *testing.T,
	ctx context.Context,
	outputPath string,
	packagePath string,
) {
	t.Helper()

	cmd := exec.CommandContext(
		ctx,
		"go",
		"build",
		"-o",
		outputPath,
		packagePath,
	)

	// Go runs tests from their package directory.
	// Move back to the project root.
	cmd.Dir = ".."

	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf(
			"failed to build %s: %v\n%s",
			packagePath,
			err,
			output,
		)
	}
}

func waitForServer(
	t *testing.T,
	ctx context.Context,
	addr string,
) {
	t.Helper()

	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	for {
		conn, err := net.DialTimeout(
			"tcp",
			addr,
			100*time.Millisecond,
		)

		if err == nil {
			conn.Close()
			return
		}

		select {
		case <-ctx.Done():
			t.Fatalf("server did not become ready: %v", ctx.Err())

		case <-ticker.C:
		}
	}
}
