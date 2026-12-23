---
type: Security Control
title: "One kind of guest request (C4)"
sidebar:
  order: 4
description: "The supervisor accepts requests for the guest's container image, and refuses all others."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-22"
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
    names: [incoming]
  - file: internal/adapter/outbound/vmprovider/mirror.go
    names: [serveMirror, digest]
x-afakt-requirements:
  - id: image-parts-only
    text: The supervisor refuses each request except one for an image part or the version check.
    evidence: []
  - id: digest-form
    text: The supervisor refuses a request for a part if the name isn't a SHA-256 digest.
    evidence: []
---

# One kind of guest request (C4)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G1](../guarantees/no-network.md) | [R1](../threats/host-process-takeover.md) | No |

## How it works

During the boot, the guest gets its container image from the supervisor. It requests each part by its SHA-256 digest, and the supervisor checks the form of the digest before it uses it as a filename. Image tools send a version check first, and that gets a fixed reply. The supervisor refuses everything else.

It doesn't open connections for the guest.

## Requirements

| What must be true | Tests |
| --- | --- |
| The supervisor refuses each request except one for an image part or the version check. | None |
| The supervisor refuses a request for a part if the name isn't a SHA-256 digest. | None |

## Limits

- The supervisor answers these requests until the workload ends, although the guest needs them only during the boot.

## Source files

`incoming` in [`prepare_darwin.go`](../../../../../../../../internal/adapter/outbound/vmprovider/prepare_darwin.go) passes each request to `serveMirror` in [`mirror.go`](../../../../../../../../internal/adapter/outbound/vmprovider/mirror.go). Neither row above has a test. `FuzzMirror` in [`guestinput_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/guestinput_test.go) checks that a reply never contains a file from outside the folder with the image's parts.
