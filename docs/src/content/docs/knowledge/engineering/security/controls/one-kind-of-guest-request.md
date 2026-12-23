---
type: Security Control
title: "No requests from the guest (C4)"
sidebar:
  order: 4
description: "The supervisor refuses every request from the guest."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-23"
x-afakt-id: 01mafc4gskfe0a6psxrn8x4t8v
x-afakt-label: C4
x-afakt-tested: none
x-afakt-relations:
  satisfies:
    - ../guarantees/no-network.md
  mitigates:
    - ../threats/host-process-takeover.md
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/prepare_darwin.go
    names: [refuse]
x-afakt-requirements:
  - id: no-guest-requests
    text: The supervisor refuses each request from the guest.
    evidence: []
---

# No requests from the guest (C4)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G1](../guarantees/no-network.md) | [R1](../threats/host-process-takeover.md) | No |

## How it works

The guest gets its container image as a read-only disk, which the Mac makes before the boot. The guest asks the supervisor for nothing, so the supervisor refuses every request that the guest opens.

It doesn't open connections for the guest.

## Requirements

| What must be true | Tests |
| --- | --- |
| The supervisor refuses each request from the guest. | None |

## Limits

- The supervisor still reads the first message of each request before it refuses it ([C6](guest-message-limits.md)).

## Source files

`refuse` in [`prepare_darwin.go`](../../../../../../../../internal/adapter/outbound/vmprovider/prepare_darwin.go) answers each request.
