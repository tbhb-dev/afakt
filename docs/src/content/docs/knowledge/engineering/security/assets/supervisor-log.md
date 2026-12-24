---
type: Asset
title: "Supervisor log (AF6)"
sidebar:
  order: 6
description: "What a supervisor writes about its workload."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-23"
x-afakt-id: 01mafc4gsxe3qa73c295y63ztm
x-afakt-label: AF6
x-afakt-asset-class: internal
x-afakt-relations:
  protected-by:
    - ../controls/control-key.md
---

# Supervisor log (AF6)

What a supervisor writes about its workload.

| Class | Crosses |
| --- | --- |
| Internal | None |

## Location

`~/Library/Logs/dev.afakt/` by default, or the workload's folder when you set a custom data directory.

## When it's destroyed

With the workload. After a crash, it stays until the user runs `delete`, or until a waiting `run --rm` deletes it.

## Controls

The folder is private to the user ([C7](../controls/control-key.md)).
