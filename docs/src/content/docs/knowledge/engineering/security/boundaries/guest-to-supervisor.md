---
type: Trust Boundary
title: "Guest to supervisor (TB2)"
sidebar:
  order: 2
description: "The sign-in, the answers and the output of the guest, and its requests for a connection."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-30"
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

## Attack surface

| Entry point | Data |
| --- | --- |
| The one signed-in connection of the boot | The sign-in, and answers to the supervisor's calls |
| Requests for a connection | A destination, and then whatever the programs send and get, such as model requests |
| Output of commands | Each command's output and exit status |
| A patch of `/workspace`, which the supervisor requests at the end of an instance that started from a commit | Changes [up to a limit](../controls/guest-message-limits.md), with the names of folders |

A hostile guest can put anything into the patch and the names. For that reason, the host counts and hashes the patch and passes it on unread. Inside an honest guest, root makes it with the guest's own Git once the container has ended, without following a link out of the workspace or running a program from it.

In the other direction, the supervisor puts [the key of the boot](../assets/boot-key.md) into what the guest boots from. In the new programs, it puts two files there that aren't secret, with which the guest [checks its host](../controls/one-connection-per-boot.md). The user's input goes in later, as does [the copy of a repository](../assets/repository-copy.md) with `create --repo`, once the guest has signed in and its container runs.

## What protects it

One signed-in connection ([C5](../controls/one-connection-per-boot.md)), size and count limits ([C6](../controls/guest-message-limits.md)), and one kind of request ([C4](../controls/one-kind-of-guest-request.md)). The supervisor has all the user's rights and no sandbox.
