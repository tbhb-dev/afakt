---
type: Trust Boundary
title: "Guest to afakt and the terminal (TB3)"
sidebar:
  order: 3
description: "The output, the errors, and the exit status of each command."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gsqfkxb6b3m9e7g8pkq
x-afakt-label: TB3
x-afakt-relations:
  goes-from:
    - ../zones/guest.md
  goes-to:
    - ../zones/user-account.md
  protected-by:
    - ../controls/guest-message-limits.md
---

# Guest to afakt and the terminal (TB3)

From [Z1](../zones/guest.md) to [Z3](../zones/user-account.md).

## What crosses

The output, the errors, and the exit status of each command. In the other direction (from [Z3](../zones/user-account.md) to [Z1](../zones/guest.md)), input and terminal sizes now cross to the main process (process 1) and to commands started by `exec`. That input isn't logged.

## What protects it

A frame size limit ([C6](../controls/guest-message-limits.md)). `afakt` doesn't filter the text. It has all the user's rights and no sandbox.
