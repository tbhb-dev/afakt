---
type: Asset
title: "Control key (AF2)"
sidebar:
  order: 2
description: "The key that opens a workload's control socket."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01mafc4gsxe0x8md5n4cw2jt5z
x-afakt-label: AF2
x-afakt-asset-class: confidential
x-afakt-relations:
  crosses:
    - ../boundaries/local-process-to-supervisor.md
  protected-by:
    - ../controls/control-key.md
---

# Control key (AF2)

The key that opens a workload's control socket.

| Class | Crosses |
| --- | --- |
| Confidential | [TB4](../boundaries/local-process-to-supervisor.md) |

## Location

The workload's folder, and the supervisor's memory.

## When it's destroyed

With the workload. After a crash, the copy in the folder stays until the user runs `delete`. If `run --rm` made the workload, that command deletes it while it still waits, and otherwise the next `run` does.

## Controls

The folder is private to the user ([C7](../controls/control-key.md)).
