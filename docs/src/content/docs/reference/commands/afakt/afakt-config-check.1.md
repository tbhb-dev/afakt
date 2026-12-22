---
type: CLI Reference
title: afakt-config-check(1)
sidebar:
  label: afakt config check
  order: 1.3
description: Check configuration files without starting anything.
tags: [afakt, cli, configuration]
status: stable
updated: "2026-12-22"
generated:
  - role: generated
    harness: claude-code:2.1.354
    model: anthropic:claude-opus-5-6
    surface: cli
    at: "2026-12-22T17:10:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-config-check(1)

## Name

afakt-config-check - check configuration files without starting anything

## Synopsis

```text
afakt config check
```

## Description

This command isn't available yet. It prints an error and exits with status 1, without reading any files. That status says nothing about whether your configuration is right.

The server and worker check their configuration when they start.

## Exit status

`1`
: Every call fails, because the command isn't available yet.

## See also

[afakt-config(1)](afakt-config.1.md), [afakt.toml(5)](afakt.toml.5.md)
