---
type: Trust Boundary
title: "Guest to supervisor (TB2)"
sidebar:
  order: 2
description: "The stream protocol, answers during the boot, and requests that the supervisor refuses."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-23"
x-afakt-id: 01mafc4gsqf2qs15etjc9xcfp7
x-afakt-label: TB2
x-afakt-relations:
  goes-from:
    - ../zones/guest.md
  goes-to:
    - ../zones/user-account.md
  protected-by:
    - ../controls/one-kind-of-guest-request.md
    - ../controls/one-connection-per-boot.md
    - ../controls/guest-message-limits.md
---

# Guest to supervisor (TB2)

From [Z1](../zones/guest.md) to [Z3](../zones/user-account.md).

## What crosses

The stream protocol, answers during the boot, and requests that the supervisor refuses. The output and exit status of the workload's main process also cross.

## What protects it

One connection ([C5](../controls/one-connection-per-boot.md)), size and count limits ([C6](../controls/guest-message-limits.md)), and no accepted requests ([C4](../controls/one-kind-of-guest-request.md)). The supervisor has all the user's rights and no sandbox.
