---
type: CLI Reference
title: afakt-next-auth-token-create(1)
description: Create a one-time sign-in token for af-next.
sidebar:
  label: afakt-next auth token create
  order: 6.11
tags: [afakt, cli]
status: draft
generated:
  - role: generated
    harness: codex
    model: openai:gpt-6
    at: "2027-01-01T18:44:00Z"
x-afakt-paths:
  - internal/modules/identity/internal/cli/afakt/auth/token/create/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-next-auth-token-create(1)

## Name

afakt-next-auth-token-create - create a one-time sign-in token

## Synopsis

```text
afakt-next auth token create [--socket PATH] [--plain | --json | --format FORMAT]
```

## Description

Run this command on the server's computer. At a terminal, it prints the string on a line of its own. On the other computer, run `af-next auth login` and paste the string at the hidden prompt. The string works once, for five minutes.

Set `server.af_api_origin` on the server before creating a token. If the server's answer fails to arrive, use `afakt-next auth token list` to see whether the server created a token.

## Options

`--socket PATH`
: Use the server's Unix socket at PATH. You can also set `AFAKT_NEXT_SOCKET`.

`--plain`
: Write the string followed by a line break.

`--json`
: Write an object with `schema_version`, `id`, `expiresAt`, and `token`.

`--format FORMAT`
: Write `human`, `plain`, or `json`.

## Exit status

`0`
: The command printed the token, or you asked for help.

`1`
: The command failed.

`2`
: You interrupted the command.
