# Storage and retention

## Decision

Local SQLite for operational data, JSONL for experimental samples, and YAML for configuration. No database server is required. Operational retention defaults to 30 days and is configurable (including 90 days).

## Initial conceptual model

| Proposed table | Responsibility |
|---|---|
| candidates | Domain identity, priority, score, investigation state, first and last observations, novelty, and counters. |
| certificates | Relevant certificate/precertificate metadata associated with candidates, CT source, and index. |
| evidence | Signals, contributions, source, and detector/rule version; explain classification. |
| sessions | Aggregate monitoring session statistics. |
| ct_checkpoints | Per-log read/processing position for recovery. |

The schema is conceptual, not a final migration. Determine necessary keys, relationships, indices, cardinalities, and priority history during implementation without adding speculative tables. Repeated observations of a domain must not create duplicate candidates; associate or update only relevant observations. Deduplication must distinguish names, certificates, and CT entries: the same entry may appear in multiple logs, and a certificate may contain multiple names.

## Data policy

- Low priority: do not store individual domains or events in normal use. Allow aggregate counters and bounded temporary caches.
- Medium and high: store domain, priority, score, state, first and last observation, relevant certificate metadata, source, evidence, and detector version. Store actual domain age if known.
- Do not store complete binary certificates by default.
- JSONL samples are captured explicitly in experimental mode; they may include low-priority examples and must remain separate from operational mode.
- Operational logs must not become hidden persistence for all discarded domains.

## Retention

Candidates expire 30 days after their last relevant observation unless explicitly protected. The period is configurable and applies equally to medium and high priorities. Clean up at collection startup and periodically during execution. Maintain referential integrity when deleting candidates and dependent evidence. Experimental samples are not deleted by this policy. Checkpoints and statistics must not be mistaken for candidates and deleted; their specific policies remain pending.

Candidate protection and manual export allow important findings to be retained. Do not equate expiration with immediate physical recovery of SQLite disk space. Compaction policies and numerical storage limits remain undefined.

## Reliability and portability

Use transactions and batched writes, evaluate/use WAL to enable concurrent queries, and handle shutdown appropriately. Recoverable checkpoints must advance consistently with processing, preventing pending entries from being marked complete. Real-time mode may explicitly skip downtime; do not confuse this decision with silent event loss.

Provide safe backup and restoration using SQLite-compatible mechanisms (do not arbitrarily copy an active WAL database). Keep code and default configuration in Git; keep investigation data, backups, personal configuration, and credentials outside the repository. Paths may follow XDG on Linux; final design is pending.
