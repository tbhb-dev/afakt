---
type: CLI Reference
title: afakt-next-auth-token-delete(1)
description: Delete an unused sign-in token.
sidebar:
  label: afakt-next auth token delete
  order: 6.13
tags: [afakt, cli]
status: draft
generated:
  - role: generated
    harness: codex
    model: openai:gpt-6
    at: "2027-01-01T18:44:00Z"
x-afakt-paths:
  - internal/modules/identity/internal/cli/afakt/auth/token/delete/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-next-auth-token-delete(1)

## Name

afakt-next-auth-token-delete - delete an unused sign-in token

## Synopsis

```text
afakt-next auth token delete ID [--socket PATH] [--dry-run]
```

## Description

Use the ID from [`afakt-next auth token list`](afakt-next-auth-token-list.1.md). With `--dry-run`, the command reads the token and previews the deletion.

A used token stays in the list. The refusal includes the command to end its sign-in if the server supplies the sign-in ID.

Run the command on the server's computer. Use `--socket PATH` or `AFAKT_NEXT_SOCKET` to name the server's Unix socket.

## Exit status

`0`
: The command succeeded, or you asked for help.

`1`
: The command failed.

`2`
: You interrupted the command.
