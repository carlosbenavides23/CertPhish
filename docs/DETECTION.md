# Detection and classification

## Hybrid mode

Combine targeted detection of monitored organizations (including Nicaraguan organizations if configured) with general detection of suspicious patterns without a known brand. No isolated weak signal should imply confirmed phishing. A definitive brand catalog has not yet been established; verify official domains before inclusion.

## Signal families

| Family | Candidate signals | Considerations |
|---|---|---|
| Lexical | Spelling similarity to brands, visually similar characters, misleading subdomains, brand names combined with authentication terms. | Relevant signals; normalize IDN/Punycode and distinguish registrable domains from subdomains. |
| Weak lexical | Words such as login, verify, secure, wallet; length, numerous subdomains, random names, or Punycode. | Common on legitimate websites; do not justify high priority alone. |
| Identity | Brand use outside official domains, name variants and inconsistencies. | Compare against a configurable organization catalog; do not confuse text matches with ownership. |
| Temporal | Recent registration (e.g., 24 hours or one week), first known CT appearance, first local observation, precertificates. | Novelty alone does not equal risk. Distinguish dates clearly; record unknown when data is unavailable. |
| Certificate | Related SAN names, multiple impersonated brands within a certificate, matches to known campaigns, issuance patterns. | CA and validity duration are context; do not penalize free certificates or Let's Encrypt alone. |
| Infrastructure | IPs or nameservers associated with campaigns, reputation, relationships between candidates. | Requires selective enrichment; shared infrastructure may be legitimate. |
| Intelligence | Matches against verified phishing sources. | Strong evidence when relevant; avoid circularity when evaluating against the same source as ground truth. |
| Risk-reducing signals | Verified official domain, legitimate history, verified corporate infrastructure. | Reduce suspicion; do not provide absolute exemption against compromise of legitimate websites. |

Certificate names and validity dates do not substitute for actual domain registration dates. First local observation does not prove first global appearance. Record the source and date of each piece of evidence. If an external query fails, distinguish unknown data from a negative signal.

## Stages

1. Normalize and extract names from the CT event; interpret entry type and relevant metadata.
2. Apply inexpensive in-memory rules, avoid duplicate work, and preselect candidates.
3. Enrich only preselected candidates. Calibrate the initial filter to avoid unnecessarily sacrificing coverage.
4. Combine evidence and classify; produce all priorities for the corresponding consumer to apply persistence policy.

The first iteration will prioritize lexical, temporal, identity, and certificate rules. Actual registration age requires RDAP or another appropriate source; do not invent it from certificate dates. DNS, reputation, and campaign correlation will be incorporated selectively according to measured benefit.

## Priorities

| Level | Definition | Persistence |
|---|---|---|
| Low | Weak, isolated, or insufficient evidence. | No |
| Medium | Several suspicious signals or one strong signal requiring corroboration. | Yes |
| High | Strong, convergent evidence warranting prioritized review. | Yes |

Keep risk and novelty as separate indicators to encourage early investigation without confusing novelty with maliciousness. Scores must be explainable and must not be presented as probabilities. Avoid repeatedly adding signals representing the same phenomenon.

## Assessment completeness

Task 3.1 approves priority and completeness as independent dimensions. Incomplete analysis must not automatically assign low priority or imply that a candidate is benign. Preserve findings sufficient to support medium or high priority even when other analysis is unfinished. If the available evidence does not support a priority, report that limitation explicitly rather than using low as a default for missing work; the concrete representation remains pending.

Coverage must describe what was evaluated and what remains unexamined; completeness must make unfinished analysis visible. Invalid names are nonfatal diagnostics, and an event without valid candidates has an explicit event-level outcome. These states must not be conflated with a fully evaluated domain yielding low priority. Risk and novelty remain separate: missing history or a first local observation is not a risk conclusion.

The [architectural contract](ARCHITECTURE.md#detection-contracts--task-31) defines input, output and synchronous delivery boundaries. Algorithms, correlation handling, scoring parameters, normalization, alias scopes and exceptions remain subject to their later task decisions. Task 3.1 does not approve the illustrative weights below.

## Configurable rules

Implement each rule as a code module with a stable identifier and external parameters (enabled state, weight, and settings). Establish thresholds through experimentation. The following values are illustrative only: brand similarity +30, recent registration +20, authentication words +10, deceptive characters +25, suspicious infrastructure +30, verified official domain −50; medium threshold 35 and high threshold 70. These are not approved production defaults.

Store applied signals and detector/configuration versions to explain results. Proposed profiles: balanced, strict, sensitive, and custom. These are configurations of the same engine, not separate algorithms; calibration remains pending.

## Investigation states

Pending, under investigation, confirmed phishing, false positive, and inconclusive. These are independent of priority. A high-priority candidate may be a false positive. Confirmation requires additional evidence or human review; CertPhish will not deeply inspect web pages in its first version. False positives retained under the retention policy help refine rules.

## Campaign correlation

As a later extension, relate candidates through temporal, SAN, or infrastructure matches when independent evidence exists. Do not assume domains sharing an IP or provider belong to the same campaign. Do not introduce a graph engine without demonstrated need.
