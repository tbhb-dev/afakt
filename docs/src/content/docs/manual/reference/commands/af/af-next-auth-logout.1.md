---
type: CLI Reference
title: af-next-auth-logout(1)
description: End the sign-in on this computer.
sidebar:
  label: af-next auth logout
  order: 2.3
tags: [af, cli, credentials]
status: draft
x-afakt-paths:
  - internal/modules/identity/internal/cli/af/auth/logout/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-next-auth-logout(1)

## Name

af-next-auth-logout - end the sign-in on this computer

## Synopsis

```text
af-next auth logout [--json]
```

## Description

End the sign-in and clear its record and private key from this computer. A confirmed sign-out revokes the certificates and closes open streams right away.

Local cleanup continues even if `af-next` can't reach the server or read the key. Access can continue. To end it before expiry, run the `afakt-next auth delete ID` command from the output on the server.

If the saved sign-in is unreadable, the command clears the local record and key, warns that the server couldn't confirm sign-out, and shows how to find the ID with `afakt-next auth list` before deleting it.

A key store can refuse deletion. In that case, remove the item indicated in the error. Run this command outside a workload, which uses its own identity.

## Options

`--json`
: Write the local result and whether the server confirmed the sign-out.

## Exit status

`0`
: The command cleared the local sign-in or showed help.

`1`
: Local cleanup didn't finish.
