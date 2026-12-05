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

## Normalization and provenance — Task 3.2.2

Implemented in `internal/detection/`; detection rules and classification are not implemented. Policy `normalization-v1` uses an explicit strict UTS #46 nontransitional profile: MapForLookup, Transitional(false), StrictDomainName(true), ValidateLabels(true), CheckHyphens(true), CheckJoiners(true), BidiRule, VerifyDNSLength(true), RemoveLeadingDots(false). Each full lowercase ASCII base plus wildcard flag is a distinct identity. Validated Unicode, originals, occurrence positions and transformation facts are retained. ASCII/Unicode and original A-label round trips must agree; conversion errors never yield an identity. Similar-looking Unicode names remain distinct.

Accept case/width/IDNA compatibility mapping, the three IDNA alternate separators and one terminal root separator. Preserve mapping evidence, including characters ignored by IDNA. Only a whole leftmost ASCII `*` label is a wildcard; do not expand it. Length checks include the wildcard label: 63 octets per encoded label and 255 octets for the complete uncompressed DNS wire name. Single-label and suffix-only names/patterns are retained with unavailable registrable context.

Reject invalid UTF-8, controls/whitespace, empty labels, non-name syntax (URLs, ports, paths, email, escaping), IP literals, four entirely decimal labels, underscore names, malformed ACE and strict hyphen/IDNA violations. No trimming or extraction repairs input. This is a discovery hostname profile, not all possible DNS owner names or a registration-eligibility check. **Owner clarification:** the selected UTS #46 profile accepts emoji such as `😀.com` → `xn--e28h.com`; the earlier research fixture expecting rejection was incorrect. No separate emoji exclusion or visual-similarity transform is applied.

Only `Domains` admits candidates. Consolidate canonical equivalents within one event in first-occurrence order, preserving every retained admitted occurrence. SAN/CN metadata can annotate existing identities but cannot add candidates. Exact admitted spelling matches and canonical-equivalent metadata links remain distinguishable; a CN link does not prove separate CN admission or TLS authentication. Missing, present-empty, invalid and unexamined metadata are distinct through presence flags, entry records, diagnostics and coverage counts. Candidate-only names have unknown provenance. Event-local indexes avoid candidate-by-SAN cross products; returned mutable data is independently owned, with immutable strings shared only inside the owned result.

PSL uses both ICANN and PRIVATE on the base. Return effective suffix, available eTLD+1 and preceding subdomain labels without changing identity. `ICANN=false` means **private or unlisted**, including the implicit fallback; it is not precise section/recognition reporting. Do not infer ownership, registration, control, trust or an official-domain exception from a boundary. Wildcard-base context is not a concrete tenant observation.

| Provisional limits policy `provisional-v1` | Ceiling |
|---|---|
| Admitted occurrences / DNS SAN metadata entries | 4,096 each |
| Individual name/CN | 4 KiB |
| Total candidate bytes / combined metadata bytes | 4 MiB each |
| Retained textual evidence, including observation reference strings | 8 MiB |

Reject candidate processing before name conversion when candidate count/total bytes exceed the global limit. Skip only the affected metadata field on metadata count/byte excess; SAN is considered before CN for the shared metadata byte budget. Per-name excess is a resource diagnostic. On retained-text exhaustion, retain prior complete units, report the omitted remainder and keep provenance for retained candidates only when budget permits. Nothing is silently truncated. Coverage distinguishes examined valid/invalid/limited entries, unexamined entries, consolidation, empty admission and fully examined no-valid-candidate outcomes. Resource limits and cancellation make completeness false; no score or priority is assigned. These ceilings are fixed in this implementation, with no CLI/YAML controls; rejection rates and coverage effects remain unmeasured. Payload accounting does not claim an RSS bound or bound collector allocations already made.

### Dependency and data identity

| Component | Effective version/data |
|---|---|
| `golang.org/x/net` direct requirement | v0.52.0, Go 1.25.0 minimum |
| `golang.org/x/text` existing indirect requirement | v0.35.0 |
| IDNA and normalization/Bidi tables | Unicode 15.0.0 |
| Combined PSL snapshot | d6c92f1bbb7433e5db7b8405c25d4035fb8ff376, 2026-02-06T07:36:33Z |

Results include profile/policy/limits and dependency/data identifiers. No runtime list download occurs. Review identity/coverage differences before changing any pin or dataset. Stable x/net v0.53.0–v0.58.0 require upgrades of existing x/crypto, x/sys and x/text; v0.59.0–v0.63.0 additionally require Go 1.26.0. The compatible baseline was retained without changing other pins or go.sum.

The targeted Go advisory review found [GO-2026-5026](https://pkg.go.dev/vuln/GO-2026-5026), fixed in x/net v0.57.0: ASCII-only Punycode decoding. Original A-label validation explicitly rejects these values (`xn--example-.com`) and checks round trips. Existing x/text v0.35.0 is affected by [GO-2026-5970](https://pkg.go.dev/vuln/GO-2026-5970), an invalid-UTF-8 normalization loop; UTF-8 is validated before IDNA, whose decoded Punycode uses Go rune-to-string conversion. Regression tests cover both input preconditions. These are boundary mitigations, not patched libraries or a repository-wide security qualification; callers must use this normalizer rather than raw library conversion. Other x/net packages/advisories are outside this module's assessment.

The Go code is BSD-3-Clause with upstream LICENSE/PATENTS material; PSL data originates from the MPL-2.0 list and the tables contain Unicode-derived data. Preserve applicable upstream/data notices for distribution rather than relabeling them MIT. Precise PRIVATE/unlisted classification, newer data coverage, limit rejection rates and normalization costs on representative CT inputs remain future evaluation work. Selective checks and synthetic measurements are recorded in [Experimentation](EXPERIMENTATION.md#normalizer-validation--task-322).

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

The [architectural contract](ARCHITECTURE.md#detection-contracts--task-31) defines input, output and synchronous delivery boundaries. Rule algorithms, correlation handling, scoring parameters, alias scopes and exceptions remain subject to their later task decisions; the implemented normalization policy is specified above. Task 3.1 does not approve the illustrative weights below.

## Configurable rules

Implement each rule as a code module with a stable identifier and external parameters (enabled state, weight, and settings). Establish thresholds through experimentation. The following values are illustrative only: brand similarity +30, recent registration +20, authentication words +10, deceptive characters +25, suspicious infrastructure +30, verified official domain −50; medium threshold 35 and high threshold 70. These are not approved production defaults.

Store applied signals and detector/configuration versions to explain results. Proposed profiles: balanced, strict, sensitive, and custom. These are configurations of the same engine, not separate algorithms; calibration remains pending.

## Investigation states

Pending, under investigation, confirmed phishing, false positive, and inconclusive. These are independent of priority. A high-priority candidate may be a false positive. Confirmation requires additional evidence or human review; CertPhish will not deeply inspect web pages in its first version. False positives retained under the retention policy help refine rules.

## Campaign correlation

As a later extension, relate candidates through temporal, SAN, or infrastructure matches when independent evidence exists. Do not assume domains sharing an IP or provider belong to the same campaign. Do not introduce a graph engine without demonstrated need.
