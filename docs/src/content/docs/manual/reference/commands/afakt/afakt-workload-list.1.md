---
type: CLI Reference
title: afakt-workload-list(1)
sidebar:
  label: afakt workload list
  order: 6.5
description: List the workloads on this Mac.
tags: [afakt, cli, workloads]
status: stable
updated: "2026-12-24"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-22T21:36:08Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-workload-list(1)

## Name

afakt-workload-list - list the workloads on this Mac

## Synopsis

```text
afakt workload list --local [-q] [--limit N] [--json | --plain | --format FORMAT]
```

## Description

Lists the local workloads, newest first. It doesn't change, start, or stop a workload, and doesn't wait for a workload to boot.

The table has these columns:

`ID`
: The ID that `afakt workload create` or `run` printed.

`STATE`
: `running`, `exited`, or `lost`. `running` includes a workload that's still booting. A workload is `exited` when its main process, the command that you gave [`create`](afakt-workload-create.1.md) or [`run`](afakt-workload-run.1.md), has ended. It stays `exited` when the program that runs its virtual machine ends too, such as after a restart of the Mac. It's `lost` when that program ended first, or before it could save the exit status. See [afakt-workload-delete(1)](afakt-workload-delete.1.md).

`EXIT`
: The exit status of the main process of an `exited` workload. It's `unknown` for a `lost` one. A `running` workload shows `-`.

`IMAGE`
: The name of the container image, without its digest. In a narrow terminal, `list` cuts a long name short.

`LLM PROFILE`
: The profile the workload selected at launch, such as `claude-code:primary`. A dash (`-`) means it selected none. The full name remains visible if you stop the server or delete the profile.

`AGE`
: The time since the workload's creation, as a whole number with its unit: `s` for seconds, `m` for minutes, `h` for hours, or `d` for days.

Characters that a terminal wouldn't print appear as escapes, such as `\x1b`. When there are no workloads, `list` prints a note on standard error instead of the table.

`list` leaves out a workload folder that it can't read, or that doesn't say which workload it belongs to. A warning on standard error names it.

## Options

`--local`
: List the workloads on this Mac, without a server. Required.

`-q`, `--quiet`
: Print only the IDs, one on each line. You can't combine it with `--json`, `--plain`, or `--format`.

`--limit N`
: Show at most `N` workloads, newest first. The default is 30. When there are more, a note on standard error gives the total.

`--json`
: Write JSON, the same as `--format json`.

`--plain`
: Write the table as plain text.

`--format FORMAT`
: Write `human`, `plain`, or `json`. Without one of these three options, `AFAKT_OUTPUT` sets the format. Without that, the format is `json` for an agent, which `AI_AGENT`, `CLAUDECODE`, or `CODEX_THREAD_ID` marks, `human` in a terminal, and `plain` elsewhere.

## JSON output

One object with `schema_version`, which is `v1`, and `workloads`, a list in the same order as the table. Each workload has `id`, `state`, `image`, and `created_at`, a time in UTC. An `exited` workload also has `exit_code`, the exit status of its main process as a number. `list` also reports a failure as JSON, on standard error. That includes a wrong option or argument. Only output options that contradict each other, such as `--json --plain`, give an error in plain text.

`llm_profile` holds the saved provider and name. The object omits it for a workload started without a profile.

## Exit status

`0`
: `list` wrote the list, even when it's empty.

`1`
: `list` couldn't list the workloads, or an option was wrong.

## Examples

```sh
afakt workload list --local
```

Delete the workloads that the list shows, which also deletes their files. The list holds 30 at most, so run the loop again while any remain:

```sh
for id in $(afakt workload list --local -q); do
  afakt workload delete --local "$id"
done
```

## See also

[afakt-workload(1)](afakt-workload.1.md), [afakt-workload-create(1)](afakt-workload-create.1.md), [afakt-workload-run(1)](afakt-workload-run.1.md), [afakt-workload-view(1)](afakt-workload-view.1.md), [afakt-workload-delete(1)](afakt-workload-delete.1.md)
