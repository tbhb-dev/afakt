---
type: Index
title: Engineering guides
sidebar:
  label: Overview
description: How to follow the engineering rules, with commands, steps, and examples.
tags: [afakt, engineering]
status: stable
updated: "2026-12-24"
---

# Engineering guides

The [rules](/knowledge/engineering/rules/) say what to do and how to verify it. A guide explains how, where a rule needs more than a sentence.

- [How to check fault handling](fault-handling.md): which automatic check each rule gets, and what stays with a reviewer.
- [How to confirm rules](rules.md): what the page of rule drafts shows, and how the maintainer confirms it.
- [How to check Go code](go.md): which checks read which code, and how to lint only your changed packages.
- [How to test Go code](go-testing.md): properties, real boundaries, time, and coverage.
- [How to measure TypeScript bundles](typescript-performance.md): the byte budgets, and how to compare a change with them.
- [How to avoid repeated work](efficiency.md): code that breaks the efficiency rules, and how to fix it.
- [How to check telemetry](observability.md): the automatic checks that the observability rules get later.
- [How to name the unit of a database column](database.md): suffixes for durations, sizes, money, and other numbers.
- [Configuration folders and environment names](configuration.md): the layers and folders, with every variable that afakt reads.
- [How to check for secrets](security.md): what each scan reads, and what to do after a push with a secret.

Dependencies and releases:

- [Dependencies](dependencies.md): which rules apply to which dependency, and what counts as evidence.
- [Releases and versioning](releases-and-versioning.md): reproducible builds, and the output of `version-check`.
- [How to handle a known vulnerability](vulnerabilities.md): the deadline for each case, and how to look a version up.

Pages, records, and commits:

- [Commit identity](commit-identity.md): the trailers of an agent's commit, and the program that checks them.
- [Content types](content-types.md): checks and an index for design documents.
- [Decision records](decision-records.md): their place, sections, and frontmatter.
- [Frontmatter reference](frontmatter.md): each field and its values.
- [Markdown links](markdown-links.md): what the link checks look at.
- [Page and record relations](relations.md): every relation and its direction.
- [Required files](required-files.md): the baseline manifest and its checker.
- [Review severity and finding ids](review-severity.md): how to rate and number a finding.
