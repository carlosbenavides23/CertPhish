# CertStream collector adapted for CertPhish

CertPhish incorporates source from [certstream-server-go by d-Rickyy-b](https://github.com/d-Rickyy-b/certstream-server-go), v1.10.1, commit `6ae7d175ed0d4c95e58258fc7c735160dc35e7c2`. Upstream is a Go implementation of the CertStream concept originally provided by [CaliDog](https://github.com/CaliDog/). The original [MIT license](../../LICENSE), Copyright (c) 2022 d-Rickyy-b, and [upstream changelog](CHANGELOG.md) are retained.

CertPhish adaptations:

- Task 2.2 introduced a structured standard-library event contract and bounded internal delivery with independent ownership and explicit loss counters.
- Task 2.3.2 made that delivery path mandatory, adapted local composition, removed inbound servers/broker distribution and wire JSON helpers, and separated index/counter state from the removed Prometheus exporter.
- Protocol workers, parsing/chain rejection, retries, source-index semantics and checkpoint representation remain based on the pinned implementation. Task 2.4.2 adds controlled shutdown and conservative source recovery with the limitations below.

- Task 2.4.2 separates source stop from delivery abort, adds sealed drain and 25/30-second shutdown budgets, orders generation handoffs, validates/serializes checkpoint recovery and exposes explicit loss/uncertain outcomes. Parser acceptance and protocol concurrency remain unchanged; duplicate per-rejection parser diagnostics are replaced by aggregate callback counts.

Checkpoints retain their existing inclusive numeric positions and do not acknowledge consumers. Complete delivery, universal crash durability and termination of uncooperative goroutines are not promised. Only the executable forces process exit; cross-process checkpoint-path ownership remains the operator's responsibility.

Task 3.0 mechanically relocates the adapted source into the root module `github.com/carlosbenavides23/CertPhish`: collector composition and its supporting packages are under `internal/collector`, shared events/delivery under `internal/event`, configuration under `config`, and the command under `cmd/ctph`. Dependencies, Go minimum and runtime policies are unchanged. Go 1.25.0 or newer is required. From the repository root:

```sh
go build -mod=readonly -o /tmp/ctph ./cmd/ctph
/tmp/ctph --config config/config.sample.yaml
```

The command is a development runner with a minimal consumer, not the final CLI workflows. It opens no incoming service and emits aggregate statistics to stderr. No detector or persistence is implemented. See [CertPhish architecture](../ARCHITECTURE.md) and [operation instructions](../OPERATIONS.md#development-collector) for the current contract, configuration, validation and limitations. The historical changelog describes original upstream behavior and is not the current operational contract.
