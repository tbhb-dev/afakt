---
type: CLI Reference
title: afakt-next-auth-token-list(1)
description: List sign-in tokens.
sidebar:
  label: afakt-next auth token list
  order: 6.12
tags: [afakt, cli]
status: draft
generated:
  - role: generated
    harness: codex
    model: openai:gpt-6
    at: "2027-01-01T18:44:00Z"
x-afakt-paths:
  - internal/modules/identity/internal/cli/afakt/auth/token/list/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-next-auth-token-list(1)

## Name

afakt-next-auth-token-list - list sign-in tokens

## Synopsis

```text
afakt-next auth token list [--socket PATH] [--json]
```

## Description

The list shows each token's ID, its expiry, and the sign-in ID and computer name if somebody used it. JSON output has `schema_version` and a `tokens` array of the same records.

Run the command on the server's computer. Use `--socket PATH` or `AFAKT_NEXT_SOCKET` to name the server's Unix socket.

## Exit status

`0`
: The command succeeded, or you asked for help.

`1`
: The command failed.

`2`
: You interrupted the command.
