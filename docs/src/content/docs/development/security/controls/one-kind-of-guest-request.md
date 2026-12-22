---
type: Security Control
title: "One kind of guest request (C4)"
sidebar:
  order: 4
description: "The supervisor answers guest requests for parts of the container image, and refuses all others."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gskfe0a6psxrn8x4t8v
x-afakt-label: C4
x-afakt-tested: none
x-afakt-relations:
  satisfies:
    - ../threat-model/guarantees/no-network.md
  mitigates:
    - ../threat-model/threats/host-process-takeover.md
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/prepare_darwin.go
    names: [incoming, digest]
x-afakt-requirements:
  - id: image-parts-only
    text: The supervisor refuses each request that isn't for an image part.
    evidence: []
  - id: digest-form
    text: The supervisor refuses a request for a part if the name isn't a SHA-256 digest.
    evidence: []
---

# One kind of guest request (C4)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G1](../threat-model/guarantees/no-network.md) | [R1](../threat-model/threats/host-process-takeover.md) | No |

## How it works

During the boot, the guest requests the parts of its container image from the supervisor. Each request has the SHA-256 digest of one part. The supervisor checks the form of the digest before it uses it as a filename, and refuses every other kind of request.

It doesn't open connections for the guest.

## Requirements

| What must be true | Tests |
| --- | --- |
| The supervisor refuses each request that isn't for an image part. | None |
| The supervisor refuses a request for a part if the name isn't a SHA-256 digest. | None |

## Limits

- The supervisor answers these requests until the workload ends, although the guest needs them only during the boot.

## Source files

`incoming` in [`prepare_darwin.go`](../../../../../../../internal/adapter/outbound/vmprovider/prepare_darwin.go). No test checks this control.
