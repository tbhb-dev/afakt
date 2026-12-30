---
type: Trust Boundary
title: "afakt to the registry (TB5)"
sidebar:
  order: 5
description: "The VM image that afakt pins, the container image, and their parts."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-30"
x-afakt-id: 01mafc4gsrfd08q185d4hv9hah
x-afakt-label: TB5
x-afakt-relations:
  goes-from:
    - ../zones/user-account.md
  goes-to:
    - ../zones/image-registry.md
  protected-by:
    - ../controls/image-digests.md
---

# afakt to the registry (TB5)

From [Z3](../zones/user-account.md) to [Z4](../zones/image-registry.md).

## Attack surface

| Entry point | Data |
| --- | --- |
| Answers of the registry | The VM image that `afakt` pins, the container image, and their parts |

## What protects it

HTTPS and digests ([C10](../controls/image-digests.md)). `afakt` doesn't check who published the image.
