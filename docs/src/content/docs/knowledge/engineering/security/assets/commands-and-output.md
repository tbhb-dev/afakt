---
type: Asset
title: "Commands and output (AF4)"
sidebar:
  order: 4
description: "What the user types or pipes into a workload, and what its commands print."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-28"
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

For an agent that a worker started, Temporal keeps [the prompt and the result](agent-run-history.md) too.

A worker keeps the claim receipt of a workload from the server in the workload's folder, also after the start has ended. That receipt has the command and its arguments, which can hold a prompt.

## When it's destroyed

With the workload. After a crash, the disk and the folder stay until the user runs `delete`. If `run --rm` made the workload, that command deletes them while it still waits, and otherwise the next `run` does.

## Controls

Each frame has a size limit ([C6](../controls/guest-message-limits.md)). The workload's folder is private to the user ([C7](../controls/control-key.md)).
