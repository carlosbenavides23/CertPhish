# Operation, security and distribution

## Local operation

CertPhish will run without root, without a permanent service, and without automatic startup. The user controls when to monitor. No inbound ports are needed: the collector queries CT logs over outbound connections. The CLI must support start/stop, status, and local data queries. Avoid duplicate processes. The concrete process-control implementation remains pending.

The target shutdown behavior is to cease accepting new entries, reasonably finish pending work, save candidates and consistent checkpoints, close the database, and release resources. Failures and known losses must be observable. The development collector below does not yet provide all these guarantees.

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

Planned license: MIT. Preserve original notices for reused code and review dependencies/licenses before distribution. The pinned upstream source is incorporated and adapted; its LICENSE and provenance remain in the repository. No compiled artifacts are tracked.

## Development collector

Task 2.3.2 provides a headless development executable; `ctph` and detection/storage commands remain unimplemented. It performs outbound CT requests and uses a minimal in-memory consumer without individual event output or persistence. It opens no inbound services. Run from the nested module directory without root:

```sh
cd upstream/certstream-server-go
go build -mod=readonly -o /tmp/certphish-collector ./cmd/certstream-server-go
/tmp/certphish-collector --config config.sample.yaml
```

Use Ctrl-C (SIGINT) or SIGTERM to request stop. Run one instance at a time; config and CT state are process-global and no duplicate-process lock exists yet. There is no automatic startup. Configured recovery files are the only collector state written; recovery defaults to false. Build output stays outside the source tree.

Every ten seconds, and once on completion, stderr reports cumulative `ct_certificates`, `ct_precertificates`, `ct_processed`, `events_accepted`, `events_delivered`, `rejected_saturation`, `canceled`, and `consumer_errors`. These are distinct measures: a CT entry is not a domain, admission is not consumer completion, and saturation can reject internal events while source indexes continue advancing. Delivery cancellation/error counters also include abandoned pending events and later submissions rejected for that terminal reason. Internal consumer failures are terminal and visible; there are no automatic delivery retries or per-event discard logs. The minimal development sink does not calculate domain statistics. A no-worker return is not evidence of healthy coverage; check collection/discovery errors as well as counters.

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
| `recovery.ct_index_file` | `./ct_index.json`; existing JSON URL-to-index map. |

The shared acquisition channel remains fixed at 5000 entries; delivery uses 1000 waiting events plus one in-flight callback. These item counts are not a strict process byte budget or measured sizing recommendation. YAML settings retain Viper's `CERTSTREAM_` environment mapping; for example, `CERTSTREAM_GENERAL_BUFFER_SIZES_CTLOG=2000` overrides the CT buffer default.

Known removed options produce explicit errors, even if disabled/empty: `webserver`, `prometheus`, `stream_processing`, `general.buffer_sizes.websocket`, `general.buffer_sizes.dispatcher` and `general.buffer_sizes.broadcastmanager`, plus their environment names/prefixes. Remove these keys from old configurations; the Task 1.2 experimental configuration is no longer compatible. Other unknown keys retain previous permissive behavior. The Docker-only `/app/config` search path was removed; the development runner defaults to `--config config.yaml` and an explicit path is recommended.

Validate configuration or initialize current positions without starting collection:

```sh
/tmp/certphish-collector --config config.sample.yaml validate
/tmp/certphish-collector --config config.sample.yaml create-index --out /tmp/certphish-current-index.json
```

`create-index` queries current traditional STH and Static CT checkpoint sizes and writes the existing normalized-key format. It refuses an existing output unless `--force` is supplied. Point `general.recovery.ct_index_file` to the chosen file before explicitly enabling recovery. This facility is preserved, not qualified as safe complete recovery: an unknown log can still resolve to index zero, and files/indices can become stale. Do not enable recovery casually on an uninitialized file.

### Implemented limits

Internal cancellation abandons queued delivery events; it does not guarantee draining. The development owner waits for primary acquisition and its handler, and for the cooperative delivery callback, to avoid leaving a new handoff/session behind after server removal. Background save/refresh coordination, discovery cancellation, retry sleeps, final checkpoint ordering, complete goroutine joining and crash durability are not fully qualified. Index-file errors can still panic. Source indexes are neither accepted-event acknowledgements nor delivered-event acknowledgements, and replay/gaps remain possible. These are deferred to Task 2.4; absence of an HTTP shutdown error does not prove graceful drain.

Offline validation covers the affected composition, both protocols/kinds, chain rejection, loss counters and checkpoint representation. No live CT experiment or new performance measurement was required for this removal.
