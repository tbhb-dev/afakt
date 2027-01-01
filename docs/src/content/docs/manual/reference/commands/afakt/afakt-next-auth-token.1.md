---
type: CLI Reference
title: afakt-next-auth-token(1)
description: Manage sign-in tokens.
sidebar:
  label: afakt-next auth token
  order: 6.1
tags: [afakt, cli]
status: draft
generated:
  - role: generated
    harness: codex
    model: openai:gpt-6
    at: "2027-01-01T18:44:00Z"
x-afakt-paths:
  - internal/modules/identity/internal/cli/afakt/auth/token/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-next-auth-token(1)

## Name

afakt-next-auth-token - manage sign-in tokens

## Synopsis

```text
afakt-next auth token [--help]
```

## Description

Use [`afakt-next auth token create`](afakt-next-auth-token-create.1.md) to issue a one-time sign-in token. Use [`afakt-next auth token list`](afakt-next-auth-token-list.1.md) to see tokens and [`afakt-next auth token delete`](afakt-next-auth-token-delete.1.md) to end an unused token.

Run the command on the server's computer. Use `--socket PATH` or `AFAKT_NEXT_SOCKET` to name the server's Unix socket.

## Exit status

`0`
: The command succeeded, or you asked for help.

`1`
: The command failed.

`2`
: You interrupted the command.
