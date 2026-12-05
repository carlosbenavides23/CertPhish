# CertPhish

A local system for early discovery of potential phishing domains using Certificate Transparency (CT).

CertPhish includes the original collector from [certstream-server-go](https://github.com/d-Rickyy-b/certstream-server-go) and will add hybrid detection, prioritization, and selective storage. The current development executable is `ctph`.

**Status:** the headless collector is available as the `ctph` development executable, and Phase 2 is complete with documented limitations. [Task 3.2.2](docs/DETECTION.md#normalization-and-provenance--task-322) implements standalone domain normalization and provenance tracking; it is not yet integrated into the collector. Detection rules, classification, storage, and final CLI workflows are not implemented.

## Upstream source

The v1.10.1 source, with the documented internal delivery and headless adaptations, now lives under `internal/collector/`, pinned to commit `6ae7d175ed0d4c95e58258fc7c735160dc35e7c2`. Provenance, validation and integration boundaries are recorded in [Architecture](docs/ARCHITECTURE.md#integrated-upstream-source).

Build the development collector with Go 1.25.0 or newer:

```sh
go build -mod=readonly -o /tmp/ctph ./cmd/ctph
/tmp/ctph --config config/config.sample.yaml
```

## Documentation

- [Scope and requirements](docs/SCOPE.md)
- [Architecture](docs/ARCHITECTURE.md)
- [Detection and classification](docs/DETECTION.md)
- [Storage and retention](docs/STORAGE.md)
- [CLI and configuration](docs/CLI.md)
- [Experimentation and evaluation](docs/EXPERIMENTATION.md)
- [Operation, security and distribution](docs/OPERATIONS.md)
- [Development roadmap and pending decisions](docs/ROADMAP.md)

## License

Planned CertPhish license: MIT. The incorporated upstream code retains its original [MIT license and copyright notice](LICENSE), Copyright (c) 2022 d-Rickyy-b.
