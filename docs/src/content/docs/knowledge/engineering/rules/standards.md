---
type: Standard
id: standards
practice: software-development
title: Standard for writing standards
description: Specify how to write rules that authors can follow and reviewers can check.
status: active
owner: tools
updated: "2026-12-24"
generated:
  - role: generated
    harness: codex:0.171.0
    model: openai:gpt-6.3-astra
    surface: exec
    session: sha-256-64:2b07a329f38533b4
    at: "2026-12-23T23:07:57Z"
---

# Standard for writing standards

## Purpose

Use this standard to write rules that authors can follow and reviewers can check. Stable rule IDs let a check, review, or exception refer to the same rule as its wording evolves.

## Scope

This standard applies to new and revised standards in `docs/src/content/docs/knowledge/engineering/rules/` and `docs/src/content/docs/knowledge/design/rules/`, including this page.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `standards-001` | `must` | Use the six section headings on this page in the same order. | Readers can find the same information in the same place on each page. | Pull request review |
| `standards-002` | `must` | Assign each rule a unique ID in the form `<standard-id>-NNN`, where `NNN` is a three-digit number. | A reference identifies one rule within the standards collection. | Pull request review |
| `standards-003` | `must` | Reserve a rule ID for the same rule throughout the standard's history. | An existing reference keeps its meaning when a rule changes or retires. | `@afakt_rules//docs:pytest_test` (`check_docs.py` rejects a retired ID) and pull request review against the previous version |
| `standards-004` | `must` | Write each rule as one checkable statement. | A reviewer can give each obligation its own verdict. | Pull request review |
| `standards-005` | `must` | Give each rule a level of `must` or `should`. | The level tells readers whether the rule is mandatory or recommended. | Pull request review |
| `standards-006` | `must` | Give each rule a reason for the obligation it states. | Readers can judge whether a proposed change preserves the rule's purpose. | Pull request review |
| `standards-007` | `must` | Identify the check or review that verifies each rule in its `enforced_by` field. | Authors can find the check and see what evidence to provide. | `@afakt_rules//docs:pytest_test` (`check_docs.py` rejects an empty `enforced_by`, a prose-only rule, and an unknown check) |
| `standards-008` | `must` | Record an inline exception as `ast-grep-ignore: <rule-id> -- <reason>`. | A reader can trace each departure to one rule and the reason for it. | `@afakt_rules//docs:pytest_test` (`check_docs.py` rejects an inline exception that omits the rule ID or the reason) |

## How it's checked

Reviewers check each standard against this page. Keep a rule's ID when revising its wording. If a revision replaces the original obligation with a different one, assign a new ID and retire the old one. List retired IDs under **Retired IDs (never reused)** at the end of the Rules section. The checker rejects a rule that uses one.

For an automated check, put the test target or lint rule in `enforced_by`. For a manual check, cite the review that performs it. A rule that names neither is prose-only and fails the check. When the checker receives the list of automated checks, it also rejects a rule that cites a check outside the list.

## Exceptions

A `must` rule requires compliance unless an applicable exception allows a departure. A `should` rule allows a departure when the author explains the reason. Record each exception under Exceptions with its rule ID, scope, and reason. If a standard has no exceptions, state that here.

This standard has no exceptions.

## Related

### Repository conventions

- [Commit identity](commit-identity.md)
- [Content types](content-types.md)
- [Decision records](decision-records.md)
- [Frontmatter reference](frontmatter.md)
- [Markdown links](markdown-links.md)
- [Required files](required-files.md)
- [Review severity and finding ids](review-severity.md)
- [Temporary files](temporary-files.md)

### General

- [Bazel standard](bazel.md)
- [Configuration standard](configuration.md)
- [Data formats standard](data-formats.md)
- [Database schema standard](database.md)
- [Dependencies standard](dependencies.md)
- [Efficiency standard](efficiency.md)
- [Errors and exit codes standard](errors-and-exit-codes.md)
- [Fault handling standard](fault-handling.md)
- [Known vulnerabilities standard](vulnerabilities.md)
- [Language choice standard](language-choice.md)
- [Naming standard](naming.md)
- [Observability standard](observability.md)
- [Releases and versioning standard](releases-and-versioning.md)
- [Security standard](security.md)
- [Shell standard](../../../../../rules/engineering/shell.yaml)
- [Time standard](time.md)

### Go

- [Go boundaries standard](go/boundaries.md)
- [Go command-line tool standard](go/cli.md)
- [Go layout standard](go/layout.md)
- [Go observability standard](go/observability.md)
- [Go performance standard](go/performance.md)
- [Go security standard](go/security.md)
- [Go service standard](go/service.md)
- [Go testing standard](go/testing.md)
- [Go standard](go/index.md)

### Python

- [Python boundaries standard](python/boundaries.md)
- [Python command-line tool standard](python/cli.md)
- [Python layout and build standard](python/layout.md)
- [Python observability standard](python/observability.md)
- [Python performance standard](python/performance.md)
- [Python security standard](python/security.md)
- [Python testing standard](python/testing.md)
- [Python standard](python/index.md)

### TypeScript

- [TypeScript boundaries standard](typescript/boundaries.md)
- [TypeScript layout and build standard](typescript/layout.md)
- [TypeScript observability standard](typescript/observability.md)
- [TypeScript performance standard](typescript/performance.md)
- [TypeScript security standard](typescript/security.md)
- [TypeScript service standard](typescript/service.md)
- [TypeScript testing standard](typescript/testing.md)
- [TypeScript standard](typescript/index.md)

### Command-line interfaces

- [Command-line UX for agents](../../design/rules/ux-cli-agent.md)
- [Human command-line experience](../../design/rules/ux-cli-human.md)

### Web

- [Browser apps with a same-origin backend for frontend](web-bff.md)
- [Web standard](web.md)
