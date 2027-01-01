---
type: CLI Reference
title: afakt-next-auth-delete(1)
description: End a sign-in.
sidebar:
  label: afakt-next auth delete
  order: 6.02
tags: [afakt, cli]
status: draft
generated:
  - role: generated
    harness: codex
    model: openai:gpt-6
    at: "2027-01-01T18:44:00Z"
x-afakt-paths:
  - internal/modules/identity/internal/cli/afakt/auth/delete/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-next-auth-delete(1)

## Name

afakt-next-auth-delete - end a sign-in

## Synopsis

```text
afakt-next auth delete ID [--socket PATH] [--dry-run]
```

## Description

Use the ID from [`afakt-next auth list`](afakt-next-auth-list.1.md). The server ends the sign-in at once. With `--dry-run`, the command reads the sign-in and previews ending it.

Run the command on the server's computer. Use `--socket PATH` or `AFAKT_NEXT_SOCKET` to name the server's Unix socket.

## Exit status

`0`
: The command succeeded, or you asked for help.

`1`
: The command failed.

`2`
: You interrupted the command.
