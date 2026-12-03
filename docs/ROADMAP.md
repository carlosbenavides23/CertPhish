# Development roadmap

Current status: scope defined; no implementation, builds, or tests performed. The following stages are a proposed work sequence, not dates or delivery promises.

## Stages

1. **Upstream baseline.** Pin version/commit, review code, configuration, processing interfaces, and licenses. Run the original locally and measure the stream. Identify essential and optional components.
2. **Adapted collector.** Integrate an internal event consumer with a custom model; selectively disable and remove unnecessary components. Retain traditional and Static CT support, retries, and index management. Verify that no relevant regressions occur relative to the baseline.
3. **Detection core.** Normalize, deduplicate, implement initial hybrid rules, and assign explainable priorities. Separate inexpensive filtering from enrichment. Use validated configuration; calibrate values with samples.
4. **Persistence and CLI.** SQLite, states, evidence, 30-day retention, manual control, structured queries and exports. Handle shutdown and checkpoints; verify low priority is not persisted in normal operation.
5. **Experimentation.** Isolated JSONL replay, metrics, and configuration comparison. Incorporate selective tests and evidence-driven adjustments rather than speculative optimizations.
6. **Distribution.** Reproducible builds, Linux binary, installation documentation, backup/restoration, versioned releases, and checksums. Verify reinstallation in a different environment without dependence on Fedora.

Stages may overlap if simpler; they do not require ceremonies, microservices, or a separate project per module.

## Finalized decisions

CertPhish name, `ctph` CLI, Go, CertStream Go adaptation, modular architecture, manual local execution, hybrid detection, three priority levels, medium/high persistence, SQLite/JSONL, 30-day default retention, configurable YAML, independent investigation states, reproducible experimentation, configurable limits, execution without root or inbound ports, GitHub Releases distribution, and planned MIT license.

## Decisions pending implementation or measurement

- Exact upstream version, integration interface, dependencies that can actually be removed, and fork maintenance.
- Physical SQLite schema, driver, indices and migrations; final paths.
- Specific algorithms, verified brand catalog, normalization, weights and thresholds, profiles, and enrichment sources.
- Cache, batch and queue sizes; concurrency, network limits, overload behavior, and measurable objectives.
- Process-control mechanism, final CLI syntax, JSON/JSONL and configuration contracts.
- Exact checkpoint and recovery policy, retention of statistics/logs and samples.
- Build configuration, platform compatibility, and release publishing.

## When to reconsider a custom collector

Only when observed limitations in coverage, reliability, latency, traffic, data access, or maintenance cannot reasonably be resolved by adapting upstream. Preserve the collector/detector boundary to facilitate replacement. Do not presume rewriting in another language improves performance.
