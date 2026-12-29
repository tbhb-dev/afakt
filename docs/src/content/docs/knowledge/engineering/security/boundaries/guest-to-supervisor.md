---
type: Trust Boundary
title: "Guest to supervisor (TB2)"
sidebar:
  order: 2
description: "The sign-in, the answers and the output of the guest, and its requests for a connection."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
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

The sign-in, answers to the supervisor's calls, and requests for a connection. Over those connections, whatever the programs send and get crosses too, such as model requests. Each command's output and exit status also go this way.

A patch of `/workspace` is a new way for data to leave a guest, [up to a limit](../controls/guest-message-limits.md). The host's end of the connection can request one, though no supervisor does that yet. With it come the names of folders in the workspace. A hostile guest can put anything into both, so the host counts and hashes the patch and passes it on unread. An honest guest uses its own Git for this, as root, and only after the container has ended. That Git doesn't follow a link to a file outside the workspace, or run a program from it.

In the other direction, the supervisor puts [the key of the boot](../assets/boot-key.md) into what the guest boots from. The user's input goes in later, as does [the copy of a repository](../assets/repository-copy.md) with `create --repo`, once the guest has signed in and its container runs.

## What protects it

One signed-in connection ([C5](../controls/one-connection-per-boot.md)), size and count limits ([C6](../controls/guest-message-limits.md)), and one kind of request ([C4](../controls/one-kind-of-guest-request.md)). The supervisor has all the user's rights and no sandbox.
