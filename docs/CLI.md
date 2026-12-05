# CLI and configuration

The primary interface is `ctph`. It must serve both humans and agents and Unix tools. No TUI or web interface will be implemented initially.

The executable now builds from `cmd/ctph` in the root Go module. It currently provides the development collector, `--version`, `validate` and `create-index`; the workflows below remain conceptual. Use `--config config/config.sample.yaml` for the repository example; existing configuration search/environment semantics are unchanged.

## Conceptual commands

| Command | Responsibility |
|---|---|
| `ctph start` | Manually start collection. |
| `ctph stop` | Gracefully stop collection. |
| `ctph status` | Query process status. |
| `ctph restart` | Restart collection. |
| `ctph list` | List candidates with priority filters and other criteria as defined. |
| `ctph inspect` | Examine a candidate and evidence supporting its priority. |
| `ctph stats` | Query processing statistics. |
| `ctph config` | Query and manage configuration. |
| `ctph export` | Export candidates. |
| `ctph replay` | Reprocess samples experimentally. |

Backup/restoration and management of investigation states and candidate protection are planned, but exact commands remain pending. Process semantics and final syntax will be determined during implementation. The following examples are illustrative, not currently executable commands.

```sh
ctph list --priority high --format plain
ctph list --format json | jq '.[].domain'
```

The first would return high-priority domains in plain format; the second would pipe JSON to jq to extract domains. jq is not required by the application core.

## Unix contract

- stdout for requested results; stderr for errors, warnings, and logs.
- Stable structured output, consistent exit codes, and non-interactive operation suitable for agents.
- stdin where appropriate (e.g., replay/import); do not introduce mandatory interaction into automation.
- Automatic terminal colors, disabled when output is redirected.
- Data queries remain available when the collector is stopped.
- Planned formats: table (human-readable), json (programs), jsonl (sequential processing), csv (tabular), and plain (Unix composition). Specify which formats each command supports during implementation.

## YAML configuration

| Proposed file | Contents |
|---|---|
| config.yaml | Operational parameters: retention, concurrency, limits, capture mode selection. |
| rules.yaml | Active rules, parameters, weights, and thresholds. |
| brands.yaml | Monitored organizations and verified official domains. |
| allowlist.yaml | Verified exceptions/risk-reducing signals, without assuming absolute trust. |

The separation is logical and may be simplified if maintaining four files proves unnecessary. YAML was chosen for manual editing, comments, and conceptual compatibility with upstream. Validate before startup; do not silently ignore invalid rules. Detection profiles are interchangeable configurations. Example structure, not a final schema:

```yaml
rules:
  brand_similarity:
    enabled: true
    weight: 30
  suspicious_keywords:
    enabled: true
    weight: 10
thresholds:
  medium: 35
  high: 70
```

These weights and thresholds are unvalidated examples. Do not include secrets in the repository. Keep versioned defaults and allow personal configuration to be exported for reinstallation.
