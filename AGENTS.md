# Agent instructions

## Scope and autonomy

- Work on one module at a time by default. Limit implementation, context gathering, testing, and documentation to the affected module. Inspect other modules only when necessary to understand dependencies or integration contracts. Obtain approval before expanding the implementation scope.

- Read the relevant code and documentation before editing. Follow the approved scope and architecture.
- Make routine implementation decisions autonomously. Challenge questionable decisions with concrete alternatives, but obtain approval before changing scope, architecture, public contracts, or introducing significant dependencies.
- Fix directly related issues when necessary. Do not refactor unrelated modules, implement future features, or overwrite unrelated user changes.
- Commit, push, merge, or delete branches only when explicitly requested.

## Implementation

- Prefer the simplest maintainable solution. Reuse existing code and the Go standard library where appropriate.
- Keep collection, detection, classification, storage, and CLI responsibilities separate. Modularity does not justify excessive fragmentation or premature abstractions.
- Preserve local, manual operation, portability, bounded resource use, and Unix-friendly CLI behavior.
- Treat external data as untrusted. Do not introduce unnecessary privileges, inbound services, or sensitive data into Git.
- Do not present placeholders, mocks, or incomplete functionality as finished work.

## Upstream collector

- Preserve the CertStream collection core, protocol support, concurrency, retries, checkpoints, and recovery unless a justified change requires otherwise.
- Inspect dependencies before removing upstream components; verify affected collection behavior.
- Keep upstream attribution and licenses intact. Record meaningful upstream modifications and the pinned upstream revision.
- Keep the detector independent of collector-specific internals so the collector can be replaced if measurements justify it.

## Documentation

Keep documentation and code aligned in the same change. Read and update only relevant documents:

| Document | Responsibility |
|---|---|
| docs/SCOPE.md | Approved scope and requirements |
| docs/ARCHITECTURE.md | Architecture and module boundaries |
| docs/DETECTION.md | Detection rules and classification |
| docs/STORAGE.md | Persistence and retention |
| docs/CLI.md | Commands, outputs and configuration |
| docs/EXPERIMENTATION.md | Experiments, metrics and evaluation |
| docs/OPERATIONS.md | Operation, security and distribution |
| docs/ROADMAP.md | Development status and pending decisions |

- Keep repository documentation, code identifiers, comments, CLI messages, and commit messages in English.
- Update affected documentation directly when it becomes outdated. Keep the README brief.
- Do not rewrite approved requirements to justify conflicting code; report the conflict and seek approval.
- Distinguish implemented behavior, approved requirements, proposals, and measured results. Avoid redundant reports, audits, and temporary documentation.

## Validation and experimentation

- Run only tests and checks relevant to the change and proportional to its risk. Use focused unit tests for rules and targeted integration tests for affected component boundaries.
- For documentation-only changes, check affected content and links; do not run unrelated builds or test suites.
- Do not perform large live CT captures for minor changes. Use bounded, reproducible samples where appropriate.
- Keep experimental samples and results separate from operational data. Do not persist low-priority candidates during normal operation.
- Justify changes to rules, weights, and thresholds. Compare strategies using equivalent samples and conditions.
- Measure before optimizing; distinguish hypotheses and estimates from measured improvements.
- Never claim a check passed if it was not performed.

## Workflow and reporting

1. Understand the task, relevant code, and approved constraints.
2. Implement the smallest sufficient change.
3. Run relevant validation and update affected documentation.
4. Briefly report changes, relevant files, checks performed or omitted, and unresolved issues or decisions requiring approval.

Avoid unnecessary planning, overengineering, redundant verification, and lengthy reports. Prioritize effective progress without sacrificing correctness or security.


## Internal documentation

- Store internal research, experimental results, and technical reports under `docs/internal/`.
- Use the `research/`, `experiments/`, and `reports/` subdirectories only when necessary.
- Transfer relevant and lasting findings to the corresponding official documentation.
- Avoid duplicating official documentation or generating reports for trivial changes.
- Never force-add internal documentation to Git.
