# Experimentation and evaluation

Modularity has a concrete purpose: enabling experiments with detection and collection without rewriting the application or relying on identical live traffic between tests.

## Modes

- Operational: real-time capture, classification, and selective persistence in SQLite.
- Experimental: explicit JSONL sample capture and local replay, with results isolated from the operational database. Do not indiscriminately store all events during normal operation.

A sample must be replayable with different rule versions. Retain relevant context (events, timestamps, CT source, and frozen enrichment evidence when possible). A replay querying external services live may yield different information; distinguish it from deterministic replay. Record detector version, configuration, and sample. Keep samples outside Git except for small, safe, deliberately selected test sets.

## Initial CertStream baseline

Run the original collector locally before modifying it. Observe event types, fields, latency, certificates per second, unique and duplicate domains, CPU, RAM, and network traffic. A short session (for example, 30 minutes) may establish an initial baseline. Do not assume upstream published figures will be reproduced on the local machine.

Compare the adapted collector under comparable conditions; verify that it retains coverage and functionality for traditional and Static CT logs. Remove components only when unnecessary and verify the effect. Adaptation should be reversible or easy to compare with upstream.

## Metrics

| Metric | Definition |
|---|---|
| Precision | Proportion of selected candidates with reliable labels that are labeled phishing. |
| Recall | Proportion of known phishing in a labeled sample that is selected. |
| Noise reduction | Fraction of domains/events excluded from the review set. State the denominator. |
| Latency | Time between available publication/observation reference and local detection; state what is measured. |
| Throughput | Events and domains processed per unit of time. |
| Resources | CPU, RAM, disk, network, and external queries. |
| Reliability | Errors, retries, queues, skipped entries, or known losses. |

Unreviewed candidates are not automatically legitimate or malicious. Recall across the entire internet is not directly observable; evaluate using labeled sets and representative samples. Avoid using the same source as both detection signal and evaluation label. Separate calibration and evaluation samples where feasible. Compare rules using the same data and reference times; measure before optimizing.

## Detection Core acceptance — Task 3.1

The owner has approved three separate validation dimensions. Passing one does not establish the others.

| Dimension | Acceptance and evidence |
|---|---|
| Functional | Demonstrate the approved input/output, individual-name/shared-context, error, completeness, cancellation and synchronous delivery contracts with focused offline fixtures during implementation. Include invalid names, events without valid candidates, incomplete assessments retaining medium/high evidence, all priority outputs and separation of novelty from risk. Concrete interfaces and policies must be resolved in their assigned tasks before related fixtures are finalized. |
| Performance | Measure the initial evaluator without a cache or complex optimizations. Add microbenchmarks during evaluator development and record workload, catalog, machine, policy and measurement conditions. Distinguish event throughput from domain fanout and unique-name work; measure latency, resource use and delivery pressure where applicable. Later optimizations need measured justification. |
| Detection quality | Evaluate precision, corpus-conditioned recall, false positives, volume by priority and human review workload using appropriately labeled evidence. Record corpus eligibility, label provenance, denominators, unknown labels and evaluation limitations. Do not claim internet-wide recall or set quantitative quality targets without representative evidence. |

The owner-designated experimental reference of **3,772 events per second** is an orientation point for planning, not an absolute acceptance threshold, a domain rate, a measured detector result or a guaranteed capacity. It does not replace measurements of the actual evaluator and its input/catalog conditions.

A **functional engine** implements and satisfies its behavioral contract. A **calibrated engine** additionally has evidence supporting its chosen evaluation policy and operating point on a documented corpus. Functional completion is not evidence of efficacy against phishing. Until representative evaluation is available, quality targets, weights, thresholds and claims remain unresolved. Calibration and held-out evaluation must be distinguished; unreviewed inputs are not automatically legitimate.

The system retains Phase 2 acquisition/coverage limitations. Report conditional engine recall separately from losses or missing observations upstream, and report candidate volume separately from repeated CT observations. The approved initial synchronous execution model is in [Architecture](ARCHITECTURE.md#execution-errors-and-completion). The roadmap assigns remaining decisions to later tasks; no tests, microbenchmarks or data captures are performed by this documentation task.

## Normalizer validation — Task 3.2.2

Focused offline tests passed for the strict profile, wildcard/DNS length, encoded-label round trips (including the GO-2026-5026 regression), PSL rules/exceptions/fallback, admission-only provenance, canonical consolidation, deterministic ordering, owned results, provisional input/output boundaries, metadata omission and cooperative cancellation. Emoji acceptance is an explicit owner clarification of the UTS #46 fixture expectation. Two bounded fuzz targets (20 seconds each, two workers) passed approximately 602,263 name-normalization and 417,629 event-provenance executions. These establish bounded test evidence, not exhaustive standards conformance or phishing efficacy.

A single synthetic microbenchmark run on Linux amd64, AMD Ryzen 5 6600H, Go `go1.27.4-X:nodwarf5`, with `-benchmem -benchtime=1s -count=1`, gave:

| Event fixture | ns/op | B/op | allocs/op |
|---|---:|---:|---:|
| One ASCII candidate + SAN | 4,394 | 2,304 | 53 |
| Two IDN candidates + one SAN | 8,602 | 3,992 | 112 |
| Three equivalent admitted spellings + two SANs | 9,156 | 4,552 | 115 |
| 100 distinct ASCII names + 100 SANs | 488,126 | 318,712 | 5,051 |

Each operation normalizes an event sequentially, without a cache. Host load was not controlled and repeated samples were not collected. These are normalizer costs on tiny synthetic fixtures, not future engine throughput, CT fanout characterization, end-to-end queue behavior or compliance with the 3,772 events/s planning reference. Package resolution and the necessary executable build also passed; no collector tests, live captures or Phase 2 experiments were repeated. Representative fanout/Unicode distributions, rejected coverage and memory behavior remain unmeasured. Policy and dependency/data identity are defined once in [Detection](DETECTION.md#normalization-and-provenance--task-322).

## Tuning and tests

Start with explainable rules, vary enabled states/weights/thresholds, observe false positives and negatives, and record the change alongside the result. Selectively test affected components: parsing and normalization, deduplication, rules, priority boundaries, persistence and retention, shutdown and resumption. Do not run exhaustive suites or audits unrelated to the change. Do not introduce ML, complex plugins, or advanced correlation without evidence of benefit.
