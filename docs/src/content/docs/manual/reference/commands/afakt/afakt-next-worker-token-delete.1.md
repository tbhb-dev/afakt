---
type: CLI Reference
title: afakt-next-worker-token-delete(1)
description: End a worker token that nobody has used.
sidebar:
  label: afakt-next worker token delete
  order: 5.23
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

# afakt-next-worker-token-delete(1)

## Name

afakt-next-worker-token-delete - end a worker token that nobody has used

## Synopsis

```text
afakt-next --socket PATH worker token delete ID [--dry-run]
```

## Description

`delete` ends a token while it's still unused, and prints its ID.

A used token stays. The error has the worker's ID, and says that `afakt-next worker remove` ends that worker. No change has brought that command to `afakt-next` yet.

An ID is at most 64 characters long. The command refuses anything longer without repeating it or sending it, because it can be a pasted token.

## Arguments

`ID`
: The token's ID, as [`list`](afakt-next-worker-token-list.1.md) shows it.

## Options

`--dry-run`
: Say what the command would delete, without a change. It ends with the status that the deletion would have.

`--socket PATH`
: Give the absolute path of the server's Unix socket. You can also set `AFAKT_NEXT_SOCKET`.

`--json`
: Use JSON for errors.

`--plain`
: Use plain text for errors.

`--format FORMAT`
: Select `human`, `plain`, or `json` for errors.

## Exit status

`0`
: The command deleted the token, or with `--dry-run`, can delete it.

`1`
: The command didn't delete the token, for example because a worker has used it.

`2`
: You interrupted the command.

## Examples

Put the token's ID in `ID`:

```sh
afakt-next worker token delete ID
```

## See also

[afakt-next-worker-token-create(1)](afakt-next-worker-token-create.1.md), [afakt-next-worker-token-list(1)](afakt-next-worker-token-list.1.md)
