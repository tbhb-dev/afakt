---
type: CLI Reference
title: afakt-next-auth(1)
description: Manage sign-ins.
sidebar:
  label: afakt-next auth
  order: 6
tags: [afakt, cli]
status: draft
generated:
  - role: generated
    harness: codex
    model: openai:gpt-6
    at: "2027-01-01T18:44:00Z"
x-afakt-paths:
  - internal/modules/identity/internal/cli/afakt/auth/auth.go
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-next-auth(1)

## Name

afakt-next-auth - manage sign-ins

## Synopsis

```text
afakt-next auth [--help]
```

## Description

Use [`afakt-next auth token`](afakt-next-auth-token.1.md) to manage the one-time tokens that sign other computers in. Use [`afakt-next auth list`](afakt-next-auth-list.1.md) to see sign-ins and [`afakt-next auth delete`](afakt-next-auth-delete.1.md) to end a sign-in.

Run the command on the server's computer. Use `--socket PATH` or `AFAKT_NEXT_SOCKET` to name the server's Unix socket.

## Exit status

`0`
: The command succeeded, or you asked for help.

`1`
: The command failed.

`2`
: You interrupted the command.
