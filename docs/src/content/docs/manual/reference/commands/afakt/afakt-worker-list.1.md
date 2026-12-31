---
type: CLI Reference
title: afakt-worker-list(1)
sidebar:
  label: afakt worker list
  order: 5.1
description: List the workers that the server knows.
tags: [afakt, cli]
status: stable
updated: "2026-12-29"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-29T17:00:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-worker-list(1)

## Name

afakt-worker-list - list the workers that the server knows

## Synopsis

```text
afakt worker list [--limit N] [--json | --plain | --format FORMAT]
```

## Description

Lists the workers that the [server](afakt-server-start.1.md#description) on this computer knows from their reports, by name. It leaves out removed workers, and doesn't change anything.

Run it on the server's computer, as the server's user, because the command reaches the server on its API socket. On a Mac, the server opens that socket by default. On Linux, it opens it only with [`server.socket`](afakt.toml.5.md) in the configuration, and the command reads the same setting. Without the setting, the error says `server-unreachable`.

The table has these columns:

`NAME`
: The worker's [name](afakt-worker-start.1.md#options).

`READY`
: `true`, `false` with the reason in brackets, or `unknown`. The server works it out at each request. A worker without a report for more than 30 seconds is `unknown`. A worker with another version than the server's is `false (VersionMismatch)`. One that reports but took no work from its queue is `false (NotPolling)`, until it asks for work again. Otherwise, the worker's own statement counts, such as `false (TakesNoLaunchesYet)` on Linux.

`SCHEDULING`
: `cordoned` if the worker takes no new workloads, and `-` otherwise. No command cordons a worker yet.

`OS`, `ARCH`
: The operating system and the processor architecture that the worker reported.

`LABELS`
: The other labels, as `NAME=VALUE` with commas between them. They're `hypervisor` from the worker, which is empty if it has none, and any that people gave it. In a narrow terminal, `list` cuts them short.

`LAST REPORT`
: The time since the last report, as a whole number with its unit: `s` for seconds, `m` for minutes, `h` for hours, or `d` for days.

Characters that a terminal wouldn't print appear as escapes, such as `\x1b`. When there are no workers, `list` prints a note on standard error instead of the table.

## Options

`--limit N`
: Show at most `N` workers, by name. The default is 30. When there are more, a note on standard error gives the total.

`--json`
: Write JSON, the same as `--format json`.

`--plain`
: Write the table as plain text.

`--format FORMAT`
: Write `human`, `plain`, or `json`. Without one of these three options, `AFAKT_OUTPUT` sets the format. Without that, the format is `json` for an agent, which `AI_AGENT`, `CLAUDECODE`, or `CODEX_THREAD_ID` marks, `human` in a terminal, and `plain` elsewhere.

## JSON output

One object with `schema_version`, which is `v1`, and `workers`, a list in the same order as the table. Each worker is as the server's [`GET /api/v1/workers`](afakt-server-start.1.md#description) answers it. It has `id`, `name`, `labels`, `spec`, and `status`. `list` also reports a failure as JSON, on standard error.

## Exit status

`0`
: `list` wrote the list, even when it's empty.

`1`
: `list` couldn't list the workers, or an option was wrong. A server that lacks [the direct connection to PostgreSQL](afakt-server-start.1.md#description) answers with `workers-unavailable`.

`2`
: You interrupted the command.

## Examples

```sh
afakt worker list
```

## See also

[afakt-worker(1)](afakt-worker.1.md), [afakt-worker-start(1)](afakt-worker-start.1.md), [afakt-server-start(1)](afakt-server-start.1.md)
