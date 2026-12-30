---
type: CLI Reference
title: afakt-workload-delete(1)
sidebar:
  label: afakt workload delete
  order: 6.4
description: Stop a workload and delete its files.
tags: [afakt, cli, workloads]
status: stable
updated: "2026-12-25"
generated:
  - role: generated
    harness: claude-code:2.1.354
    model: anthropic:claude-opus-5-6
    surface: cli
    at: "2026-12-22T16:10:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-workload-delete(1)

## Name

afakt-workload-delete - stop a workload and delete its files

## Synopsis

```text
afakt workload delete --local ID
```

## Description

Stops the workload at once, even if it doesn't answer, along with everything running in it, and deletes its files, including `/workspace`. It doesn't ask first, and you can't undo it. It prints nothing when it succeeds. The [log of the connections](afakt-workload.1.md#files) of a workload with an LLM profile stays for now.

While `create` or `run` still downloads the images, `delete` fails. Press `Ctrl+C` in that command instead, which deletes the workload.

The program that runs a workload's virtual machine ends with a restart of the Mac, for example, or when the workload powers itself off. The workload is then `lost`, or still `exited` if its main process had ended before. Its files stay until you delete it, except for those of the guest system. `delete` removes them after it checks that no process holds the workload's lock. A workload that only stops answering isn't lost, and keeps running.

## Arguments

`ID`
: The ID that `afakt workload create` printed.

## Options

`--local`
: Run the workload on this Mac, without a server. Required.

## Exit status

`0`
: The workload and its files no longer exist.

`1`
: The deletion failed, or no local workload has that ID. `delete` also refuses the ID of a [workload from the server](afakt-workload.1.md#workloads-from-the-server), and keeps its files. If the workload stopped but some of its files are still there, such as a file that someone locked in Finder, the error says which folder they're in and why. Correct the cause and run the command again.

## Examples

```sh
afakt workload delete --local "$id"
```

## See also

[afakt-workload(1)](afakt-workload.1.md), [afakt-workload-create(1)](afakt-workload-create.1.md)
