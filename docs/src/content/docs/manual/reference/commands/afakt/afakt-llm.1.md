---
type: CLI Reference
title: afakt-llm(1)
sidebar:
  label: afakt llm
  order: 1.4
description: Manage how afakt reaches LLM providers.
tags: [afakt, cli, secrets]
status: stable
updated: "2026-12-25"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-25T00:22:11Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-llm(1)

## Name

afakt-llm - manage access to LLM providers

## Synopsis

```text
afakt llm profile create LLM-PROVIDER NAME [--secret SECRET]
```

## Description

These commands manage what afakt uses to reach a large language model (LLM) provider, such as your Claude subscription. They need a running [`afakt server`](afakt-server-start.1.md) on the same computer.

## Commands

[`afakt llm profile`](afakt-llm-profile.1.md)
: Manage LLM profiles.

## See also

[afakt(1)](afakt.1.md), [afakt-llm-profile(1)](afakt-llm-profile.1.md)
