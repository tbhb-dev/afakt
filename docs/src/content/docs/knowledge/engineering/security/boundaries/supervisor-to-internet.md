---
type: Trust Boundary
title: "Supervisor to the internet (TB8)"
sidebar:
  order: 8
description: "The connections of programs in a workload to public addresses, and to private ones that the user allowed."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-30"
x-afakt-id: 01maq9krajfx0r72cpzzbkgk49
x-afakt-label: TB8
x-afakt-relations:
  goes-from:
    - ../zones/user-account.md
  goes-to:
    - ../zones/internet.md
  protected-by:
    - ../controls/public-addresses-only.md
---

# Supervisor to the internet (TB8)

From [Z3](../zones/user-account.md) to [Z6](../zones/internet.md).

## Attack surface

| Entry point | Data |
| --- | --- |
| Connections that a guest opened | Their bytes, in both directions. The supervisor copies them unread |
| Name lookups | The names that the guest chose. The supervisor has the computer look them up |

## What protects it

A check of each address ([C14](../controls/public-addresses-only.md)). It protects the user's own network, apart from what the user opens with `--allow-private`. It doesn't limit what goes out ([R8](../threats/data-sent-out-by-a-guest.md)) or which public server gets it. Encryption is up to the program in the guest.
