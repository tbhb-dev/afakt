---
type: Index
title: afakt standards
sidebar:
  label: Overview
description: The rules every change to afakt follows, and how each rule is checked.
tags: [afakt, standards]
status: draft
updated: "2026-12-23"
generated:
  - role: generated
    harness: codex:0.171.0
    model: openai:gpt-6.3-astra
    surface: exec
    session: sha-256-64:2b07a329f38533b4
    at: "2026-12-23T23:07:57Z"
---

The standards are the rules a change to afakt follows. Each standard states its rules with a level, a reason and the check that enforces it, as the [standard for writing standards](standards.md) describes.

- Languages: [Go](go/index.md), [Python](python/index.md), [TypeScript](typescript/index.md) and [shell](shell.md), each with standards for layout, boundaries, testing, security, performance and observability.
- Repository: [Bazel](bazel.md), [required files](required-files.md), [dependencies](dependencies.md), [naming](naming.md), [commit identity](commit-identity.md) and [releases and versioning](releases-and-versioning.md).
- Documents: [frontmatter](frontmatter.md), [content types](content-types.md), [Markdown links](markdown-links.md) and [decision records](decision-records.md).
- Behavior: [configuration](configuration.md), [errors and exit codes](errors-and-exit-codes.md), [fault handling](fault-handling.md), [observability](observability.md), [security](security.md), [known vulnerabilities](vulnerabilities.md), [time](time.md) and the command-line experience for [people](../../design/rules/ux-cli-human.md) and [agents](../../design/rules/ux-cli-agent.md).
