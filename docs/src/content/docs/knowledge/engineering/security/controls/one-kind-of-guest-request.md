---
type: Security Control
title: "No requests from the guest (C4)"
sidebar:
  order: 4
description: "The supervisor refuses every request from the guest."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-25"
x-afakt-id: 01mafc4gskfe0a6psxrn8x4t8v
x-afakt-label: C4
x-afakt-tested: automated
x-afakt-relations:
  satisfies:
    - ../guarantees/no-network.md
  mitigates:
    - ../threats/host-process-takeover.md
x-afakt-code:
  - file: internal/adapter/supervisor/guest.go
    names: [Start, errNoTunnel]
x-afakt-requirements:
  - id: no-guest-requests
    text: The supervisor refuses each request from the guest.
    evidence:
      - test: internal/adapter/supervisor/guesttest/guest_test.go#TestTunnelsRefused
        shows: stand-in
      - test: internal/adapter/inbound/guestconn/control_test.go#TestBadMessages
        shows: stand-in
---

# No requests from the guest (C4)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G1](../guarantees/no-network.md) | [R1](../threats/host-process-takeover.md) | Yes |

## How it works

The supervisor refuses every request from the guest. It doesn't need to serve any, because the guest gets its container image as a read-only disk that the Mac makes before the boot.

The guest can request a connection to a name and a port. The supervisor opens none, and gives the same answer to each request, without a reason. Any other request ends the session.

## Requirements

| What must be true | Tests |
| --- | --- |
| The supervisor refuses each request from the guest. | `TestTunnelsRefused`, `TestBadMessages` |

## Limits

- The supervisor still reads the name and the port of each request before it refuses it ([C6](guest-message-limits.md)).
- The guest also sends a message when its container has ended. The supervisor accepts that one, for the container that it started.

## Source files

`Start` in [`guest.go`](../../../../../../../../internal/adapter/supervisor/guest.go) refuses the connections, because the supervisor of a workload gives it no way to open one. `TestTunnelsRefused` in [`guest_test.go`](../../../../../../../../internal/adapter/supervisor/guesttest/guest_test.go) and `TestBadMessages` in [`control_test.go`](../../../../../../../../internal/adapter/inbound/guestconn/control_test.go) check it.
