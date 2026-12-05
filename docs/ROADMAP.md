# Development roadmap

Current status: Stage 1 (Upstream baseline and research) is complete for its research and adaptation-planning objectives. Source review, bounded runtime observation, bottleneck comparison, and the proposed integration boundary are documented. The baseline is not a reliability qualification: bursty-load delivery, checkpoint recovery, graceful drain, full CT coverage, and long-duration stability remain open. Stage 2 (collector adaptation and validation) is complete with documented limitations. It completed Task 2.1 source integration and its build/smoke validations; Task 2.2 internal event delivery is implemented and selectively validated; Tasks 2.3.1 dependency analysis and 2.3.2 headless component removal are complete; Task 2.4 lifecycle and conservative source recovery are implemented and selectively validated; Task 2.5 is complete with limitations, as recorded below. The following stages are a proposed work sequence, not dates or delivery promises.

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

At the end of Task 2.2, checkpoint recovery and graceful queue draining were not yet implemented. [Task 2.4](#task-24--lifecycle-and-recovery) later added conservative source recovery and bounded draining; complete delivery and durable consumer acknowledgement are still not guaranteed. The initial capacity is not performance-calibrated. No detection or persistence consumer is implemented.

## Task 2.3 — Component removal

- [x] Task 2.3.1: analyze current dependencies/responsibilities and propose removal units in ignored internal research.
- [x] Task 2.3.2: remove external distribution, inbound servers, exporter, wire JSON helpers and obsolete utility/deployment assets after detaching callers.
- [x] Compose a single-use headless development runner with a required internal consumer/session, copied state snapshots, aggregate stderr reporting and explicit terminal errors.
- [x] Preserve acquisition/parser behavior, fixed acquisition/delivery bounds, per-log indexes, synchronization, counters, restart state and existing checkpoint format/current-position initialization.
- [x] Retain Cobra/Viper; reject known retired YAML/environment settings; update configuration sample and operation instructions.
- [x] Reconcile dependencies without changing retained versions or Go minimum; compile the remaining command and perform selective offline/race validation of affected boundaries.

No performance improvement is claimed. The lifecycle/recovery limitations recorded at Task 2.3.2 completion are addressed by the Task 2.4 scope below; universal durability and delivery completeness remain unqualified. The runner's consumer is only a development sink, not detection or persistence. Full log coverage and long-duration stability remain unqualified.

## Task 2.4 — Lifecycle and recovery

- [x] Task 2.4.1: analyze the published headless collector, bounded shutdown, handoff ordering and source-recovery alternatives in ignored internal research.
- [x] Task 2.4.2: enforce single-use/process-local ownership, idempotent stop, context-aware discovery, pre-published worker cancellation and safe acquisition closure; retain degraded discovery with zero workers.
- [x] Separate acquisition stop from consumer abort; implement synchronized seal/drain and accepted-only terminal accounting, deadline losses, in-flight uncertainty and post-termination rejection counters.
- [x] Apply one 25-second cooperative / 30-second global shutdown budget with executable-only deadline/second-signal force exit; preserve original errors and expose incomplete outcomes.
- [x] Order generation handoffs before resume/replacement, preserve inclusive numeric checkpoint compatibility, tail unknown logs explicitly and reject positions beyond current size without resetting.
- [x] Reject missing/invalid recovery files, distinguish known zero, initialize complete current-position maps, serialize periodic/final persistence and report pre-/post-rename failures.
- [x] Validate relevant offline, file-fault, race and POSIX subprocess fixtures; preserve parser/chain/protocol tests and existing dependencies.

No persistent queue, consumer transactional acknowledgement, new checkpoint format, new dependency, detection, SQLite or final CLI is introduced. Cross-process checkpoint-path exclusion is an operator requirement, not an implemented lock. Callback/file/diagnostic noncooperation can require forced process exit with incomplete cleanup. Full coverage, long-duration stability, complete delivery and universal crash durability remain unqualified. Task 2.5 is complete with limitations, as recorded below.

## Task 2.5 — Collector validation

Status: complete with limitations. Experiments A and B evaluated bounded runtime operation and mixed Traditional/Static CT recovery. B showed index progress and recovery for the Static log; Cloudflare Traditional CT did not advance, so that result alone could not qualify Traditional recovery. The reduced C experiment selected active DigiCert Wyvern2027h1 using punctual STH observations, initialized an independent current-position checkpoint, and demonstrated two 60-second runs with a 30-second stopped interval. On restart, the persisted index resumed and advanced; aggregate processed, accepted and delivered counts matched inclusive index progression. All three experiments recorded controlled SIGTERM shutdowns with exit code 0. A and B also recorded acquisition errors/restarts and degraded periods; C had no runtime worker restart, while shutdown canceled an in-flight CT request. See the ignored internal experiment records for detailed evidence.

Phase 2 (collector adaptation and validation) is complete with these limitations. The experiments do not establish full CT log coverage, absence of acquisition gaps, transactional consumer acknowledgement, lossless or exactly-once delivery, or checkpoint durability under abrupt process/system failure. Inclusive checkpoint semantics can replay the boundary entry. Aggregate counters do not prove individual-event completeness. No durable persistence consumer was exercised. At Phase 2 closure, Stage 3 had not started; the subsequently approved structural prerequisite is recorded below.

## Task 3.0 — Repository restructuring

Status: complete. CertPhish now has one root Go module, `github.com/carlosbenavides23/CertPhish`, and builds `ctph` from `cmd/ctph`. Collector/session composition and its supporting packages live under `internal/collector`; the unchanged shared event and delivery contracts live under `internal/event`. The operational example is under `config`. Upstream MIT attribution, the pinned revision and historical changelog are preserved. Dependencies, Go minimum, queues, recovery and shutdown semantics are unchanged. See [current layout](ARCHITECTURE.md#current-repository-layout--task-30).

Validation from the root: package resolution, executable build, `--version`, sample-configuration `validate`, all existing affected offline tests and `git diff --check` passed. Socket-based offline fixtures required execution outside the socket-restricted sandbox; no real CT requests or Phase 2 experiments were run.

This is the approved structural prerequisite for Detection Core. No detector directory or placeholder was created; the subsequent contracts decision is recorded in Task 3.1 below. Phase 2 remains closed with its existing limitations.

## Task 3.1 — Detection contracts and evaluation criteria

Status: complete (documentation and owner decisions only). The approved [detection contracts](ARCHITECTURE.md#detection-contracts--task-31), [completeness semantics](DETECTION.md#assessment-completeness) and [separate acceptance dimensions](EXPERIMENTATION.md#detection-core-acceptance--task-31) govern future implementation. No detector code or directory was introduced by Task 3.1; the subsequent normalization implementation is recorded below.

### Pending decisions by subsequent task

The assignments below record unresolved work; they do not approve the internal research proposal's algorithms, policies, data choices or concrete implementation structures. Dependencies and detailed implementation scope still require approval before each task starts.

| Task | Pending decisions |
|---|---|
| 3.2 — Normalization and provenance | Implemented in Task 3.2.2 below. Representative coverage effects, data freshness and resource-limit suitability remain to be measured; precise PRIVATE/unlisted reporting is deferred. |
| 3.3 — Catalog and configuration | Verified initial brands/official domains, alias languages and matching scopes, ambiguity, exceptions, schema/file organization and validation policy. |
| 3.4 — Features and evaluator | Rule algorithms and applicability, comparison spans, feature/evidence structures and Unicode coverage. Incorporate microbenchmarks and initial uncached measurement under the approved acceptance criteria. |
| 3.5 — Classification and explanations | Correlation treatment, weights, thresholds, score/priority availability for insufficient incomplete evidence, tier eligibility and concrete explanation/policy identifiers. |
| 3.6 — Certificate context | Context relationships and attribution, any scoring contribution, context limits and handling of missing/anomalous metadata. No automatic cross-name risk transfer. |
| 3.7 — Reuse and novelty | Whether/when measured costs justify caching; cache keys, bounds, invalidation, novelty scope and any output coalescing policy. Establish the uncached evaluator reference first. |
| 3.8 — Consumer integration | Concrete result/consumer interfaces, ownership and partial-result/error publication, cancellation details consistent with synchronous completion. No additional queues or detector concurrency in the initial model. |
| 3.9 — Capacity and optimizations | Representative workloads/catalog sizes, resource budgets and measurement-based optimization proposals; no requirement to optimize or achieve the reference rate at any cost. |
| 3.10 — Quality calibration | Labeled corpus and review process, review capacity, evidence sufficiency, policy calibration and quantitative quality goals only when representative evidence supports them. Functional and calibrated status remain separate. |

## Task 3.2 — Normalization and provenance

Task 3.2.1 design is complete and owner-approved, with the implementation clarification that the selected UTS #46 profile accepts emoji. Task 3.2.2 is complete: `internal/detection/` implements the [normalization/provenance contract and provisional limits](DETECTION.md#normalization-and-provenance--task-322), independent of collector internals and without delivery integration, rules, scoring, catalog, cache or persistence. Existing event/delivery semantics and queue capacities remain unchanged. No CLI/YAML controls were added.

The compatible x/net v0.52.0 pin was adopted after a targeted version, advisory, license and embedded-data review; other dependency pins and the Go minimum are unchanged. Boundary mitigations and data-age limitations are documented with the effective versions in Detection. [Selective validation and synthetic microbenchmarks](EXPERIMENTATION.md#normalizer-validation--task-322) passed; no live CT requests or Phase 2 experiments were run. Suitability of provisional limits, real rejection rates, representative processing costs and later dataset/profile evolution remain evaluation work. This does not complete the evaluator or establish detection quality. Task 3.3 has not started.

## Finalized decisions

CertPhish name, `ctph` CLI, Go, CertStream Go adaptation, modular architecture, manual local execution, hybrid detection, three priority levels, medium/high persistence, SQLite/JSONL, 30-day default retention, configurable YAML, independent investigation states, reproducible experimentation, configurable limits, execution without root or inbound ports, GitHub Releases distribution, and planned MIT license.

## Decisions pending implementation or measurement

- Reliable complete delivery under bursty load, full CT log coverage and long-duration stability remain unqualified. Task 2.4 implements bounded cooperative draining and conservative source recovery with the documented limits; universal crash durability and cross-process locking are not guaranteed.
- Final integration/lifecycle interface, source layout, dependencies actually removable after decoupling, third-party notices, and upstream maintenance.
- Physical SQLite schema, driver, indices and migrations; final paths.
- Specific rule algorithms, verified brand catalog, weights and thresholds, profiles, and enrichment sources; normalization evolution follows the versioned Task 3.2 policy.
- Cache, batch and queue sizes; concurrency, network limits, overload behavior, and measurable objectives.
- Process-control mechanism, final CLI syntax, JSON/JSONL and configuration contracts.
- Recovery/drain policy is implemented under the approved Task 2.4 scope; future historical catch-up controls and retention of statistics/logs/samples remain undecided.
- Build configuration, platform compatibility, and release publishing.

## When to reconsider a custom collector

Only when observed limitations in coverage, reliability, latency, traffic, data access, or maintenance cannot reasonably be resolved by adapting upstream. Preserve the collector/detector boundary to facilitate replacement. Do not presume rewriting in another language improves performance.
