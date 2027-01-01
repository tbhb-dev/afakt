---
type: CLI Reference
title: afakt-next-auth-list(1)
description: List sign-ins.
sidebar:
  label: afakt-next auth list
  order: 6.01
tags: [afakt, cli]
status: draft
generated:
  - role: generated
    harness: codex
    model: openai:gpt-6
    at: "2027-01-01T18:44:00Z"
x-afakt-paths:
  - internal/modules/identity/internal/cli/afakt/auth/list/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-next-auth-list(1)

## Name

afakt-next-auth-list - list sign-ins

## Synopsis

```text
afakt-next auth list [--socket PATH] [--json]
```

## Description

The list shows the sign-in ID, computer name, sign-in time, and certificate expiry when available. JSON output has `schema_version` and a `sessions` array of the same records.

When the list is empty, human output says `No sign-ins.` on standard error. With `--json`, the `sessions` array is empty.

Run the command on the server's computer. Use `--socket PATH` or `AFAKT_NEXT_SOCKET` to name the server's Unix socket.

## Exit status

`0`
: The command succeeded, or you asked for help.

`1`
: The command failed.

`2`
: You interrupted the command.
