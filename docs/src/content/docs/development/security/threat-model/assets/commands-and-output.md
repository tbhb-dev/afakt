---
type: Asset
title: "Commands and output (AF4)"
sidebar:
  order: 4
description: "What the user types or pipes into a workload, and what its commands print."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gsxfxjb83b6gvs8cr86
x-afakt-label: AF4
x-afakt-asset-class: internal
x-afakt-relations:
  boundaries:
    - ../boundaries/guest-to-supervisor.md
    - ../boundaries/guest-to-terminal.md
  protected_by:
    - ../../controls/guest-message-limits.md
---

# Commands and output (AF4)

What the user types or pipes into a workload, and what its commands print.

| Class | Crosses |
| --- | --- |
| Internal | [TB2](../boundaries/guest-to-supervisor.md), [TB3](../boundaries/guest-to-terminal.md) |

## Location

Guest memory and the scratch disk.

## When it's destroyed

With the workload.

## Controls

Each frame has a size limit ([C6](../../controls/guest-message-limits.md)).
