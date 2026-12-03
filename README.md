# CertPhish

A local system for early discovery of potential phishing domains using Certificate Transparency (CT).

CertPhish will reuse the collector from [certstream-server-go](https://github.com/d-Rickyy-b/certstream-server-go) and add hybrid detection, prioritization, and selective storage. Its command-line interface will be named `ctph`.

**Status:** initial design approved; implementation pending. Commands described in the documentation are proposals, not available functionality.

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

Planned license: MIT. Applicable copyright notices and licenses for reused code will be preserved. Incorporation of upstream code and its exact license will be verified during implementation.
