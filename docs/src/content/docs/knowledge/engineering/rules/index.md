---
type: Index
title: afakt standards
sidebar:
  label: Overview
description: The rules every change to afakt follows, and how each rule is checked.
tags: [afakt, standards]
status: draft
updated: "2026-12-18"
generated:
  - role: generated
    harness: claude-code:2.1.351
    model: anthropic:claude-opus-5-5
    surface: cli
    at: "2026-12-17T18:10:00Z"
---

The standards are the rules a change to afakt follows. Each standard states its rules with a level, a reason and the check that enforces it, as the [standard for writing standards](standards.md) describes.

- Languages: [Go](go/index.md), [Python](python/index.md), [TypeScript](typescript/index.md) and [shell](shell.md), each with standards for layout, boundaries, testing, security, performance and observability.
- Repository: [Bazel](bazel.md), [required files](required-files.md), [dependencies](dependencies.md), [naming](naming.md), [commit identity](commit-identity.md) and [releases and versioning](releases-and-versioning.md).
- Documents: [frontmatter](frontmatter.md), [content types](content-types.md), [Markdown links](markdown-links.md) and [decision records](decision-records.md).
- Behavior: [configuration](configuration.md), [errors and exit codes](errors-and-exit-codes.md), [fault handling](fault-handling.md), [observability](observability.md), [security](security.md), [time](time.md) and the command-line experience for [people](../../design/rules/ux-cli-human.md) and [agents](../../design/rules/ux-cli-agent.md).
