---
type: CLI Reference
title: afakt-next-worker-token-create(1)
description: Create a token that joins one worker to the server.
sidebar:
  label: afakt-next worker token create
  order: 5.21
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

# afakt-next-worker-token-create(1)

## Name

afakt-next-worker-token-create - create a token that joins one worker

## Synopsis

```text
afakt-next --socket PATH worker token create [--json | --plain | --format FORMAT]
```

## Description

Run it on the server's computer. It gets a worker token from the server, and prints the command to paste on the worker's computer:

```text
Run this on the worker's computer within 5 minutes. It works once.

  echo afakt_wt_eyJhZGRyZXNzIjoiaHR0cHM6Ly93b3JrZXIt… | afakt-next worker join -
```

The minutes come from the server's answer. The printed command starts with the name that you ran this command as.

The string is a secret. Anybody who has it before you paste it can join a computer of their own to your server. It goes to standard output only, and no other command shows it.

The server needs the setting `server.worker_api_origin`. Without it, the server refuses, and the error has the server's reason.

`create` sends one request. After a lost answer, or an interrupt during the wait, a token may exist that nobody has seen. It ends by itself. [`afakt-next worker token list`](afakt-next-worker-token-list.1.md) shows it.

## Options

`--socket PATH`
: Give the absolute path of the server's Unix socket. You can also set `AFAKT_NEXT_SOCKET`.

`--json`
: Write JSON, the same as `--format json`.

`--plain`
: Write only the string, followed by a line break.

`--format FORMAT`
: Write `human`, `plain`, or `json`. Without one of these three options, `AFAKT_NEXT_OUTPUT` sets the format. Without that, the format is `json` for an agent, `human` in a terminal, and `plain` elsewhere.

## JSON output

One object with `schema_version`, which is `v1`, `id`, `expiresAt`, and `token`, which is the string. The command reports a failure as JSON too, on standard error.

## Exit status

`0`
: The command printed the token, or you asked for help.

`1`
: The command failed.

`2`
: You interrupted the command.

## Examples

```sh
afakt-next worker token create
```

## See also

[afakt-next-worker-token-list(1)](afakt-next-worker-token-list.1.md), [afakt-next-worker-token-delete(1)](afakt-next-worker-token-delete.1.md)
