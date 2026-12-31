---
type: Trust Boundary
title: "Local process to supervisor (TB4)"
sidebar:
  order: 4
description: "Commands for the guest, and stops."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-30"
x-afakt-id: 01mafc4gsqecnr1c772wbhn6my
x-afakt-label: TB4
x-afakt-relations:
  goes-from:
    - ../zones/user-account.md
  goes-to:
    - ../zones/user-account.md
  protected-by:
    - ../controls/control-key.md
---

# Local process to supervisor (TB4)

Both sides are in [Z3](../zones/user-account.md).

## Attack surface

| Entry point | Data |
| --- | --- |
| Control socket | Commands for the guest, and stops |

## What protects it

The control key and private folders ([C7](../controls/control-key.md)).
