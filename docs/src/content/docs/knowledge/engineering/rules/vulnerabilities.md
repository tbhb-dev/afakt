---
type: Standard
id: vulnerabilities
practice: software-development
title: Known vulnerabilities standard
description: How to decide what a known flaw affects, when to fix it, and when to stop a release.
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

<!-- cspell:words CISA KEV Vulnrichment SSVC OSPS FedRAMP OpenVEX CycloneDX govulncheck containerd -->

## Purpose

Use this standard to give each known flaw a due date and check that the fix reached every affected copy. **Proposed for operator review.** The deadlines, clock, review schedule and reporting commitments below are proposals.

## Scope

Count everything afakt runs, builds with or gives out. Include afakt's own code, direct and indirect dependencies, vendored copies, guest and base images, their system packages, the kernel, toolchains, build and test tools, and CI actions. Check the operator's machines and hosts as well as the files on `main`. A report counts even without a public advisory or a CVE number.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `vulnerabilities-001` | `must` | Check the full inventory against current advisories at least every 12 hours. | A new advisory can leave only a day to act. | Operator review of scan runs |
| `vulnerabilities-002` | `must` | Track each finding in one issue with the evidence and due date below. | Several names or copies can describe one problem. | Issue review |
| `vulnerabilities-003` | `must` | Fix or contain each finding by its deadline. | A missing patch leaves the operator at risk. | Operator review of the fix and running copies |
| `vulnerabilities-004` | `must` | Suppress a finding only with current proof that the affected code is absent. | An unused feature can become reachable. | Pull request review |
| `vulnerabilities-005` | `must` | Fail a pull request for findings it introduces or makes more urgent. | An advisory on unchanged code belongs to the scheduled scan. | Pull request review |
| `vulnerabilities-006` | `must` | Apply the release check below to each candidate before publishing it. | An overdue finding can survive a clean change. | Release review |
| `vulnerabilities-007` | `must` | Check for signs of compromise when afakt ran code with a known exploited flaw. | A patch can't undo earlier damage. | Operator review of the private record |
| `vulnerabilities-008` | `must` | Handle reports about afakt under the [private reporting policy](../../../../../../../SECURITY.md). | A reporter needs a contact and a time to expect an answer. | Operator review of private reports |

### Find and group the records

Schedule scans of `main`, the actual builds and deployed versions. Each run opens or updates an issue for every finding. Use the [Open Source Vulnerabilities database (OSV)](https://osv.dev/) to match the ecosystem, package and exact version against affected ranges. Check distribution releases and backports against the distributor's records. A documented fix in that exact build rules out the match. Treat an uncertain match as affected pending evidence. Include vendor notices, private reports and security findings from static analysis of afakt's own code. No severity score exempts a finding.

Group records for the same component by shared identifiers, following OSV `aliases` in both directions. Don't merge on `related` alone. Keep all versions and uses in one issue. Record the aliases, source links and dates, builds, first use, input paths, controls, case, clock start, due date and next action. Keep undisclosed reports and sensitive evidence private. Update the record when the code, deployment or advisory changes.

### Pick the first matching row

Check each copy separately. The earliest due date governs the issue until that copy is safe.

| Case | Due in calendar days |
| --- | --- |
| Any matching CVE appears in the Known Exploited Vulnerabilities (KEV) catalog | 1 |
| The package matches but the build omits the affected code | Next regular update, within 30 |
| Hostile input reaches the code and exploitation is automatable or the impact is total | 2 |
| Hostile input reaches the code in any other case | 7 |
| No hostile input reaches the code | 14 |

For the last row, fix by the next scheduled major upgrade or rebuild if it comes sooner. The package-only row covers upkeep of an unaffected build. It never applies to a copy that contains the code.

1. Match every Common Vulnerabilities and Exposures (CVE) identifier against `cveID` in [CISA's catalog JSON](https://www.cisa.gov/sites/default/files/feeds/known_exploited_vulnerabilities.json). No CVE or no match means no KEV listing. If the feed fails, retain known matches and treat unverified CVEs as listed until checked.
2. Check the shipped files, build settings and compiled symbols. A dependency in a lock file alone doesn't prove that the build includes the code. Only positive evidence of omission earns the package-only row.
3. Start at each boundary where a workload, image, registry, network peer or untrusted build input controls data or an action. Can it supply the value or trigger the operation that the advisory requires in this configuration? Include indirect paths through files, queues, tools and guest services. Authentication alone doesn't make a workload trusted. Record a path or, for **no**, the missing prerequisite or enforced barrier on every path. Count any unknown as **yes**. A local socket or an isolated guest can still receive hostile input.
4. For Go, a `govulncheck` source trace shows a possible call. Check who controls its inputs. A missing trace alone proves neither omission nor safety. Check each build's platform and tags, calls through reflection, tests and separately installed programs. A scan of afakt's module says nothing about a daemon in a guest image.
5. For each CVE, read the latest assessment from the Cybersecurity and Infrastructure Security Agency (CISA) in [Vulnrichment](https://github.com/cisagov/vulnrichment). Find the `SSVC` entry in CISA's added metrics and use the values in `options`. Use `Automatable: yes` when an attacker can repeat the attack automatically and `Technical Impact: total` for complete control. Default missing fields independently to **no** and **total**. With no assessment, use both defaults. Where aliases or equally recent records disagree, take the more urgent result.

### Set the clock

Day zero for a copy is the later of its first use and the first notice of the flaw. Use the earliest UTC date the affected version entered `main`, ran or shipped for first use. For notice take the earliest OSV `published` date across aliases, vendor publication, private report, local detection or KEV `dateAdded`. If history is missing, use the earliest documented evidence and flag the gap. Add the row's days to day zero. Finish by the end of that UTC date, including weekends.

Recalculate from the same start when facts change. A newly listed KEV can already be overdue. Act immediately in that case. A later fix, rescan, new alias or move to another affected version never restarts the clock. Record the old and new dates and why they changed.

### Fix or contain

Open security updates immediately under [dependencies-004](dependencies.md). The five-day wait doesn't apply. With no upstream fix, remove or disable the part, block all affected inputs, patch the vendored copy or replace the library. Verify the change in every affected build and running copy. A merged patch alone leaves deployed copies open.

Stop the clock for a copy when a check confirms removal, a fix or complete containment. For the package-only row, verify the update or removal. An existing limit on reachability earns the last row. Only a verified change that prevents all use of the flaw counts as containment. A partial barrier only changes the case. Keep containment work open, check the barrier on every run and replace it with a verified fix when available. If it fails, use the original start. Close the issue after every copy meets its obligation and any required compromise review finishes.

### Record an unaffected build

Keep one [OSV-Scanner configuration](https://google.github.io/osv-scanner/configuration/) beside the lock file. In `osv-scanner.toml`, give each `[[IgnoredVulns]]` entry the advisory `id`, a `reason` with the exact build, version, proof of omission and issue link, and an `effectiveUntil` date no later than the update deadline. Review on that date or any earlier change to the build, inputs or advisory. Drop the entry unless the proof still holds. Never suppress a KEV.

The scanner ignores aliases too. If an entry would hide another use, leave the raw scan intact and apply the decision only to the matching build during review. Recheck the unfiltered inventory for KEV and changed facts. Keep the update due even while the alert is quiet.

OpenVEX and CycloneDX can describe why a product is unaffected. The [Go checker](https://pkg.go.dev/golang.org/x/vuln/cmd/govulncheck) can write OpenVEX but doesn't read it as an exception list. OSV-Scanner reads the dated entry directly. Use that single record and review Go results separately. This choice leaves the OpenSSF requirement for a separate VEX document unmet.

### Check changes and releases

Compare the pull request's merge base and proposed result with the same advisory snapshot, build settings and rules. Use each revision's own settings where the change edits them. Block a new affected component or copy, a newly reachable path, a lost control or a shorter deadline caused by the change. Include changes that introduce a known flaw in afakt. An unchanged finding, even overdue, goes to the scheduled issue. Keep malicious dependency checks in force.

Before each release, repeat the full check on the exact candidate and its build inputs with fresh data. Hold the release if the check is incomplete, a finding lacks a decision, a KEV remains uncontained or an applicable finding is overdue without a verified fix or containment. Recheck after the fix. A release that removes the finding can pass. Never stop unrelated pull requests for a missed deadline.

### Check for earlier use

For any KEV that ran, start on discovery and record a verdict within one day, even if the operator accepts the risk or a fix already landed. Identify affected hosts, guests, jobs and run dates. Save relevant logs and build identifiers privately before replacing a copy when safe. Follow any catalog instructions and compare the available logs, process history and file changes with vendor indicators. Don't delay containment for evidence.

Record what the review covered, gaps and the result. Distinguish no signs found from insufficient evidence. For suspicious activity, isolate the affected copy, notify the operator privately and keep the evidence for incident response.

**Retired IDs (never reused):** none.

## How it's checked

The reviews in the table are manual. Reviewers reproduce the case and date from the issue, check both sides of a change and verify the deployed result. The [Go](go/security.md), [Python](python/security.md) and [TypeScript](typescript/layout.md) checks supply evidence where configured. The Go module scan checks for malware, retractions and deprecations. It doesn't check ordinary CVEs. The [workflow check](security.md) covers workflow mistakes. None of these checks assigns dates, compares findings across revisions or stops overdue releases. [Issue 948](https://github.com/tbhb-dev/afakt/issues/948) tracks missing scans of afakt's own lock files.

### Why these deadlines

[CISA's directive](https://www.cisa.gov/news-events/directives/bod-26-04-prioritizing-security-updates-based-risk) allows at least three days for KEVs and for its fastest exposed case. Use one and two days respectively. The other reachable case gets seven days against CISA's sixty. Without exposure, CISA allows sixty days or the next upgrade for a flaw outside KEV. The earlier upgrade limit above keeps that comparison even for a rebuild tomorrow.

[FedRAMP](https://www.fedramp.gov/2026/reference/vulnerability-detection-and-response/) gives its highest impact, likely exploitable, internet-facing cases four days in class B, two in C and twelve hours in D to reduce risk. The two-day proposal uses class C as a second reference. afakt doesn't assign federal service classes.

## Exceptions

Only the operator may accept residual risk under `vulnerabilities-003`, `vulnerabilities-005` or `vulnerabilities-006`. Record the operator's approval, rule, affected copies, reason, remaining risk, controls and UTC end date in the issue. Name any change or release it covers. Keep the original due date visible. At expiry, apply the checks immediately. An agent can't grant or extend approval. No exception hides a finding or excuses a missing scan.

## Related

- [Security standard](security.md)
- [Dependencies standard](dependencies.md)
- [CISA implementation guidance](https://www.cisa.gov/news-events/directives/bod-26-04-implementation-guidance-prioritizing-security-updates-based-risk)
- [OpenSSF Baseline, vulnerability management controls](https://baseline.openssf.org/versions/2026-08-28)
