# Architecture

## Approved approach

Reuse the core of [certstream-server-go](https://github.com/d-Rickyy-b/certstream-server-go), study its original behavior, and adapt it into a specialized local process. A WebSocket server is unnecessary if the detector consumes events directly in memory. CertPhish does not need to listen for incoming connections to query public CT logs.

First test upstream without modifications; then integrate the detector and remove unnecessary components. Preserve the collection core as much as possible. Retain it if it performs adequately; reconsider a custom collector only when demonstrated limitations justify it. The source baseline below identifies the pinned upstream revision; runtime reliability qualification is still pending. The current headless implementation is described below, separately from the historical upstream review.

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

The diagram represents the eventual system flow, including later enrichment and persistence. Detector output itself includes all priorities under the Task 3.1 contract below; discard/persistence decisions belong to the corresponding consumer. Experimental replay must use a destination isolated from operational SQLite. Low-priority candidates may contribute to aggregate counters but are not stored individually during normal operation.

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

## Detection contracts — Task 3.1

Status: owner-approved architecture and acceptance contract; normalization/provenance is implemented under Task 3.2.2, while the evaluator and classification remain unimplemented. Its location is `internal/detection/`. The input remains the existing `event.Event` from `internal/event`, without initial changes or certificate reparsing. Detection depends on this shared contract, not collector-specific models, acquisition, parser or checkpoint internals. Existing field absence, identity scope, provenance and ownership semantics remain applicable.

### Analysis and result boundaries

Evaluate each full DNS name or wildcard pattern individually, preserving shared certificate context. Registrable domains may provide context but must not merge candidate identities. A finding about one name must not automatically transfer risk to another name in the same certificate. Implemented normalization, wildcard and provenance semantics are defined in [Detection](DETECTION.md#normalization-and-provenance--task-322).

Separate the event assessment from its individual domain assessments. The approved semantic output requirements below do not prescribe Go structs, signatures, encodings or numeric policy parameters.

| Result responsibility | Required information |
|---|---|
| Event assessment | Event identity where available, source/observation provenance, shared certificate context, event diagnostics, coverage/completeness and association with the individual domain assessments. An event with no valid candidates must be represented explicitly. |
| Domain assessment | Individual name/pattern identity and provenance, score, priority, findings, coverage, completeness and novelty, with traceability to its event context. |
| Findings and policy traceability | Evidence sufficient to explain the assessment and its score/priority, identification of the evaluation policy and the rules/configuration used. Concrete version identifiers and evidence structures remain pending. |

Produce assessments for all priorities. The corresponding consumer owns persistence decisions; the detector must not suppress low-priority results to implement storage policy. The system-level low/medium/high retention rules remain in [Storage](STORAGE.md#data-policy). Novelty and risk are separate indicators; novelty does not establish maliciousness or domain registration age. Priority and completeness are also independent; see [Detection](DETECTION.md#assessment-completeness).

### Execution, errors and completion

Begin synchronously and sequentially using the existing delivery queue of 1,000 waiting events plus its existing single callback. Introduce no detector queue or detector concurrency initially. Delivery completes only after analysis and synchronous consumption of the result have completed; returning successfully after enqueueing unfinished detector/output work would violate this contract. Completion of the callback is not a transactional persistence acknowledgement and does not strengthen source checkpoint or crash-durability guarantees.

Invalid names produce nonfatal diagnostics; valid peers may still be evaluated. No-valid-candidate events are explicit results, not internal failures or invented low-priority candidates. Internal errors propagate through the existing delivery error contract. Detection and result consumption must honor cooperative cancellation; unfinished work must not be represented as a completed assessment. Exact partial-result publication and result-consumer interfaces remain to be specified before integration, without changing these semantics.

Any subsequent optimization or concurrency change requires measurement and justification. Functional, performance and detection-quality acceptance are separate and defined in [Experimentation](EXPERIMENTATION.md#detection-core-acceptance--task-31).

## Integrated upstream source

Task 2.1 incorporates the complete original tree from [certstream-server-go](https://github.com/d-Rickyy-b/certstream-server-go), version `v1.10.1`, commit `6ae7d175ed0d4c95e58258fc7c735160dc35e7c2`, into `upstream/certstream-server-go/`. It was exported from that Git revision without a nested repository or submodule. All 59 tracked files were compared byte-for-byte with Git objects from the pinned revision, including `go.mod`, `go.sum`, the MIT `LICENSE`, copyright notices and original README attribution. At Task 2.1 completion, no upstream files or components had been removed or modified; the Task 2.2 changes below are the first adaptation.

The imported subtree initially retained the upstream module path and internal package layout. Tasks 2.2–2.4 adapted delivery and lifecycle and removed legacy distribution. Task 3.0 now uses a single root module, `github.com/carlosbenavides23/CertPhish`, with the same Go 1.25.0 minimum and unchanged dependency versions.

### Current repository layout — Task 3.0

- `cmd/ctph`: existing development command, signals, version, configuration validation and current-position initialization.
- `internal/collector`: collector/session composition (package `collector`); subpackages `certificatetransparency`, `config`, `metrics` and `models` retain acquisition/parser, configuration, checkpoint/counter and intermediate-model responsibilities.
- `internal/event`: shared event contract and bounded delivery; it still imports only the standard library and has no collector-internal dependency.
- `config/config.sample.yaml`: unchanged operational example. Default `--config config.yaml`, `CERTSTREAM_` overrides and checkpoint paths retain their existing semantics; use an explicit configuration path.
- Root `go.mod`, `go.sum`, `LICENSE` and `.golangci.yml`; upstream attribution/adaptation notes and the unchanged historical changelog are in `docs/upstream/`.

`internal/detection` now contains the Task 3.2.2 normalizer and its owned candidate/evidence/diagnostic/coverage result types. `NewNormalizer().NormalizeEvent(ctx, event)` is synchronous and event-local; only `event.Event.Domains` admits candidates. It has no collector import, delivery integration, classification, cache or persistence. The result carries scoped event/observation references; shared certificate context remains in the caller's unchanged event. Result completeness means normalization completeness only. Invalid/limited inputs return explicit outcomes; cancellation/invariant failures return errors with incomplete results. Future integration must propagate these through delivery.

The command still uses its existing minimal consumer. Build from the repository root using `go build -mod=readonly -o /tmp/ctph ./cmd/ctph`. The command is the existing minimal-consumer development runner, not the final detection/storage CLI. This mechanical migration changes imports/package locations and command naming, not collection, queues, event fields, source recovery or shutdown policies. See [upstream adaptation notes](upstream/README.md). The Task 2.1 commands below intentionally retain historical paths.

### Task 2.1 validation

The local toolchain reported `go version go1.27.4-X:nodwarf5 linux/amd64`, satisfying upstream's `go 1.25.0` requirement. From `upstream/certstream-server-go/`, the following build succeeded with the original dependency files unchanged:

```sh
GOTOOLCHAIN=local GOCACHE=/tmp/certphish-task21/build-cache GOMODCACHE=/tmp/certphish-task21/module-cache go build -mod=readonly -o /tmp/certphish-task21/certstream ./cmd/certstream-server-go
```

The initial network-restricted build could not download dependencies; the successful retry ran outside that sandbox as the same user, with dependencies and build artifacts confined to `/tmp`. The resulting binary reports `certstream-server-go v1.10.1`; its Go build information identifies the original module and pinned dependencies. No toolchain installation, dependency update, `go mod tidy`, or test-suite run was needed.

A brief smoke run used the existing `/tmp/certphish-runtime-baseline/config.yaml` unchanged (SHA-256 `3cb9a107b88fd67271f32b2758c8e093a0e426f365e1b510d0dbc9b1385d145a`): HTTP/WebSocket/metrics bound to `127.0.0.1:18080`, no brokers, recovery disabled, original buffers. Under UID 1000, `/metrics` returned HTTP 200 and a lightweight `/domains-only` consumer received three `dns_entries` messages with list payloads. The approximately two-second run then closed the consumer, sent SIGTERM, and reaped the server with exit code 0, without forced termination; the server PID was absent afterward. Temporary logs and binaries remain outside the repository. No certificate capture was saved.

This is source/build/smoke validation only. It does not repeat the baseline benchmarks or establish full protocol coverage, reliable burst delivery, checkpoint recovery or queue draining. The earlier nonzero shutdown observation remains unresolved; this single zero exit does not demonstrate a fix. This historical validation preceded the Task 2.2 structured handoff described below.

## Current lifecycle and recovery — Task 2.4.2

Status: implemented and selectively validated offline. `internal/collector.Collector` owns a single-use source session, delivery, periodic checkpoint writer, stop notification and terminal result. `Stop`/`Close` request an idempotent graceful stop; parent context cancellation is a stop request rather than immediate cancellation of delivery. `Done` closes when owned acquisition, handoff, delivery and persistence have actually completed. `Start` may return an incomplete error before `Done` if external work cannot finish. `ConsumerError` retains a callback's original error, including a late or cancellation-shaped error. Process-global ownership excludes another collector or current-position initializer until outstanding work releases it, including after a timed-out return.

### Shutdown and ownership

The shared acquisition channel remains 5000 entries; internal delivery remains 1000 waiting events plus one callback. The source and consumer have separate cancellation scopes. The watcher owns discovery in its source loop, rather than an unjoined refresh goroutine. Admission is fenced on stop, worker cancellation is initialized before publication, and the discovery loop leaves before the worker wait/channel close. Zero active workers leave discovery alive with degraded snapshots; the normal refresh interval stays one hour. Worker retry intervals remain five seconds but are context-selectable. Discovery requests inherit source context, and owned HTTP transports close idle connections on completion.

Ordinary stop cancels discovery/acquisition, joins producers while the handler/consumer continue, closes and drains acquisition, seals delivery, drains accepted callbacks, joins the stopped periodic saver, writes the final stable source snapshot if recovery is enabled, and finishes resources/reporting. `Delivery.Seal` synchronizes with concurrent `Submit`; it never closes a data channel under producers. Saturation remains nonblocking during handoff/drain, with no automatic consumer retries.

One budget starts with the first stop request: 25 seconds for cooperative settlement/drain, then up to five seconds for abort/accounting/finalization, with a 30-second overall limit. No phase restarts the budget or waits artificially. At cooperative expiry, known pending acquisition/internal work is abandoned and counted; a running callback remains uncertain until it returns. The collector does not present an arbitrary unstable source snapshot as final, and skips a not-yet-started final save after abort. An already-started stable file operation cannot be canceled by Go context. A blocked callback or file operation can survive the library return; the global-state guard is retained until actual finalization.

The executable supervises the whole command, including initialization, utilities and diagnostics, independently of the worker/reporting goroutines. SIGINT/SIGTERM requests stop; a second signal forces exit 1. Its independent deadline can force exit 1 even if callback, file I/O, stderr or library cleanup does not return. Forced diagnostics are best effort; successful output and goroutine completion are not guaranteed by a forced exit. Graceful completion with successful required persistence returns 0; consumer, critical persistence, reporting and incomplete-shutdown errors return nonzero without suppressing real errors merely because the parent context was canceled.

### Source recovery and persistence

Checkpoints remain a JSON object mapping normalized log keys to uint64 positions, with the same numeric inclusive restart interpretation. Runtime positions mean last source handoff handled; create-index positions mean a current tail boundary. No increment/migration converts this mixed legacy representation into acknowledgements. Boundary duplicates remain possible; parser rejection gaps and intentional saturation do not imply delivery completeness.

An ordered barrier in the existing acquisition channel settles a worker generation's earlier handoffs before it reloads the source index or is removed for replacement. This prevents old buffered handoffs from racing a new generation's resume read. It is an acknowledgement of handler bookkeeping only, never consumer completion; no highest-delivered-index frontier or new per-consumer acknowledgement system is introduced. Existing per-log scanner/fetch concurrency is unchanged. The initial unknown-log start queries current STH/checkpoint; internal restarts reuse valid in-memory progress instead of repeatedly tailing the latest size. A saved position greater than current size marks the log degraded and is not silently reset.

Explicit recovery validates the entire existing file before acquisition. Missing, unreadable, empty, malformed, non-object/null, incompatible values and conflicting normalized keys return errors without creating/overwriting that file. Absent keys differ from valid zero. New logs absent from a valid map (including `{}`) explicitly tail current positions and log that earlier history was not requested. A supplied known zero is still a valid recovery position and can request substantial history. Retired log positions remain stored until the logs are selected again. Keys preserve scheme-independent identity and normalize trailing slashes consistently; ambiguous aliases/duplicate keys are rejected. This format does not cryptographically identify a log or distinguish every future schema that happens to be a valid string-to-uint map.

Current-position initialization is context-aware and uses a private complete result map; any selected-log query failure/cancellation prevents publication of partial zeros. Refreshing an existing output retains valid retired/unselected positions and rejects an invalid existing file rather than replacing it. Checkpoint writes across process-local callers are serialized. The periodic writer is canceled and joined before the stable final save. Writes use a unique same-directory temporary file (new mode 0600), check full write/sync/close, rename, then directory sync on supported platforms, and attempt temporary cleanup. A `ReplacementError` distinguishes failures before rename from `Installed=true` failures after replacement (for example directory sync): the latter cannot promise the previous file remains installed. Windows skips directory fsync because there is no portable equivalent through this implementation; filesystem/platform behavior limits atomicity/durability. No universal crash-durability guarantee is made.

The checkpoint path must be exclusively owned across processes. The application enforces only process-local global-state ownership; it does not implement an OS/distributed cross-process lock. Do not run separate processes against one checkpoint path or run create-index against a live writer.

### Accounting and verification

Delivery counters now partition **accepted events**: Delivered, Canceled, ConsumerErrors and Expired, with Queued and Uncertain gauges for pending/in-flight work. After complete settlement, Accepted equals the sum of those terminal outcomes. Saturated and RejectedTerminal count rejected submission attempts separately; the latter includes post-seal/post-termination rejection and never recounts accepted abandonment. A callback returning an error is a ConsumerErrors outcome even when its error resembles cancellation; original errors remain available. If it still runs, Uncertain is not a declaration of definite loss. Late completion may change the live snapshot, not retroactively establish that a previously incomplete process stop was clean.

Snapshots/reports also expose processed CT entries, parser rejection counts, known acquisition abandonment on abort, worker count and degraded availability. Parser aggregation covers errors returned through CertPhish callbacks; malformed entries rejected inside the CT dependency before callbacks are not invented as exact counts. Duplicate CertPhish per-rejection parser logs were removed without changing return/acceptance behavior. Upstream dependency diagnostics can still report its own protocol/parser failures. Snapshots are copied diagnostics, not a transaction across all counters. No count of all unfetched/raw CT losses is claimed.

Linux compilation and a Windows cross-build succeeded with Go 1.27.4; Windows runtime shutdown/durability was not tested. Validation includes race checks on the affected event/state/worker/composition/command packages; deterministic discovery/cancel, generation-barrier, saturation/drain, cooperative/noncooperative callback, file-fault, stable-final-save and concurrent-write fixtures; valid/invalid/missing/zero/conflicting checkpoint cases; no-partial index initialization; existing protocol/kind/chain tests; and POSIX subprocess signal/forced-exit fixtures. Short test-only durations exercise the same deadline logic; production constants are checked as 25/30 seconds, without an extensive live 30-second CT experiment. No live CT capture, benchmark, dependency update or new module accompanies this work. Full log coverage, long-duration stability, lossless delivery and universal durability remain unqualified. Task 2.5 later demonstrated bounded recovery for an active traditional log; see the roadmap for the consolidated limitations.

## Headless foundation — Task 2.3.2 (historical lifecycle)

Historical Task 2.3.2 status; lifecycle limitations below are superseded by Task 2.4.2 above. The retained `cmd/certstream-server-go` executable composes the local collector through `internal/certstream.NewCollector`, with a minimal development consumer that accepts structured events without detection, retention, persistence or individual event output. No inbound HTTP/WebSocket server, Kafka/NSQ client, byte dispatcher, CertProcessor/BaseClient, web example cache, certpicker, Prometheus/VictoriaMetrics exporter or legacy deployment assets remain. The outbound CT HTTP clients and protocol/checkpoint JSON remain necessary.

`Collector` owns the session context/cancellation, consumer, delivery statistics and terminal result. Initialization requires a non-nil consumer and live context. The watcher independently rejects a nil, zero, canceled or failed delivery session; `event.Delivery.Active` performs this validation. The application is single-use and still uses upstream global config/collection state, so only one collector should run per process. No extra module, framework, event bus or final CLI is introduced.

The acquisition channel remains **5,000 entries**, the internal delivery queue remains **1,000 waiting events** plus one callback, and the traditional per-log scanner buffer defaults to **1,000**. The handler submits metadata and advances source counts/indexes even if internal admission is rejected. Source progress is not a consumer acknowledgement. Removing the blocking dispatcher send changes handoff timing; no throughput or resource improvement has been measured.

The implementation combines handoff/composition changes, exporter detachment and wire-helper removal as one coherent dependency unit: the handler imported web/broadcast and `LogMetrics.Init` called the exporter. Utility and broker removal were compiled first; the combined headless unit was compiled after removing those incoming references. Parser logic, DER/hash/extension/chain construction, acceptance/rejection behavior and protocol/retry algorithms are unchanged. A focused race test exposed an inherited write to worker.ctURL concurrent with discovery reads; the same URL normalization now happens before publishing/launching the worker, without changing its protocol or retry settings. Intermediate models retain parser/bookkeeping data; only the external JSON methods/caches and DomainsEntry were removed.

`metrics.LogMetrics` retains synchronized counts/indexes, live worker-restart state, normalized keys and existing JSON checkpoint load/save functions. Exporter registration was removed from `Init`; processed-counter readers now use atomic loads to match callback writes. `LogMetrics.Snapshot` returns copied per-log maps and process-counter values; `Collector.Snapshot` adds internal delivery statistics. Snapshots are diagnostic and are not an atomic transaction across CT/delivery counters. The runner prints aggregate reports to stderr every ten seconds and after completion, separately labeling CT regular/precertificate/total entries, accepted/delivered events, saturation rejections, cancellation losses and consumer-error losses. Terminal errors are reported and returned. No per-event or per-discard reporting was added.

On stop, context cancellation abandons internal waiting events under the existing delivery policy. Composition waits for the watcher and delivery callback to finish, and the watcher joins its acquisition handler after workers close its channel so the removed dispatcher cannot leave a new orphaned handoff. This limited ownership cleanup is required by decoupling; it is not the complete shutdown coordination reserved for Task 2.4. The callback must cooperate with cancellation. Discovery requests still have their own 30-second background timeout; worker retry sleeps and existing background saver/refresh coordination remain as upstream. Final queue drain, all-goroutine joining, final-checkpoint ordering, corruption handling, safe unknown-log recovery, durable acknowledgements and crash durability remain unresolved. Parent cancellation can stop intake before the legacy Stop save; no checkpoint consistency guarantee is inferred from that save.

Cobra and Viper remain. Only acquisition/discovery/exclusion, CT buffer and recovery settings remain; retired webserver/prometheus/stream_processing sections and websocket/dispatcher/broadcastmanager buffer settings are explicitly rejected, including their known environment prefixes. Unrelated unknown keys retain prior permissive behavior. Current-position `create-index` remains available. See [Operations](OPERATIONS.md#development-collector) for commands, configuration and limitations.

Dependency reconciliation removed five direct requirements (VictoriaMetrics, chi, Gorilla, kafka-go, go-nsq) and six indirect requirements (snappy, klauspost/compress, lz4, valyala histogram/fastrand, x/net). No retained version or Go 1.25.0 requirement changed. CT Go, Trillian backoff, x/crypto, Cobra/Viper and their required transitive modules remain, including gRPC/protobuf for CT/Trillian and mousetrap for Cobra's platform support. Removed modules can still have checksums retained by the upstream dependency/test graph; this does not mean their runtime distribution implementations remain.

Validation: coherent-unit builds; focused offline config, composition, discovery/Static CT, parser/contract, delivery and checkpoint tests; focused race checks on delivery/state/composition/reporting; and offline Linux test/Windows target import graph inspection (not a Windows runtime test). Fixtures cover all four protocol/kind combinations, missing and empty fields, invalid versus valid chain acceptance, source-index progression under saturation, old-format checkpoint round trip and current STH/tiled checkpoint initialization. Fixtures are local test servers, not application listeners. No real CT capture, benchmark or performance claim accompanies this change. Task 2.4 has not started.

## Internal structured delivery — Task 2.2

The ownership/accounting paragraphs in this historical section describe Task 2.2; current drain and counter semantics are above, while the Event field contract remains unchanged. At Task 2.2 completion, delivery was an opt-in Go integration, not enabled by the original server command. Task 2.3.2 now makes it the only delivery path as described above. The collector-independent contract and bounded delivery session now live in `internal/event/` (originally `upstream/certstream-server-go/event/`) and import only the standard library. `NewWatcherWithDelivery` accepts a caller-owned session. The legacy distribution references in this Task 2.2 history were removed by Task 2.3.2. No detector, storage, new CLI, protocol change, or dependency change is included.

### Event contract

The parser retains metadata from the certificate it already parsed in `models.Data.InternalEvent` (`json:"-"`). It performs no second certificate parse or hash calculation. `certHandlerWithDelivery` offers that event to the internal session before forwarding the original entry to the existing JSON dispatcher. WebSocket, Kafka, NSQ and JSON generation remain available; this task does not remove their overhead. The handler now terminates on input-channel closure instead of repeatedly processing zero values. Collection, retry, checkpoint and worker callback behavior is otherwise unchanged.

| Field | Meaning and absence semantics |
|---|---|
| `Domains` | Original collector candidates: DNS SANs plus a non-CA CN if distinct. These are unnormalized candidates, not verified DNS identities. |
| `CommonName` | Pointer preserves absent CN versus an explicitly empty CN, using parsed subject attribute presence. |
| `DNSNames` | DNS SANs only; nil means no SAN extension, non-nil empty means an extension with no DNS names. Other SAN types are outside this contract. |
| `Identity` | Optional SHA-256 already calculated by upstream, with scope `certificate_der` or `submitted_precertificate_der`. Scopes are not interchangeable. Static CT precertificates have no submitted DER in the upstream conversion, so their identity is nil rather than a hash of empty bytes. No cross-protocol identity equivalence is promised. |
| `Issuer` | Parsed issuer distinguished-name string; nil for an absent issuer name. No chain, DER, signature algorithm, or serial number is copied into the contract. |
| `NotBefore`, `NotAfter` | Parsed validity times, represented by pointers; epoch zero is valid and never used as an absence sentinel. |
| `Source`, `Index`, `Kind` | CT URL and protocol (`rfc6962` or `tiled`), valid zero-based entry index, and `certificate` or `precertificate`. The source/index pair identifies an observation, not necessarily a unique certificate. |
| `OriginTime`, `ObservedTime` | CT leaf timestamp and local parser observation, respectively. The former uses the raw timestamp without floating-point conversion. Neither means domain registration or first global appearance. Nil is available for unknown times in the contract; successfully parsed current CT events provide both. |

### Ownership and delivery policy

The session copies every mutable pointer and slice before accepting an event. Producers must not mutate input during `Submit`; after it returns, the consumer owns its independent copy and may mutate or retain it. Strings and value structs are copied by value. No upstream types cross the consumer boundary. One consumer callback runs sequentially in a dedicated goroutine, independently of the CT workers and legacy clients.

The initial waiting capacity is **1,000 events**, supplied using `event.DefaultCapacity`; the constructor also accepts a positive explicit capacity. This matches the existing per-log scanner item limit as a conservative initial count, not a measured optimum or a global byte budget. One additional event may be in the consumer callback. Variable-length names mean an event count does not impose a strict byte ceiling. The consumer's own retention remains its responsibility.

`Submit` does not wait for consumer progress. It uses a short mutex-protected admission/copy operation and rejects a full queue with `ErrSaturated`. Each rejection increments `Stats().Saturated` exactly once, including concurrent submissions. Owners poll the aggregate counters; no per-event discard logs or automatic retries are generated. This prevents slow consumer execution from blocking CT acquisition through the new queue, but does not qualify throughput or prevent stalls in the retained legacy dispatcher.

`Accepted` counts admissions and `Delivered` counts callbacks returning nil. `Canceled` and `ConsumerErrors` separately count abandoned queued/in-flight events and submissions rejected for the corresponding terminal reason. They exclude saturation. A failed callback has uncertain application side effects and is never retried. On consumer error the session terminates, retains that error, rejects later submissions and accounts for queued events as consumer-error losses; collection and legacy distribution continue. A context cancellation similarly abandons queued events with cancellation accounting. Terminal classification remains fixed once the session stops.

The caller owns the session context and must cancel it, wait for `Done()`, inspect `Err()`, and observe `Stats()`. `Err()` is final after `Done()` closes. Cancellation is cooperative: a callback that ignores context can delay completion indefinitely. A callback that returns nil is counted as delivered even if cancellation occurred while it ran. Callback panics are programming errors and are not recovered. This task provides no complete-delivery, graceful-drain, durable acknowledgement, checkpoint-safety or exactly-once guarantee. Existing checkpoints describe source handoff progress (formerly legacy forwarding), not internal consumer acceptance. The policy is isolated in `event.Delivery` so it can be revised without changing CT protocols.

### Selective validation

Offline tests use generated certificates and precertificate TBS data through the existing parser and Static CT conversion. They cover traditional/Static CT certificate and precertificate metadata, missing names, epoch/index zero, identity availability, JSON exclusion, and actual handler delivery alongside legacy forwarding. Delivery tests cover independent mutable copies, concurrent overflow accounting, cancellation, terminal consumer errors and queued-event accounting. The focused command `go test -mod=readonly -race ./event ./internal/certificatetransparency -run 'TestDelivery|TestInternalEvent' -count=1` passed from the upstream module using the available Go 1.27.4 toolchain and temporary caches. An additional test initially used the standard ASN.1 OID type instead of the existing CT dependency's type; correcting that test import resolved its compile failure. `git diff --check` also passed. No live CT run or benchmark was performed for these deterministic boundaries. These checks do not qualify malformed-input coverage, full CT log coverage or long-duration behavior.

## Upstream source baseline

Historical source-review status (December 3, 2026): the review below used a temporary upstream checkout before incorporation. Runtime observations and the subsequent Task 2.1 source/build validation are recorded separately above and below. Proposed adapter and detector behavior remains unimplemented.

### Recommended revision and license

Use **v1.10.1**, commit **`6ae7d175ed0d4c95e58258fc7c735160dc35e7c2`**, as the recommended baseline. GitHub lists it as the latest stable release (September 13, 2026), and the tag resolves to that commit. It includes the v1.10.0 Static CT partial-tile/refetch fixes and worker-index reload fix, plus the duplicate-client registration fix. A stable release is an appropriate starting point, not evidence of operational reliability. Sources: [release][release], [changelog][changelog], [version and configuration][configuration].

The [MIT license][license] permits reuse and modification, provided the copyright notice (`Copyright (c) 2022 d-Rickyy-b`) and permission notice remain in copies or substantial portions. Preserve the full upstream license and attribution when adaptation is authorized. The pinned [go.mod][dependencies] declares Go 1.25.0 and exact dependency versions; this review does not establish compatibility with CertPhish's future toolchain or complete the third-party license inventory needed before redistribution.

### Verified collection and distribution flow

1. **Discovery.** `getAllLogs` downloads Google's default log list with a 30-second timeout, parses it through `loglist3`, merges configured classic/tiled logs, and applies operator/URL exclusions. `Watcher.updateLogs` skips retired logs, starts new workers keyed by normalized URL, and optionally stops workers absent from the current list. Refresh runs hourly. `drop_old_logs` governs this reconciliation in the implementation; it is not the historical-start policy, despite the misleading comment in `General`. Sources: [ct-loglist.go][loglist], [ct-watcher.go, lines 95–228][discovery], [general.go][general].
2. **Parallel collection.** One worker goroutine per log selects traditional or tiled processing. Traditional CT uses Google's `client`/`scanner` with continuous scanning, batches of 256, one parallel fetcher and one parsing worker per log, and both certificate and precertificate callbacks. This bounds per-log concurrency, not the total number of logs. Sources: [worker lifecycle and scanner setup][workers].
3. **Static CT.** `StaticCTClient` reads `/checkpoint`, uses its size to fetch binary `/tile/data/<path>` tiles of 256 leaves, and converts them into `ct.RawLogEntry` for the same callbacks. It skips entries below its next index and increments that index after each callback. Partial tiles are deferred until full or until the one-minute deferral expires. Polling uses jittered backoff of 2–15 seconds, factor 1.3, reset after full-tile progress. Full-tile/checkpoint errors propagate to worker restart; partial-tile errors are logged and reconsidered on later polls. Sources: [ct-tiled.go][tiled].
4. **Parsing.** Callbacks use `ParseCertstreamEntry` to build `models.Entry`: log identity/type/index, CT and observation timestamps, certificate/precertificate type, SAN names plus non-CA CN, validity, issuer/subject, hashes, DER and chain information where available. Conversion or chain-parsing failures discard that event with a log message. Static conversion does not populate the certificate chain; equivalent field completeness across protocols must not be assumed. Sources: [callbacks and handler][handoff], [ct-parser.go][parser], [models][models], [tile conversion, lines 191–233][tileconversion].
5. **Handoff and distribution.** A shared channel holds 5,000 structured entries. A single `certHandler` forwards entries to `Dispatcher.MessageQueue`, updates per-log metrics/index, and retains every thousandth event for the web example. The dispatcher serializes every event into full, lite and domains-only JSON and calls registered clients sequentially under a read lock. WebSocket, Kafka and NSQ are downstream consumers, not CT acquisition mechanisms. Sources: [watcher constructors][watcher], [handler][handoff], [dispatcher][dispatcher], [server composition][composition].

### Buffers, indices, recovery and retry limits

- Validated defaults are 1,000 scanner entries per traditional log, 10,000 dispatcher entries and 300 messages per client. The shared watcher channel is hardcoded to 5,000; `NewWatcherWithChannel` accepts a supplied channel. The deprecated `broadcastmanager` setting overrides the dispatcher size when nonzero. These are item counts, not a process-wide byte budget. Static tiles and log lists use `io.ReadAll` without an explicit response-size cap. Sources: [general.go][general], [configuration defaults][configuration], [watcher][watcher], [tile fetch][tilefetch], [log-list fetch][loglist].
- The pinned Google scanner dependency uses inclusive `StartIndex`, fetches the remainder of short responses, and retries failed ranges until cancellation. Continuous STH polling uses jittered 1–30 second exponential backoff (factor 2), waits up to 45 seconds for batch-sized growth, then accepts smaller growth. Initial scanner preparation can return an STH error to the outer worker. Sources: [dependency fetcher, v1.3.3][fetcher], [dependency scanner][scanner].
- The outer worker reloads its index from `metrics.Metrics` before restart and sleeps five seconds for general errors. Client-creation failures, initial STH/checkpoint failures and errors containing `no such host` terminate that worker; an hourly discovery pass can recreate it while other workers keep the watcher alive. Discovery failure only logs and returns. There is no universal immediate retry or `Retry-After` handling in the wrapper. Sources: [worker restart][workers], [discovery][discovery].
- Recovery is disabled by default: workers start from the latest STH/checkpoint, including on outer restart, potentially skipping intervening events. With recovery enabled, the normalized log URL selects the stored index; absent entries resolve to zero and can trigger historical catch-up. The index file is loaded at start, saved every 30 seconds, and saved by `Stop` before cancellation. Writes use a sibling temporary file, file sync/close, then rename. Empty, invalid or unreadable index files can panic; a missing file is created. Sources: [watcher start/stop][watcher], [worker modes][workers], [logmetrics.go][logmetrics], [configuration][configuration].
- Persisted indices represent the last event forwarded to the dispatcher, not the next unread entry or a consumer acknowledgement. Restarting at that inclusive position can replay events. Queued/unconsumed events may already be checkpointed; `BaseClient.Write` drops on a full client buffer. Thus source recovery is not an end-to-end durability or exactly-once guarantee. The Static CT in-memory index advances even if a parsing callback rejects an entry. Sources: [handler][handoff], [index update and persistence][logmetrics], [client overflow][baseclient], [Static CT progression][tiled].

### Integration seam and proposed strategy

`CertProcessor` exposes `Write([]byte)`, `Close`, `Name`, `SubType` and `SkippedCerts`. A custom implementation could receive JSON in the same process without a WebSocket connection, but **it cannot consume structured entries without serialization**. `Write` has no error, acknowledgement or context contract; blocking it stalls other dispatcher clients, and inheriting `BaseClient` inherits its overflow drops. The configured processor factory only recognizes Kafka and NSQ. Sources: [CertProcessor][processor], [dispatcher][dispatcher], [BaseClient][baseclient], [factory][composition].

**Proposal, not an approved new public contract:** after the unmodified runtime baseline, keep the watcher, protocol workers, parser and recovery machinery in an isolated adapted upstream subtree. Make the smallest handoff change at `certHandler`, after `models.Entry` parsing and before dispatcher JSON serialization, to feed a bounded in-memory adapter. Keep upstream types inside that boundary and translate into a small CertPhish-owned event model before the future detector. Preserve source URL/type, index, timestamps and certificate/precertificate context. This isolates replacement of the collector without requiring plugins, brokers or an inbound server.

`NewWatcherWithChannel` alone is not a complete injection API: `Start` still launches `certHandler`, so an additional receiver would compete for events rather than subscribe to them. Also, relevant packages are under Go `internal/`; they cannot simply be imported from an unrelated CertPhish module. An isolated source adaptation is simpler than fighting that restriction or maintaining a second JSON path. The source review did not introduce an interface signature or source copy; Task 2.1 subsequently incorporated the unchanged subtree described above. Sources: [watcher constructors/start][watcher], [handler][handoff], [module path][dependencies].

### Component and dependency disposition

The following classifications record historical source-review recommendations, superseded by the current Task 2.3.2 implementation above. Disable optional runtime consumers first; remove their source/dependencies only after checking the affected boundary.

| Disposition | Components / dependencies | Source-based reason |
|---|---|---|
| Preserve | Discovery, classic and tiled workers, shared parser; `github.com/google/certificate-transparency-go v1.3.3` | Provides log-list/client/scanner/X.509 functionality and shared entry types: [discovery][discovery], [workers][workers], [parser][parser]. |
| Preserve | Static CT tile decoder/polling; `golang.org/x/crypto v0.49.0`; `github.com/google/trillian v1.7.3` | `cryptobyte` parses tiles and Trillian supplies polling backoff; neither is only a web/broker dependency: [tiled][tiled]. |
| Preserve, then decouple carefully | `metrics.LogMetrics`, index persistence, locking, channel bounds, cancellation and worker restart | Collection/recovery directly depend on them: [watcher][watcher], [logmetrics][logmetrics]. Do not delete the metrics package wholesale. |
| Adapt | `certHandler`, entry model boundary and server orchestration | Handler imports web example storage and global dispatcher; `NewCertstreamServer` always creates the WebSocket server and `Start` requires one: [handoff][handoff], [composition][composition], [models][models]. |
| Remove from adapted runtime | WebSocket clients/server, incoming TLS/proxy/IP handling, web examples; `chi/v5`, `gorilla/websocket` | Serve downstream inbound clients only; first sever handler/orchestration imports: [web server][webserver], [WebSocket client][websocket], [handoff][handoff]. Outgoing HTTPS to CT logs remains essential. |
| Remove from adapted runtime | Kafka/NSQ producers, their reconnection/batching/compression; `segmentio/kafka-go`, `nsqio/go-nsq`; `internal/backoff` | Optional distribution paths: [Kafka][kafka], [NSQ][nsq]. The local backoff helper suppresses Kafka error logs; it is distinct from Trillian's CT retry/polling support: [local backoff][localbackoff]. |
| Remove or adapt after decoupling | Dispatcher and full/lite/domains JSON generation/cache | Only needed for upstream distribution; structured handoff bypasses them: [dispatcher][dispatcher], [models][models]. Retain needed certificate fields, not the wire-format machinery. |
| Optional exporter; retain counters/index state | `VictoriaMetrics/metrics v1.43.1`, Prometheus HTTP exposure | HTTP exposure can be disabled, but metric objects still initialize and `LogMetrics.Init` registers gauges: [exporter][exporter], [logmetrics][logmetrics], [composition][composition]. Removing the dependency needs explicit decoupling. |
| Adapt, dependency choice pending | Upstream CLI, YAML configuration/global `AppConfig`; `cobra`, `viper` | Needed to bootstrap upstream; collector reads global configuration. Replace only the irrelevant server settings/composition, preserving collection/recovery options: [CLI root][cliroot], [configuration][configuration], [general][general]. No CLI/config library choice is made here. |
| Exclude from adapted runtime | `cmd/certpicker`, Docker packaging and upstream deployment assets | Separate utility/distribution entry points, not imports of the watcher; [certpicker][certpicker], [server entry point][cliroot]. Preserve required notices in any later source reuse. |

[go.mod][dependencies] also pins indirect dependencies (including compression, configuration, networking and protobuf/gRPC packages). Removal of a direct consumer does not prove that all its transitive dependencies disappear: the CT libraries may share them. Exact pruning and third-party notices require a later import/module-graph check after the authorized adaptation, without opportunistic version upgrades.

### Risks and pending decisions

Verified source limitations requiring later validation, rather than speculative fixes now:

- **Delivery and restart semantics:** decide inclusive replay/deduplication policy, initial catch-up versus tailing for unknown logs, overload behavior and the point at which a checkpoint is safe relative to adapter acceptance. Keep existing recovery until a separately justified change is approved; do not promise lossless detection from the current index mechanism.
- **Shutdown:** `Stop` saves before cancelling; signal handling calls `os.Exit(0)` immediately after `Stop`. It does not wait for consumer/dispatcher drain. The original `certHandler` received without checking closure; Task 2.2 fixed closure handling and Task 2.3.2 joins the acquisition handler, while delivery drain remains deferred. Assess these paths with bounded tests in the later stage before claiming graceful drain: [watcher][watcher], [handler][handoff], [signal handler][composition].
- **Failure recovery:** initial discovery with zero workers can let `Start` finish before an hourly retry; initial per-log STH/checkpoint/DNS failures do not get the general five-second restart. Confirm the required recovery behavior before changing it: [watcher][watcher], [workers][workers].
- **Static CT fidelity and trust:** conversion omits chain data and builds precertificates differently from traditional raw entries; verify precertificate parsing, hashes/DER and field parity on bounded fixtures. Checkpoint parsing extracts origin/size/hash without verifying its signature or Merkle consistency; do not characterize this as authenticated CT verification: [tile conversion][tileconversion], [checkpoint parsing][checkpoint], [parser][parser].
- **Resources and performance:** queue capacities do not guarantee bounded total bytes; response reads and total log count also matter. Throughput, lag (including deliberate partial-tile delay), memory, network traffic and proposed JSON savings remain unmeasured. No tuning is justified yet.
- **Integration maintenance:** retain the Task 2.1 source-subtree layout for the initial integration; choose the final handoff/lifecycle contract during subsequent adaptation approval. Record the pin, preserve license/attribution and keep a minimal upstream diff. Go/toolchain compatibility, removable transitive dependencies and redistribution notices remain pending.

### Initial runtime observation

Task 1.2 ran the original v1.10.1 release binary for a 65-second startup and a 601-second measurement window. Collection and event delivery continued, but the single full-stream consumer experienced substantial buffer drops and some CT logs failed or restarted. This is an initial operational reference, not a qualified lossless or fully healthy baseline; it does not justify tuning or a collector rewrite.

Observed field availability differed by protocol: tiled events lacked chains, and tiled precertificates lacked DER, while traditional events in the received subset included both. Presence does not prove semantic/hash parity. SIGTERM stopped the process but returned code 1 with `http: Server closed`, consistent with the unconditional `log.Fatal` on server errors in the pinned web server. Future adaptation must explicitly handle optional fields, consumer acceptance/backpressure and shutdown/drain semantics. Recovery and long-duration reliability remain unvalidated. Detailed configuration, aggregate evidence and reproduction steps are kept in the ignored internal experiment report. These runtime observations preceded the collector adaptations in Tasks 2.2–2.3.2.

### Bottleneck identification

Task 1.3 isolated the observed WebSocket bottleneck: a raw full-stream Python consumer saturated one core and triggered client-buffer drops even without JSON decoding or statistics, whereas domains-only kept pace with no measured drops in its short window. A selective profile identified pure-Python UTF-8 validation in the installed `websocket-client` receive path as the dominant profiled hotspot. Large payloads and byte-wise validation are the probable main contributors in this environment; exact unprofiled costs and behavior with other clients remain unmeasured. This does not establish a CT acquisition bottleneck or an adaptation speedup.

Sequential live windows had different CT activity and payload sizes, so their event rates are not controlled speed comparisons. Preserve the distinction between acquisition, serialization, delivery and consumer work when evaluating adaptation. The dispatcher generates all JSON variants even without clients (verified source behavior); its individual CPU cost was not profiled. Detailed normalized results and the diagnostic profile are retained in the ignored internal experiment report. No buffers, upstream source or validation settings were changed.

## Processing and performance

The initial filter uses local event data; only relevant candidates proceed to external queries. Deduplication must not conceal new evidence (for example, another SAN or a new observation). Eliminating intermediate WebSocket/JSON may reduce processing and dependencies but does not guarantee lower CT network traffic; measure it. Limits, queues, and batch sizes depend on an actual baseline rather than earlier estimates.

<!-- Source links are pinned to the reviewed upstream revision. -->
[release]: https://github.com/d-Rickyy-b/certstream-server-go/releases/tag/v1.10.1
[changelog]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/CHANGELOG.md
[license]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/LICENSE
[dependencies]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/go.mod
[configuration]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/config/config.go
[loglist]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/certificatetransparency/ct-loglist.go
[general]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/config/general.go
[discovery]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/certificatetransparency/ct-watcher.go#L95-L228
[workers]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/certificatetransparency/ct-watcher.go#L350-L505
[watcher]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/certificatetransparency/ct-watcher.go#L31-L335
[handoff]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/certificatetransparency/ct-watcher.go#L507-L570
[tiled]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/certificatetransparency/ct-tiled.go#L235-L441
[tileconversion]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/certificatetransparency/ct-tiled.go#L191-L233
[tilefetch]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/certificatetransparency/ct-tiled.go#L407-L441
[checkpoint]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/certificatetransparency/ct-tiled.go#L443-L489
[parser]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/certificatetransparency/ct-parser.go
[models]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/models/certstream.go
[dispatcher]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/broadcast/dispatcher.go
[composition]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/certstream/certstream.go
[logmetrics]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/metrics/logmetrics.go
[baseclient]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/broadcast/baseclient.go
[processor]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/broadcast/certprocessor.go
[webserver]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/web/server.go
[websocket]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/broadcast/websocketclient.go
[kafka]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/broadcast/kafkaclient.go
[nsq]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/broadcast/nsqclient.go
[localbackoff]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/backoff/backoff.go
[exporter]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/internal/metrics/prometheus.go
[cliroot]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/cmd/certstream-server-go/root.go
[certpicker]: https://github.com/d-Rickyy-b/certstream-server-go/blob/6ae7d175ed0d4c95e58258fc7c735160dc35e7c2/cmd/certpicker/main.go
[fetcher]: https://github.com/google/certificate-transparency-go/blob/v1.3.3/scanner/fetcher.go#L109-L301
[scanner]: https://github.com/google/certificate-transparency-go/blob/v1.3.3/scanner/scanner.go
