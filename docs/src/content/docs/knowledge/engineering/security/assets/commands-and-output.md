---
type: Asset
title: "Commands and output (AF4)"
sidebar:
  order: 4
description: "What the user types or pipes into a workload, and what its commands print."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mafc4gsxfxjb83b6gvs8cr86
x-afakt-label: AF4
x-afakt-asset-class: internal
x-afakt-relations:
  crosses:
    - ../boundaries/guest-to-supervisor.md
    - ../boundaries/guest-to-terminal.md
  protected-by:
    - ../controls/guest-message-limits.md
    - ../controls/control-key.md
---

# Commands and output (AF4)

What the user types or pipes into a workload, and what its commands print.

| Class | Crosses |
| --- | --- |
| Internal | [TB2](../boundaries/guest-to-supervisor.md), [TB3](../boundaries/guest-to-terminal.md) |

## Location

Guest memory and the scratch disk. The command given to `create` or `run` is also in the workload's folder on the computer, and it can contain a secret that the user typed. `view` shows that command only with `--show-command`. The supervisor saves the exit status of the main process there too. On Linux, that folder also has a console file, where root in the guest can write output.

For an agent that a worker started, the workflow history of Temporal has the prompt and the output in readable form. Any account on the computer can read it, because the service has no sign-in.

## When it's destroyed

With the workload. After a crash, the disk and the folder stay until the user runs `delete`. If `run --rm` made the workload, that command deletes them while it still waits, and otherwise the next `run` does.

The history of the built-in Temporal is only in memory, so it ends with the server at the latest. An external Temporal service has a time limit of its own.

## Controls

Each frame has a size limit ([C6](../controls/guest-message-limits.md)). The workload's folder is private to the user ([C7](../controls/control-key.md)).
