---
type: Guide
title: How to handle a known vulnerability
description: The deadline for each case, how to look a version up, and where the deadlines come from.
x-afakt-id: 01mamffkd6f9w8s4cj10nbj5hd
x-afakt-guide-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T16:52:21Z"
  x-afakt-contributors:
    - role: generated
      harness: codex:0.171.0
      model: openai:gpt-6.3-astra
      surface: exec
      session: sha-256-64:2b07a329f38533b4
      at: "2026-12-23T23:10:49Z"
---

# How to handle a known vulnerability

<!-- cspell:words CISA vulnrichment govulncheck containerd -->

The [rules for known vulnerabilities](../../../../../rules/engineering/vulnerabilities.yaml) say what to do with a finding. This page says how much time there is, and how to find out.

## Deadlines

Take the first row that fits:

| Case | Deadline |
| --- | --- |
| Attackers already use it: it's in the [catalog of known exploited vulnerabilities](https://www.cisa.gov/known-exploited-vulnerabilities-catalog), and afakt has the package | 1 day |
| Hostile input reaches the vulnerable code, and attackers can automate the attack or gain total control | 2 days |
| Hostile input reaches the vulnerable code | 7 days |
| Hostile input doesn't reach it | 14 days |

- **Days** are calendar days. The first scan or [report](../../../../../../../SECURITY.md) that shows the finding starts the count. If a finding moves to a stricter row, the days of that row start on the day it moves. The earlier of the two dates counts.
- **Hostile input** is anything that a workload, an image, a registry, or a stranger on the network can shape.
- **It reaches the code** unless someone shows why it can't, such as a build without the code, or code that nothing calls. A trace by `govulncheck` helps for Go code that afakt compiles. It says nothing about a separate program in the guest, such as `containerd`.
- **Automated** and **total control** come from the fields `Automatable` and `Technical Impact` in the federal [`vulnrichment`](https://github.com/cisagov/vulnrichment) data. Without a value, assume total control and no automation, as the federal directive does.

## Look a version up

Look versions up in [OSV](https://osv.dev/). For an Alpine package, look up the upstream project too, because Alpine's data lists only the flaws that Alpine has fixed.

Security updates skip the wait for new releases (`dependencies-004`).

## Source of the deadlines

The federal [directive on security updates](https://www.cisa.gov/news-events/directives/bod-26-04-prioritizing-security-updates-based-risk) uses the same cases, with deadlines from 3 days to the next upgrade. One of its criteria is a system's exposure to the public internet, which says little about afakt. Hostile input takes its place here.

| Case | afakt | Directive |
| --- | --- | --- |
| Attackers already use it | 1 day | 3 to 14 days |
| Input reaches it, and attackers can automate the attack or gain total control | 2 days | 3 to 14 days |
| Input reaches it | 7 days | 60 days |
| Input doesn't reach it | 14 days | 60 days, or the next upgrade |
