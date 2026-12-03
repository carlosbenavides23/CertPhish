# Architecture

## Approved approach

Reuse the core of [certstream-server-go](https://github.com/d-Rickyy-b/certstream-server-go), study its original behavior, and adapt it into a specialized local process. A WebSocket server is unnecessary if the detector consumes events directly in memory. CertPhish does not need to listen for incoming connections to query public CT logs.

First test upstream without modifications; then integrate the detector and remove unnecessary components. Preserve the collection core as much as possible. Retain it if it performs adequately; reconsider a custom collector only when demonstrated limitations justify it. Pin the exact upstream version during development after verifying its status and license.

```mermaid
flowchart TD
    CT[Public CT logs] --> R[Reused collector]
    R --> A[Adapter and normalization]
    A --> D[Deduplication]
    D --> F[Initial detection]
    F -->|Preselected candidates| E[Selective enrichment]
    F -->|Insufficient evidence| L[Discard]
    E --> C[Final classification]
    C -->|Low| L
    C -->|Medium or high| DB[(SQLite)]
    CLI[ctph CLI] --> DB
    CLI --> R
    S[JSONL samples] --> A
```

The diagram represents the logical flow; experimental replay must use a destination isolated from operational SQLite. Low-priority candidates may contribute to aggregate counters but are not stored individually during normal operation.

## Module boundaries

| Logical module | Responsibility |
|---|---|
| Collector | Discover logs, download entries, interpret certificates, manage concurrency, indices, and retries. |
| Adapter | Transform upstream data into a stable internal model; isolate the detector from the provider. |
| Normalization and deduplication | Normalize DNS names, retain certificate context, and eliminate redundant work within bounded resources. |
| Detection | Evaluate lexical, identity, certificate, and other enabled signals. |
| Enrichment | Obtain external data for preselected candidates through RDAP, DNS, and reputation sources as each source is implemented. |
| Classification | Combine evidence and assign priority using configurable thresholds. |
| Persistence | Manage SQLite, transactions, retention, queries, and backups. |
| Statistics | Measure volume, errors, throughput, and noise reduction. |
| Control | Start, gracefully stop, report status, and prevent incompatible concurrent runs. |
| Configuration | Load and validate rules, profiles, and parameters. |
| Experimentation | Explicitly capture samples, replay them, and compare configurations. |
| CLI | Expose operations and output formats without incorporating detection logic. |

These are modules within one application, not separate services or a requirement to create one package per row. Favor small, useful interfaces and avoid premature abstractions.

## Upstream: retain versus remove

| Retain | Remove or disable if unnecessary |
|---|---|
| CT log discovery | WebSocket server and client management |
| Traditional CT and Static CT | WebSocket stream serialization and compression |
| X.509 and precertificate parsing | Kafka and NSQ integrations |
| Concurrency, buffers, retries | Incoming HTTPS and unnecessary proxy configuration |
| Indices and recovery | Prometheus exporter, subject to evaluation |
| Log list updates and management | Unneeded original CLI/configuration; adapt |

This table is an adaptation target, not a code audit. First review internal dependencies and the `CertProcessor` interface mentioned during design discussions; verify whether it allows a custom processor to be inserted without altering the collector. Do not remove reliability mechanisms merely because they appear ancillary. Disable before removing; verify that collection still works. Record the upstream commit and modifications to facilitate updates.

## Processing and performance

The initial filter uses local event data; only relevant candidates proceed to external queries. Deduplication must not conceal new evidence (for example, another SAN or a new observation). Eliminating intermediate WebSocket/JSON may reduce processing and dependencies but does not guarantee lower CT network traffic; measure it. Limits, queues, and batch sizes depend on an actual baseline rather than earlier estimates.
