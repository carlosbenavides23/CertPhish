# CertPhish

A local system for early discovery of potential phishing domains using Certificate Transparency (CT).

CertPhish includes the original collector from [certstream-server-go](https://github.com/d-Rickyy-b/certstream-server-go) and will add hybrid detection, prioritization, and selective storage. Its command-line interface will be named `ctph`.

**Status:** upstream integration and opt-in structured in-memory delivery (Tasks 2.1–2.2) are implemented. Selective offline tests cover the delivery boundary. Detection, storage, and the `ctph` CLI are not implemented.

## Upstream source

The v1.10.1 source, with the documented Task 2.2 delivery adaptation, is in `upstream/certstream-server-go/`, pinned to commit `6ae7d175ed0d4c95e58258fc7c735160dc35e7c2`. Provenance, validation and integration boundaries are recorded in [Architecture](docs/ARCHITECTURE.md#integrated-upstream-source).

Build the original server with Go 1.25.0 or newer:

```sh
cd upstream/certstream-server-go
go build -mod=readonly -o /tmp/certstream-server-go ./cmd/certstream-server-go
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

Planned CertPhish license: MIT. The incorporated upstream code retains its original [MIT license and copyright notice](upstream/certstream-server-go/LICENSE), Copyright (c) 2022 d-Rickyy-b.
