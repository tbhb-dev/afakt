---
type: CLI Reference
title: afakt-workload-view(1)
sidebar:
  label: afakt workload view
  order: 6.6
description: Show one workload on this Mac in detail.
tags: [afakt, cli, workloads]
status: stable
updated: "2026-12-25"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-23T01:55:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-workload-view(1)

## Name

afakt-workload-view - show one workload on this Mac in detail

## Synopsis

```text
afakt workload view --local [--show-command] [--json | --plain | --format FORMAT] ID
```

## Description

Shows what this Mac knows about one workload, without asking the virtual machine. It doesn't change, start, or stop the workload, and doesn't wait for a workload to boot.

It shows these fields:

`ID`
: The ID that `afakt workload create` printed.

`State`
: `running`, `exited`, or `lost`, as in [`afakt workload list`](afakt-workload-list.1.md). It's `unknown` when `view` can't read the records that decide it.

`Why`
: What the state means. A `lost` workload can't run commands, and only [`delete`](afakt-workload-delete.1.md) works on it. `view` and `list` still show it.

`Exit status`
: The exit status of the main process of an `exited` workload. It's `unknown` for a `lost` one, or if `view` can't read it. For other workloads, `view` leaves this line out.

`Created`
: The time of the workload's creation, in UTC, and how long ago that was.

`Image`
: The container image reference that `create` recorded, with its digest. For `--image`, this is the normalized reference such as `docker.io/library/debian:stable@sha256:...`.

`VM image`
: The image of the virtual machine, with its digest. It's `unknown` while the download isn't complete, and for a workload whose images you prepared yourself.

`Command`
: Your words from `create` or `run`, without the image's `ENTRYPOINT`. It's `none` after a `create` without a command.

  A `run` without a command shows the image's own: its `ENTRYPOINT`, then its `CMD`. The field is `unknown` while the image downloads, and if `view` can't read the image's record.

  Because a command may hold something private, such as a password, `view` hides it unless you add `--show-command`.

`Disks`
: The disks in the workload's folder: `base` holds the guest system, `scratch` holds temporary files and the container, and `workspace` is `/workspace`. A `lost` workload has no `base` anymore. Each shows the space that it uses on your Mac, then its logical size. With `--json`, `size_bytes` gives the exact logical size in bytes. Disks that started as copies can share space with their originals, so deleting the workload can free less.

`Folder`
: The folder with the workload's files.

`Log`
: The path to the supervisor's log, where afakt records refused connections and their rule. `delete` and `run --rm` remove this file.

`Damaged`
: A record that `view` couldn't read, with the reason. There's one line for each. `view` still shows every other field. A field that the record would give is `unknown`. `Exit status` and the disks can be missing then, and `Image` can lack its digest.

Characters that a terminal wouldn't print appear as escapes, such as `\x1b`.

### LLM profile

`LLM profile` shows the profile the workload selected at launch, such as `claude-code:primary`. The name remains visible if you stop the server or delete the profile. The field shows `none` when the workload selected no profile and `unknown` when `view` can't read the boot record.

## Arguments

`ID`
: The ID of the workload.

## Options

`--local`
: View a workload on this Mac, without a server. Required.

`--show-command`
: Show the command of the main process, as `Command` describes, each argument in quotes.

`--json`
: Write JSON, the same as `--format json`.

`--plain`
: Write plain text.

`--format FORMAT`
: Write `human`, `plain`, or `json`. Without one of these three options, `AFAKT_OUTPUT` sets the format. Without that, the format is `json` for an agent, which `AI_AGENT`, `CLAUDECODE`, or `CODEX_THREAD_ID` marks, `human` in a terminal, and `plain` elsewhere.

## JSON output

One object with `schema_version`, which is `v1`, and `workload`. It uses the same names as [`list`](afakt-workload-list.1.md) for `id`, `state`, `exit_code`, `image`, `created_at`, and `llm_profile`. The object omits `llm_profile` if the workload started without one or its boot record is unreadable. `view` also adds these fields:

`image_digest`
: The digest of the container image.

`vm_image`
: The image of the virtual machine, with its digest.

`has_command`
: Whether the main process has a command: one that you gave, or the image's own for a `run` without one. It's left out while that one is unknown.

`command`
: The command, as a list of arguments. It's there only with `--show-command`.

`disks`
: A list of disks, each with `name`, `size_bytes`, and `used_bytes`.

`folder`
: The workload's folder.

`log`
: The path to the supervisor's log.

`damaged`
: A list of records that `view` couldn't read, each with `record` and `reason`.

The JSON leaves out each field that `view` doesn't know. `view` also reports a failure as JSON, on standard error. That includes a wrong option or argument. Only output options that contradict each other, such as `--json --plain`, give an error in plain text.

## Exit status

`0`
: `view` showed the workload, even with damaged records.

`1`
: There's no workload with that ID, `view` couldn't show it, or an option was wrong.

## Examples

```sh
id=$(afakt workload create --local)
afakt workload view --local "$id"
```

## See also

[afakt-workload(1)](afakt-workload.1.md), [afakt-workload-list(1)](afakt-workload-list.1.md), [afakt-workload-delete(1)](afakt-workload-delete.1.md)
