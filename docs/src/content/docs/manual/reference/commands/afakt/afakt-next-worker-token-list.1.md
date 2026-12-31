---
type: CLI Reference
title: afakt-next-worker-token-list(1)
description: List worker tokens and which worker used each one.
sidebar:
  label: afakt-next worker token list
  order: 5.22
tags: [afakt, cli]
status: draft
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-31T06:10:00Z"
x-afakt-paths:
  - internal/modules/workloads/internal/cli/afakt/worker/token/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-next-worker-token-list(1)

## Name

afakt-next-worker-token-list - list worker tokens

## Synopsis

```text
afakt-next --socket PATH worker token list [--limit N] [--json | --plain | --format FORMAT]
```

## Description

Lists the server's worker tokens, newest first. The tokens themselves never show, and a list doesn't change anything, so you can run it at any time to see whether a worker has used the string that you pasted.

The table has these columns:

`ID`
: The token's ID, which [`delete`](afakt-next-worker-token-delete.1.md) takes.

`CREATED`
: How long ago somebody created the token.

`ENDS`
: When the token ends, such as `in 4m`, or when it ended, such as `2h ago`.

`USED BY`
: The ID of the worker that joined with the token, or `-` while nobody has.

Without any token, `list` prints a note on standard error instead of the table.

## Options

`--limit N`
: Show at most `N` tokens. The default is 30. When there are more, a note on standard error gives the total.

`--socket PATH`
: Give the absolute path of the server's Unix socket. You can also set `AFAKT_NEXT_SOCKET`.

`--json`
: Write JSON, the same as `--format json`.

`--plain`
: Write the table as plain text.

`--format FORMAT`
: Write `human`, `plain`, or `json`. Without one of these three options, `AFAKT_NEXT_OUTPUT` sets the format. Without that, the format is `json` for an agent, `human` in a terminal, and `plain` elsewhere.

## JSON output

One object with `schema_version`, which is `v1`, `total`, and `tokens`, a list in the same order as the table. Each token has `id`, `createdAt`, and `expiresAt`. A used one also has `usedBy`.

## Exit status

`0`
: `list` wrote the list, even when it's empty.

`1`
: `list` couldn't list the tokens, or an option was wrong.

`2`
: You interrupted the command.

## Examples

```sh
afakt-next worker token list
```

## See also

[afakt-next-worker-token-create(1)](afakt-next-worker-token-create.1.md), [afakt-next-worker-token-delete(1)](afakt-next-worker-token-delete.1.md)
