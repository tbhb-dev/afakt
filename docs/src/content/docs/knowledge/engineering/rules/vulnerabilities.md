---
type: Standard
id: vulnerabilities
practice: software-development
title: Known vulnerabilities standard
description: Deadlines for fixing known vulnerabilities, and what to do without a fix.
status: draft
owner: tools
updated: "2026-12-23"
generated:
  - role: generated
    harness: codex:0.171.0
    model: openai:gpt-6.3-astra
    surface: exec
    session: sha-256-64:2b07a329f38533b4
    at: "2026-12-23T23:10:49Z"
---

# Known vulnerabilities standard

<!-- cspell:words CISA vulnrichment govulncheck containerd -->

## Purpose

This standard sets how fast to fix a known vulnerability, and what to do when a fix doesn't exist yet. The deadlines are for the operator's own use, and they aren't a promise to anyone else.

## Scope

This standard applies to all software that afakt runs or builds with. That includes indirect dependencies, the system packages and kernel of the guest images, toolchains, CI actions, and afakt's own code.

A finding is one vulnerability in one component. OSV lists its other names as `aliases`, and they all count as the same finding.

Take the first row that fits:

| Case | Deadline |
| --- | --- |
| Attackers already use it: it's in the [catalog of known exploited vulnerabilities](https://www.cisa.gov/known-exploited-vulnerabilities-catalog), and afakt has the package | 1 day |
| Hostile input reaches the vulnerable code, and attackers can automate the attack or gain total control | 2 days |
| Hostile input reaches the vulnerable code | 7 days |
| Hostile input doesn't reach it | 14 days |

- **Days** are calendar days. The first scan or report that shows the finding starts the count. If a finding moves to a stricter row, the days of that row start on the day it moves. The earlier of the two dates counts.
- **Hostile input** is anything that a workload, an image, a registry, or a stranger on the network can shape.
- **It reaches the code** unless someone shows why it can't, such as a build without the code, or code that nothing calls. A trace by `govulncheck` helps for Go code that afakt compiles. It says nothing about a separate program in the guest, such as `containerd`.
- **Automated** and **total control** come from the fields `Automatable` and `Technical Impact` in the federal [`vulnrichment`](https://github.com/cisagov/vulnrichment) data. Without a value, assume total control and no automation, as the federal directive does.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `vulnerabilities-001` | `must` | Scan everything in scope at least once a day. | A finding can leave one day to act. | Pull request review of the scan jobs |
| `vulnerabilities-002` | `must` | Open one issue for each finding, with its case, the evidence, and the due date. | The next person can check the decision without repeating the work. | Review of the issue |
| `vulnerabilities-003` | `must` | Fix the finding by its deadline in each place that has the component. | A merged update doesn't help a guest image that still has the old package. | Review of the issue before it closes |
| `vulnerabilities-004` | `must` | Without a fix, block the input, turn the part off, patch the vendored copy, or replace the component by the same deadline. | An attacker doesn't wait for the release. | Review of the issue before it closes |
| `vulnerabilities-005` | `must` | Only the operator accepts a risk. Record the reason and an end date under Exceptions. | The operator bears the loss. | Pull request review |
| `vulnerabilities-006` | `must` | Fail a pull request only for a vulnerability that it brings in. | A new advisory would otherwise stop work that has nothing to do with it. | Pull request review of the scan jobs |
| `vulnerabilities-007` | `must` | Don't publish a release with an overdue finding. | A release puts the flaw on more machines. | Release review |
| `vulnerabilities-008` | `must` | If attackers already use the flaw and afakt ran the code, look for signs of an attack before replacing it, and write down what you checked. | A patch doesn't undo what an attacker did. | Review of the issue before it closes |
| `vulnerabilities-009` | `must` | Quiet a scan only through an entry for that one finding. Give it a reason and an end date. | Code that nothing calls today can get a caller. | Pull request review |

**Retired IDs (never reused):** none.

## How it's checked

By review, because no job does it yet:

- **Scans:** no job scans afakt's own lock files (tbhb-dev/afakt#948), and none scans the guest images and their kernel (tbhb-dev/afakt#963). Until then, look versions up in [OSV](https://osv.dev/). For an Alpine package, look up the upstream project too, because Alpine's data lists only the flaws that Alpine has fixed.
- **Due dates:** the catalog, `vulnrichment`, and OSV are public data. A job can work out everything from them except whether hostile input reaches the code.
- **Quieting a scan:** use `osv-scanner.toml`. Each `[[IgnoredVulns]]` entry has an `id`, a `reason`, and an `effectiveUntil` date.

Security updates skip the wait for new releases (`dependencies-004`).

### Source of the deadlines

The federal [directive on security updates](https://www.cisa.gov/news-events/directives/bod-26-04-prioritizing-security-updates-based-risk) uses the same cases, with deadlines from 3 days to the next upgrade. One of its criteria is a system's exposure to the public internet, which says little about afakt. Hostile input takes its place here.

| Case | afakt | Directive |
| --- | --- | --- |
| Attackers already use it | 1 day | 3 to 14 days |
| Input reaches it, and attackers can automate the attack or gain total control | 2 days | 3 to 14 days |
| Input reaches it | 7 days | 60 days |
| Input doesn't reach it | 14 days | 60 days, or the next upgrade |

## Exceptions

This standard has no exceptions.

## Related

- [How to report a flaw in afakt](../../../../../../../SECURITY.md)
- [Dependencies standard](dependencies.md)
- [Security standard](security.md)
- [Vulnerability controls of the OpenSSF Baseline](https://baseline.openssf.org/versions/2026-08-28)
