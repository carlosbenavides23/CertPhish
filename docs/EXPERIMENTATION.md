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

## Tuning and tests

Start with explainable rules, vary enabled states/weights/thresholds, observe false positives and negatives, and record the change alongside the result. Selectively test affected components: parsing and normalization, deduplication, rules, priority boundaries, persistence and retention, shutdown and resumption. Do not run exhaustive suites or audits unrelated to the change. Do not introduce ML, complex plugins, or advanced correlation without evidence of benefit.
