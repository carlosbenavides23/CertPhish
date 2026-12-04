# Development roadmap

Current status: Stage 1 (Upstream baseline and research) is complete for its research and adaptation-planning objectives. Source review, bounded runtime observation, bottleneck comparison, and the proposed integration boundary are documented. The baseline is not a reliability qualification: bursty-load delivery, checkpoint recovery, graceful drain, full CT coverage, and long-duration stability remain open. Stage 2 has completed Task 2.1 source integration and its build/smoke validations; Task 2.2 internal event delivery is implemented and selectively validated; Tasks 2.3.1 dependency analysis and 2.3.2 headless component removal are complete; Task 2.4 has not started. The following stages are a proposed work sequence, not dates or delivery promises.

## Stages

1. **Upstream baseline — complete (research and adaptation planning).** Pin version/commit, review code, configuration, processing interfaces and licenses; run the original collector; identify essential and optional components; and document an evidence-based integration proposal. Reliability qualifications listed below remain pending.
2. **Adapted collector.** Integrate an internal event consumer with a custom model; selectively disable and remove unnecessary components. Retain traditional and Static CT support, retries, and index management. Verify that no relevant regressions occur relative to the baseline.
3. **Detection core.** Normalize, deduplicate, implement initial hybrid rules, and assign explainable priorities. Separate inexpensive filtering from enrichment. Use validated configuration; calibrate values with samples.
4. **Persistence and CLI.** SQLite, states, evidence, 30-day retention, manual control, structured queries and exports. Handle shutdown and checkpoints; verify low priority is not persisted in normal operation.
5. **Experimentation.** Isolated JSONL replay, metrics, and configuration comparison. Incorporate selective tests and evidence-driven adjustments rather than speculative optimizations.
6. **Distribution.** Reproducible builds, Linux binary, installation documentation, backup/restoration, versioned releases, and checksums. Verify reinstallation in a different environment without dependence on Fedora.

Stages may overlap if simpler; they do not require ceremonies, microservices, or a separate project per module.

## Upstream baseline progress

- [x] Source review: recommend stable `v1.10.1`, commit `6ae7d175ed0d4c95e58258fc7c735160dc35e7c2`; review MIT licensing, traditional and Static CT, concurrency, buffers, indexes, recovery, retries and dependencies. Findings and pinned source references are in [Architecture](ARCHITECTURE.md#upstream-source-baseline).
- [x] Integration seam review: `CertProcessor` receives serialized JSON. Record the proposed structured handoff at `certHandler`; this is adaptation planning, not an implemented contract.
- [x] Original runtime baseline: separate startup from a 601-second observation, use localhost-only services, measure aggregate processing and one consumer, and stop all processes. Results and limits are in the ignored internal report.
- [x] Bottleneck investigation: compare no consumer, domains-only, raw full-stream, JSON decoding and the Task 1.2 consumer in isolated 60-second windows; profile the raw full-stream receive path. The tested Python client's UTF-8 validator dominated its profiled time. This finding does not establish expected improvement from adapting CertPhish.

The Stage 1 research and adaptation-planning objectives are complete. These investigations do not qualify upstream for reliable production delivery. The following properties remain explicitly pending evidence and design/implementation work:

- Reliable event delivery under bursty load.
- Checkpoint persistence and recovery.
- Graceful shutdown and queue draining.
- Full CT log coverage and long-duration stability.

Stage 1 remains closed; Stage 2 progress is tracked below.

## Task 2.1 — Upstream source integration

Status: complete. Task 2.1 incorporated the unchanged v1.10.1 tree (subsequently adapted in Tasks 2.2–2.3.2) at `upstream/certstream-server-go/`; provenance and validation are recorded in [Architecture](ARCHITECTURE.md#integrated-upstream-source).

- [x] Verify the available Go toolchain: `go1.27.4-X:nodwarf5 linux/amd64`, compatible with upstream's Go 1.25.0 minimum; no installation performed.
- [x] Incorporate all 59 files from commit `6ae7d175ed0d4c95e58258fc7c735160dc35e7c2`, preserving original source, components, MIT license/copyright, module path, `go.mod` and `go.sum`.
- [x] Compare the incorporated files byte-for-byte against the pinned Git objects and compile the original server with `-mod=readonly`, keeping artifacts/caches in `/tmp`.
- [x] Run briefly as UID 1000 using the unchanged experimental localhost configuration, obtain HTTP 200 metrics and three domains-only events, then close the consumer and reap the server after SIGTERM (exit 0, no forced kill).

No required Task 2.1 validation remains pending. The Stage 1 reliability qualifications remain open; the brief smoke check does not resolve them or the previous shutdown observation. Task 2.1 was committed separately; subsequent source adaptation is tracked under Task 2.2 below.

## Task 2.2 — Internal event delivery

Status: complete for the approved initial policy. Task 2.2 introduced opt-in delivery through the Go API; Task 2.3.2 subsequently made it mandatory in the headless runner. See [Architecture](ARCHITECTURE.md#internal-structured-delivery--task-22) for the contract and guarantees.

- [x] Define a collector-independent standard-library event model and preserve metadata from the already parsed certificate without duplicate parsing.
- [x] Integrate before JSON serialization with independent data ownership and a bounded queue (initial capacity: 1,000 waiting events).
- [x] Expose exact aggregate saturation counts, separate cancellation/consumer-error accounting, and explicit session completion/error reporting; no automatic retries.
- [x] Validate structured/legacy delivery, relevant fields and absence, traditional/Static CT certificates and precertificates, ownership, concurrent saturation, cancellation and consumer errors with selective offline tests.

Delivery completeness, durable acknowledgement, checkpoint recovery and graceful queue draining remain unimplemented/unqualified. The initial capacity is not performance-calibrated. No detection or persistence consumer is implemented. Tasks 2.3.1 dependency analysis and 2.3.2 headless component removal are complete; Task 2.4 has not started.

## Task 2.3 — Component removal

- [x] Task 2.3.1: analyze current dependencies/responsibilities and propose removal units in ignored internal research.
- [x] Task 2.3.2: remove external distribution, inbound servers, exporter, wire JSON helpers and obsolete utility/deployment assets after detaching callers.
- [x] Compose a single-use headless development runner with a required internal consumer/session, copied state snapshots, aggregate stderr reporting and explicit terminal errors.
- [x] Preserve acquisition/parser behavior, fixed acquisition/delivery bounds, per-log indexes, synchronization, counters, restart state and existing checkpoint format/current-position initialization.
- [x] Retain Cobra/Viper; reject known retired YAML/environment settings; update configuration sample and operation instructions.
- [x] Reconcile dependencies without changing retained versions or Go minimum; compile the remaining command and perform selective offline/race validation of affected boundaries.

No performance improvement is claimed. Full shutdown/drain coordination, checkpoint semantics/durability, corrupt-file recovery and unknown-log recovery policy remain Task 2.4 work and have not started. The runner's consumer is only a development sink, not detection or persistence. Full log coverage and long-duration stability remain unqualified.

## Finalized decisions

CertPhish name, `ctph` CLI, Go, CertStream Go adaptation, modular architecture, manual local execution, hybrid detection, three priority levels, medium/high persistence, SQLite/JSONL, 30-day default retention, configurable YAML, independent investigation states, reproducible experimentation, configurable limits, execution without root or inbound ports, GitHub Releases distribution, and planned MIT license.

## Decisions pending implementation or measurement

- Reliable event delivery under bursty load; checkpoint persistence and recovery; graceful shutdown and queue draining; full CT log coverage and long-duration stability. These are unverified and pending.
- Final integration/lifecycle interface, source layout, dependencies actually removable after decoupling, third-party notices, and upstream maintenance.
- Physical SQLite schema, driver, indices and migrations; final paths.
- Specific algorithms, verified brand catalog, normalization, weights and thresholds, profiles, and enrichment sources.
- Cache, batch and queue sizes; concurrency, network limits, overload behavior, and measurable objectives.
- Process-control mechanism, final CLI syntax, JSON/JSONL and configuration contracts.
- Exact checkpoint and recovery policy, retention of statistics/logs and samples.
- Build configuration, platform compatibility, and release publishing.

## When to reconsider a custom collector

Only when observed limitations in coverage, reliability, latency, traffic, data access, or maintenance cannot reasonably be resolved by adapting upstream. Preserve the collector/detector boundary to facilitate replacement. Do not presume rewriting in another language improves performance.
