---
type: Trust Boundary
title: "Guest to afakt and the terminal (TB3)"
sidebar:
  order: 3
description: "The output, the errors, and the exit status of each command."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-30"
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

## Attack surface

| Entry point | Data |
| --- | --- |
| Results of each command | The output, the errors, and the exit status |
| Input to the commands that `run`, `exec`, and `shell` start, in the other direction | What the user types, or data from a pipe or a file. With `run -it` and `shell`, also the terminal's size, and what the terminal itself replies to a program in the guest ([R3](../threats/misleading-terminal-output.md)) |

## What protects it

A frame size limit ([C6](../controls/guest-message-limits.md)). `afakt` doesn't filter the text. It has all the user's rights and no sandbox.
