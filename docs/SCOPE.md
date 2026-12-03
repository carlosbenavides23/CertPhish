# Scope and requirements

Status: initial design approved on December 3, 2026. Technical proposals that have not been finalized are identified as such.

## Problem

Manual phishing discovery faces two obstacles: discovery sources are fragmented, and most observed domains are legitimate. CertPhish aims to reduce the volume of candidates requiring human review without unnecessarily missing relevant threats.

Certificate Transparency provides public information about certificates and precertificates. It enables early observation of domain names, sometimes before a website is operational. It is not a source of truth about phishing: a certificate does not prove that a page exists, that a domain is new, or that it is malicious. It also does not provide full URL paths, so it does not adequately cover phishing hosted on compromised legitimate domains.

## Identity

| Item | Decision |
|---|---|
| Project and repository | CertPhish |
| Package | certphish |
| Executable | ctph |
| Language | Go |
| Initial platform | Local Linux, without exclusive dependence on Fedora |
| Planned license | MIT, preserving original attributions and licenses |

## Functional requirements

- Collect certificates and precertificates from public CT logs through an autonomous collector based on certstream-server-go, without relying on a public CertStream instance.
- Normalize and deduplicate events; evaluate domains through hybrid detection: general rules and targeted detection for configured brands and organizations.
- Classify candidates as low, medium, or high priority. Priority expresses the need for investigation, not a statistical probability or confirmation of phishing.
- Discard low-priority candidates without persisting individual records during normal operation. Persist medium and high priorities with explainable evidence.
- Query results even when the collector is stopped. Track investigation states independently of priority.
- Start and stop manually; do not start automatically with the operating system.
- Configure criteria, weights, and thresholds without recompiling; experiment with reproducible samples in a separate mode.
- Retain candidates for 30 days by default, measured from the last observation, with configurable retention and protection for selected records.
- Support export, backup, restoration, and migration to another installation.

## Non-functional requirements

Modularity, portability, reproducibility, efficient CPU/RAM/network/disk usage, fault tolerance, and security. The interface must support agents, scripts, and Unix composition. Microservices and additional infrastructure are not justified. Pin dependencies and build tooling; distribute binaries through GitHub Releases.

## Initial exclusions

- Implementing a CT collector from scratch unless measurable reasons arise later.
- GUI, TUI, web dashboard, cloud infrastructure, and remote databases.
- AI or machine learning, complex plugin engines, and custom rule languages.
- Deep web page analysis, JavaScript execution, forms, or screenshots. These belong to a separate future project, Soral.
- Dependence on urlscan.io or urlscanx. urlscanx is a separate tool based on urlscan.io.
- Automatically confirming phishing solely from CT signals.

## Success criteria

Produce useful candidates for investigation in manageable volumes, measure noise reduction and coverage on labeled samples, maintain reasonably reliable collection, and enable reinstallation without manually reconfiguring the entire infrastructure. Quantitative targets will be established after observing actual behavior.
