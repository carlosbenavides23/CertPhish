# Operation, security and distribution

## Local operation

CertPhish will run without root, without a permanent service, and without automatic startup. The user controls when to monitor. No inbound ports are needed: the collector queries CT logs over outbound connections. The CLI must support start/stop, status, and local data queries. Avoid duplicate processes. The concrete process-control implementation remains pending.

The target shutdown behavior is to cease accepting new entries, reasonably finish pending work, save candidates and consistent checkpoints, close the database, and release resources. Failures and known losses must be observable. The development collector below does not yet provide all these guarantees.

## Capture and recovery

The collector supports initial real-time tailing and explicit conservative recovery from saved positions. Real-time is the default for a new process; internal worker restarts reuse progress. Do not inadvertently recover from index zero. When the computer shuts down, monitoring stops: continuous coverage is not promised. Recovery depends on log availability, indices, and limits; report gaps and errors.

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

Planned license: MIT. Preserve original notices for reused code and review dependencies/licenses before distribution. The pinned upstream source is incorporated and adapted; its LICENSE and provenance remain in the repository. No compiled artifacts are tracked.

## Development collector

Tasks 2.3.2–2.4.2 provide a headless development executable; `ctph` and detection/storage commands remain unimplemented. It performs outbound CT requests and uses a minimal in-memory consumer without individual event output or persistence. It opens no inbound services. Run from the nested module directory without root:

```sh
cd upstream/certstream-server-go
go build -mod=readonly -o /tmp/certphish-collector ./cmd/certstream-server-go
/tmp/certphish-collector --config config.sample.yaml
```

Use Ctrl-C (SIGINT) or SIGTERM to request stop. Only one collector or index initializer may own process-global state; concurrent initialization is rejected. Across separate processes, checkpoint-path ownership is exclusively the operator's responsibility: there is no cross-process file lock. Never share a checkpoint path between live writers or run create-index against it. There is no automatic startup. Configured recovery files are the only collector state written; recovery defaults to false. Build output stays outside the source tree.

Every ten seconds, and once on completion, stderr reports cumulative `ct_certificates`, `ct_precertificates`, `ct_processed`, `events_accepted`, `events_delivered`, `rejected_saturation`, `canceled`, and `consumer_errors`. These are distinct measures: a CT entry is not a domain, admission is not consumer completion, and saturation can reject internal events while source indexes continue advancing. Delivery terminal counters count accepted events only; `rejected_terminal` separately counts post-seal/post-termination submission rejections. `expired` counts known accepted waiting events abandoned on deadline, `uncertain` is the running-callback gauge, and `queued` is waiting work. Parser and known acquisition-abandonment counters are separate. These updated meanings avoid double counting; do not compare them directly with the older Task 2.2 cancellation/error totals. Internal consumer failures are terminal and visible; there are no automatic delivery retries or new per-event discard logs. The minimal development sink does not calculate domain statistics. With no workers, discovery stays alive in degraded mode at its existing hourly cadence. `workers`/`degraded` and snapshot failure details express availability, not a full-coverage guarantee.

### Current configuration

`config.sample.yaml` is the current example. Retained options:

| Key under `general` | Default / behavior |
|---|---|
| `disable_default_logs` | false; Google discovery stays enabled. |
| `additional_logs`, `additional_tiled_logs` | Optional explicit traditional/Static CT log definitions (`url`, `operator`, `description`). |
| `excluded_logs` | Optional operator/URL exclusions. |
| `buffer_sizes.ctlog` | 1000 entries per traditional scanner. |
| `drop_old_logs` | true; reconcile retired/absent logs on hourly refresh. This does not select historical versus current start. |
| `recovery.enabled` | false; start at current STH/checkpoint. |
| `recovery.ct_index_file` | `./ct_index.json`; existing JSON normalized-log-key-to-index map. |

The shared acquisition channel remains fixed at 5000 entries; delivery uses 1000 waiting events plus one in-flight callback. These item counts are not a strict process byte budget or measured sizing recommendation. YAML settings retain Viper's `CERTSTREAM_` environment mapping; for example, `CERTSTREAM_GENERAL_BUFFER_SIZES_CTLOG=2000` overrides the CT buffer default.

Known removed options produce explicit errors, even if disabled/empty: `webserver`, `prometheus`, `stream_processing`, `general.buffer_sizes.websocket`, `general.buffer_sizes.dispatcher` and `general.buffer_sizes.broadcastmanager`, plus their environment names/prefixes. Remove these keys from old configurations; the Task 1.2 experimental configuration is no longer compatible. Other unknown keys retain previous permissive behavior. The Docker-only `/app/config` search path was removed; the development runner defaults to `--config config.yaml` and an explicit path is recommended.

Validate configuration or initialize current positions without starting collection:

```sh
/tmp/certphish-collector --config config.sample.yaml validate
/tmp/certphish-collector --config config.sample.yaml create-index --out /tmp/certphish-current-index.json
```

`create-index` queries every selected traditional STH and Static CT checkpoint using the command context and publishes only a complete successful map. Failure/cancellation before persistence preserves the existing file; no partially initialized zero map is published. It refuses an existing output unless `--force` is supplied. Existing valid retired/unselected positions are retained when refreshing an output. An existing invalid output is rejected even with `--force`; preserve it for investigation and use a new output path for deliberate reinitialization. The existence check is not a cross-process locking/no-clobber guarantee. Point `general.recovery.ct_index_file` to the chosen file before explicitly enabling recovery.

Recovery-enabled startup now requires an existing readable, nonempty, valid non-null JSON map. Invalid values and conflicting normalized aliases/duplicates are rejected without rewriting the file. The loader does not automatically create/reset an absent/corrupt checkpoint. A valid empty map `{}` is allowed: new unknown logs start at their current position with an explicit history-not-requested diagnostic. A known zero is preserved and can replay history, so inspect/import old maps carefully. A position beyond current log size is reported as degraded and never silently reset. Retired-log positions remain available if selected again.

Positions retain the existing numeric inclusive interpretation: replay of a boundary entry is allowed. Worker generations settle their handler handoffs before reloading positions; internal restarts reuse in-memory progress. Source positions remain independent of delivery admission/completion and do not recover every event lost from memory. There is no new historical-recovery option or durable event queue.

### Shutdown, persistence and limits

The first SIGINT/SIGTERM requests a graceful stop. Acquisition/discovery stop first while the handler and consumer settle fetched work. Acquisition closes only after producers finish; the handler drains, internal admissions seal, accepted events drain, the periodic saver joins and a stable final checkpoint is saved when required. Saturation remains nonblocking during drain. Parser acceptance, chain processing and per-log scanner concurrency are preserved.

A single 30-second budget starts with that request: up to 25 seconds for cooperative work, then up to five seconds for abort/accounting/finalization. It is not reset per phase. On cooperative expiry, known pending work is abandoned with deadline counters; callbacks still running remain uncertain. The executable's independent deadline can force exit 1 even if a callback, file operation or diagnostic writer does not return. A second SIGINT/SIGTERM permits immediate exit 1. Forced diagnostics are best effort. A nonzero incomplete exit does not promise all goroutines/resources were cleaned up. Normal requested stop with complete cleanup and successful required persistence can exit 0; real consumer/persistence/reporting errors are not suppressed by coincident parent cancellation. Intentional saturation alone is not fatal.

The collector API's `Stop`/`Close` are idempotent requests; `Start` returns the terminal result and may return incomplete while `Done` remains open. `ConsumerError` retains late/original callback failures. Ownership of process-global state remains reserved while old owned work still runs, preventing a second collector from reusing it after an incomplete return.

All process-local checkpoint writes serialize. A final snapshot is taken only after source workers/handler settle and the timer writer has stopped. After abort, a not-yet-started final save is skipped; the last valid checkpoint is retained. An already-started file operation cannot be safely preempted. Writes use unique same-directory temporary files (0600), checked writes/file sync/close, rename and supported directory sync. Pre-rename failure preserves the old file. An error marked `installed=true` means replacement already occurred and its durability is uncertain; it does not imply the old file is still installed. Windows skips directory fsync; atomicity and crash durability depend on OS/filesystem behavior. Do not assume universal durable replacement.

Offline/race/subprocess fixtures verify the affected boundaries and the production 25/30-second constants using shorter injected test durations. No CT runtime capture or performance measurement was required. Raw CT gaps, parser rejections before CertPhish callbacks, full log coverage and long-duration stability remain incompletely quantified. Source recovery is conservative, can replay duplicates, and offers no lossless-consumer or exactly-once guarantee. Task 2.5 later demonstrated bounded recovery for an active traditional log; see the roadmap for the consolidated limitations.
