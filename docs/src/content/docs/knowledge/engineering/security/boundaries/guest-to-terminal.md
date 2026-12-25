---
type: Trust Boundary
title: "Guest to afakt and the terminal (TB3)"
sidebar:
  order: 3
description: "The output, the errors, and the exit status of each command."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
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

The output, the errors, and the exit status of each command. In the other direction, input crosses to the commands that `run`, `exec`, and `shell` start. With `run -it` and `shell`, the terminal's size crosses too, and so does what the terminal itself replies to a program in the guest ([R3](../threats/misleading-terminal-output.md)).

## What protects it

A frame size limit ([C6](../controls/guest-message-limits.md)). `afakt` doesn't filter the text. It has all the user's rights and no sandbox.
