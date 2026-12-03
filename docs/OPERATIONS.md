# Operation, security and distribution

## Local operation

CertPhish will run without root, without a permanent service, and without automatic startup. The user controls when to monitor. No inbound ports are needed: the collector queries CT logs over outbound connections. The CLI must support start/stop, status, and local data queries. Avoid duplicate processes. The concrete process-control implementation remains pending.

When stopping, cease accepting new entries, reasonably finish pending work, save candidates and consistent checkpoints, close the database, and release resources. Failures and known losses must be observable.

## Capture and recovery

Two modes are planned: real-time, starting at the current position of each log, and recovery, attempting to resume from saved checkpoints. Real-time is proposed as the default to avoid massive historical downloads. Do not inadvertently recover from index zero. When the computer shuts down, monitoring stops: continuous coverage is not promised. Recovery depends on log availability, indices, and limits; report gaps and errors.

## Resources and security

- Bounded queues and caches, configurable concurrency, batched writes.
- Network and external query limits, timeouts, and retries with progressive backoff; avoid overwhelming public services.
- Define backpressure and explicit loss policies under overload; determine sizes and limits through measurements.
- Treat domain names, certificates, and other external data as untrusted input. Validate sizes and formats; avoid interpreting them as commands or paths. Use parameterized SQL queries.
- Use secure outbound connections and validate TLS. Do not execute suspicious website content or automatically visit its pages in the first version.
- Protect databases, personal configuration, and credentials with appropriate permissions; do not publish investigation data or secrets.

## Reproducible distribution

The GitHub repository will preserve source code, default rules/configuration, documentation, the upstream version, and pinned dependencies. Go will be the application language to facilitate reuse of the core. Initial distribution will be a `ctph` binary through GitHub Releases, with installation and integrity-verification instructions; running a published binary should not require Go on the target machine.

Prioritize Linux without exclusive dependence on Fedora. Evaluate architecture compatibility and SQLite driver dependencies before promising a portable binary. RPM/DEB, other operating systems, and containers are later options, not first-version commitments. Automate builds and releases once functional code exists. Do not confuse reproducible installation with investigation backups: data and personal configuration are backed up separately.

Planned license: MIT. Preserve original notices for reused code and review dependencies/licenses before distribution. No upstream code or binary is incorporated or published at the documentation stage.
