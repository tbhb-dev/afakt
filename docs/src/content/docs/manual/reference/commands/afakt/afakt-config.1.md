---
type: CLI Reference
title: afakt-config(1)
sidebar:
  label: afakt config
  order: 1.1
description: Inspect the afakt configuration.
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

# afakt-config(1)

## Name

afakt-config - inspect the afakt configuration

## Synopsis

```text
afakt config show [KEY]
afakt config check
```

## Description

These commands are for looking at the settings in [afakt.toml(5)](afakt.toml.5.md). They aren't available yet: each one reports that and exits with status 1.

On its own, `afakt config` prints its help and exits with status 0.

## Commands

[`afakt config show`](afakt-config-show.1.md)
: Show configuration values and where they come from.

[`afakt config check`](afakt-config-check.1.md)
: Check configuration files without starting anything.

## See also

[afakt(1)](afakt.1.md), [afakt.toml(5)](afakt.toml.5.md)
