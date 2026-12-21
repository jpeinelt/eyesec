# Eye Security — Activity Log Ingestion

A CLI and microservice for ingesting, enriching and forwarding malicious activity logs to an external Analytics Service.

## Overview

The solution consists of two executables:

- **CLI:** Reads CSV files, validates and parses activity logs, submits them to the ingestion microservice and reports processing results.
- **Server:** A microservice, that normalizes activity categories, enriches records using the Enrichment Service and forwards them in batches to the Analytics Service.

## Getting Started

### Prerequisites

- Go 1.27 or newer

### Configuration

Copy the provided example environment files and configure the service URLs and authentication credentials.

```bash
cp .env.server.example .env.server
cp .env.cli.example .env.cli
```

Environment variables take precedence over values loaded from the dotenv files.

### Running the Microservice

From the repository root:

```bash
go run ./cmd/server
```

### Running the CLI

In a separate terminal:

```bash
go run ./cmd/cli --file path/to/activities.csv
```

The CLI reports CSV parsing statistics, allowing the user to distinguish invalid input from  processing failures.

### Running the Tests

```bash
go test ./...
```

To additionally check for data races:

```bash
go test -race ./...
```

To run the full-flow integration test independently:

```bash
go test -v ./integration
```

Tests use local mock HTTP servers and do not require access to the external Enrichment or Analytics Services.

## Architecture

```text
                    CLI
                     │
            CSV parsing and validation
                     │
                POST /ingest
                     │
            Ingestion Microservice
                     │
            Category normalization
                     │
              Enrichment Client ──────► Enrichment Service
                     │                   Bounded retries
                     │
              Enriched records
                     │
              (Batches of 20)
                     │
              Analytics Client ───────► Analytics Service
                     │                   Shared rate limiter
                     │
              Ingestion result
                     │
                    CLI
```

### Project Structure

```text
cmd/
├── cli/           CLI, CSV parsing and HTTP submission
└── server/        HTTP endpoint and ingestion orchestration

internal/
├── model/         Shared activity and ingestion models
├── enrichment/    Enrichment client and category normalization
└── analytics/     Analytics client and rate limiting

integration/       Full-flow integration tests
```

The HTTP handler coordinates the ingestion workflow, while the external service clients encapsulate their respective API contracts and communication requirements.

Clients are instantiated during application initialization and injected into the handler. This enables HTTP connection reuse and allows sharing of the rate-limiting state across incoming requests.

## Architectural Decisions and Trade-offs

### Synchronous Processing

The ingestion endpoint processes requests synchronously and returns the final ingestion statistics to the CLI.

While this approach keeps the execution model straightforward, it also can lead to high
memory consumption for larger datasets or concurrent users. In case of unexpected exits, the
progress is lost and requests may remain open for serveral minutes, especially since the
Analytics Service has a strict rate limit.

For a production system handling larger datasets or concurrent users, asynchronous ingestion with persistent jobs would be a better approach, improve progress reporting and add independence from the lifetime of the client connection.

### Sequential Enrichment

Records are enriched sequentially before being forwarded to the Analytics Service.

Sequential processing was chosen to keep the implementation deterministic and avoid introducing concurrency and potentially overwhelming the Enrichment Service.

Depending on the endpoints reliability, enrichment may become a significant bottleneck. A bounded worker pool would be a possible optimization, if measurement of service latency and throughput give indications.

### In-Memory Processing

The CSV file and enriched records are held in memory during processing. This simplifies validation, error handling and batching.

Memory consumption grows with the number of records. For larger datasets, streaming CSV parsing and a bounded processing pipeline would be a better approach.

### Category Normalization

Activity categories are normalized using an explicit mapping of documented canonical values and known spelling or formatting variations.

Unsupported categories are treated as individual enrichment failures rather than silently mapped to potentially incorrect values.

In production, the category vocabulary should be managed centrally, with unknown values monitored and data-quality issues addressed upstream.

### Analytics Batching

The Analytics Service accepts a maximum of 20 records per request and permits one request every 10 seconds. Our batching respects these constraints.

### Shared Rate Limiting

The Analytics client uses a token bucket rate limiter with a capacity of one token and a replenishment interval of ten seconds.

The limiter is shared across incoming ingestion requests through a single Analytics client instance.

For production, if microservice replicas are required, a coordinated rate limiting or a centralized delivery mechanism would need to be implemented.

## Error Handling and Reliability

### Enrichment Retries

The Enrichment Service is treated as an unreliable downstream dependency.

Transient failures, including server-side HTTP errors and transport errors, are retried using bounded exponential backoff:

| Attempt | Delay before attempt |
|---------|---------------------:|
| First   | None                 |
| Second  | 500 ms               |
| Third   | 1 second             |

Permanent HTTP client errors and malformed responses are not retried.

The implementation assumes that repeating an enrichment request is safe.

### Individual Record Failures

A malformed or unsupported record does not prevent other valid records from being processed.

Individual enrichment failures are logged and included in the ingestion statistics.

For production, the failures should also be returned for easier clean up by the user.

### Analytics Delivery Failures

Analytics delivery stops after the first failed or incomplete batch.

Previously confirmed successful deliveries are preserved in the ingestion result returned to the CLI.

Analytics requests are not automatically retried because the API does not provide a known idempotency guarantee. If a network failure occurs after the remote service has processed a request, retrying the same batch could introduce duplicate records.

Consequently, the reported ingestion count represents **confirmed deliveries**, rather than a guarantee of the complete remote state.

A production implementation should potentially use idempotency keys, persistent delivery state and controlled retries.

### Timeouts and Cancellation

External HTTP requests use bounded timeouts to avoid waiting indefinitely for unavailable services.

The CLI uses a longer timeout to accommodate the complete synchronous processing workflow.


## Testing

| Area                   | Coverage                                                             |
|------------------------|----------------------------------------------------------------------|
| CSV parsing            | Valid and invalid records, optional fields                           |
| Category normalization | Canonical values, aliases and unsupported categories                 |
| Enrichment client      | HTTP communication, response decoding and downstream failures        |
| Enrichment retries     | Transient recovery, exhausted attempts and permanent failures        |
| Analytics client       | Request validation, batch-size boundaries and downstream failures    |
| Ingestion handler      | Multiple records, individual failures and batch construction         |
| CLI HTTP client        | Successful responses, partial delivery and communication failures    |
| Full-flow integration  | CSV input through both executables to mocked downstream services     |

The full-flow integration test builds and launches the CLI and microservice as separate processes. The downstream APIs are represented by local mock HTTP servers.

## Observability

The implementation uses Go's standard logging facilities.

The CLI provides separate parsing and ingestion statistics, making partial failures visible to the user.

For a production deployment, I would introduce structured logging with request correlation identifiers and metrics covering e.g.:

- Ingestion throughput and processing duration.
- Enrichment and Analytics request latency.
- Downstream error rates and retry counts.
- Category normalization failures.
- Rate-limiter waiting time.
- Confirmed and failed record deliveries.

## Security Considerations

Activity logs originate from potentially untrusted sources and may contain information about security incidents and internal infrastructure.

The implementation addresses several security concerns:

- CSV fields are parsed and validated before submission.
- Categories are validated against an explicit supported vocabulary.
- External service credentials are supplied through environment configuration.
- Bounded retries, request timeouts and rate limiting reduce the impact of downstream failures.


For production, I would additionally consider:

- Authentication and authorization for ingestion requests.
- Managed secret storage and credential rotation.
- TLS for service-to-service communication.
- Request-size limits and concurrency limits to mitigate resource exhaustion.

## Assumptions and Known Limitations

The following decisions were made to keep the implementation focused on the core requirements of the assessment:

| Limitation                           | Potential improvement                                             |
|--------------------------------------|-------------------------------------------------------------------|
| Synchronous ingestion                | Persistent asynchronous jobs and progress reporting               |
| Sequential enrichment                | Bounded concurrent enrichment                                     |
| In-memory processing                 | Streaming and bounded buffers                                     |
| Process-local rate limiting          | Distributed rate-limit coordination                               |
| Fixed retry policy                   | Configurable retry budgets and jitter                             |
| No persistent delivery state         | Durable queues and recovery after process termination             |
| No Analytics idempotency guarantee   | Idempotency keys and downstream deduplication                     |
| No ingestion endpoint authentication | Service identities and authorization policies                     |
| Explicit category mapping            | Centrally managed vocabulary and upstream data-quality monitoring |
