# CertPhish

A local system for early discovery of potential phishing domains using Certificate Transparency (CT).

CertPhish includes the original collector from [certstream-server-go](https://github.com/d-Rickyy-b/certstream-server-go) and will add hybrid detection, prioritization, and selective storage. Its command-line interface will be named `ctph`.

**Status:** the adapted headless collector delivers structured events internally (through Task 2.4.2, including bounded shutdown and conservative source recovery). Selective offline tests cover collection/delivery boundaries. Detection, storage, and the `ctph` CLI are not implemented.

## Upstream source

The v1.10.1 source, with the documented internal delivery and headless adaptations, is in `upstream/certstream-server-go/`, pinned to commit `6ae7d175ed0d4c95e58258fc7c735160dc35e7c2`. Provenance, validation and integration boundaries are recorded in [Architecture](docs/ARCHITECTURE.md#integrated-upstream-source).

Build the development collector with Go 1.25.0 or newer:

```sh
cd upstream/certstream-server-go
go build -mod=readonly -o /tmp/certphish-collector ./cmd/certstream-server-go
/tmp/certphish-collector --config config.sample.yaml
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
