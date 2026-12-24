---
type: Security Control
title: "Limits on guest messages (C6)"
sidebar:
  order: 6
description: "The size and number of the messages that a guest can send, and the time it has to send them."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-24"
x-afakt-id: 01mafc4gskfkc9tcpqf5ws54ja
x-afakt-label: C6
x-afakt-tested: partial
x-afakt-relations:
  mitigates:
    - ../threats/host-process-takeover.md
x-afakt-code:
  - file: internal/guest/rpc/frame.go
    names: [maxFrame, Read]
  - file: internal/guest/rpc/session.go
    names: [slotsPerPeer, Serve, serveStream]
  - file: internal/adapter/outbound/vmprovider/snapshot.go
    names: [snapshotEvents, snapshotLimit, snapshotQuiet, collectPorts]
x-afakt-values:
  - text: 64 KiB
    file: internal/guest/rpc/frame.go
    code: "maxFrame = 65536"
  - text: 16 requests
    file: internal/guest/rpc/session.go
    code: "slotsPerPeer = 16"
  - text: one second
    file: internal/guest/rpc/session.go
    code: "conn.SetDeadline(time.Now().Add(time.Second))"
  - text: 128 events
    file: internal/adapter/outbound/vmprovider/snapshot.go
    code: "snapshotEvents = 128"
  - text: 200 ms
    file: internal/adapter/outbound/vmprovider/snapshot.go
    code: "snapshotQuiet = 200 * time.Millisecond"
  - text: 5 seconds
    file: internal/adapter/outbound/vmprovider/snapshot.go
    code: "snapshotLimit = 5 * time.Second"
x-afakt-requirements:
  - id: frame-size
    text: The host refuses a frame over 64 KiB.
    evidence:
      - test: internal/guest/rpc/frame_test.go#TestLimits
        shows: stand-in
  - id: open-requests
    text: The host serves 16 requests at a time, and closes any others.
    evidence: []
  - id: first-message
    text: A request has one second to send its first message.
    evidence:
      - test: internal/guest/rpc/frame_test.go#TestMissingHeader
        shows: stand-in
  - id: unknown-field
    text: A frame with an unknown field ends its stream.
    evidence: []
---

# Limits on guest messages (C6)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R1](../threats/host-process-takeover.md) | In part |

## How it works

| What | Limit |
| --- | --- |
| Size of a frame | 64 KiB, checked before the host allocates memory |
| Open requests at a time | 16 requests |
| Time to send the first message of a request | One second |
| Port events that the supervisor keeps during a boot | 128 events |
| Time for the guest's ports to settle during a boot, with no event for 200 ms | 5 seconds |

A frame with an unknown field ends its stream. A boot fails if the guest goes over either limit on port events.

## Requirements

| What must be true | Tests |
| --- | --- |
| The host refuses a frame over 64 KiB. | `TestLimits` |
| The host serves 16 requests at a time, and closes any others. | None |
| A request has one second to send its first message. | `TestMissingHeader` |
| A frame with an unknown field ends its stream. | None |

## Limits

- Fuzz tests feed made-up bytes to the readers of frames, streams, command output, and port events during a boot. They don't cover the reader of port events after the boot.
- Tests check the frame size, the one-second limit, and both limits on port events. No test checks the limit on open requests or the rule on unknown fields.

## Source files

[`frame.go`](../../../../../../../../internal/guest/rpc/frame.go), [`session.go`](../../../../../../../../internal/guest/rpc/session.go), and `collectPorts` in [`snapshot.go`](../../../../../../../../internal/adapter/outbound/vmprovider/snapshot.go). `TestLimits` and `TestMissingHeader` in [`frame_test.go`](../../../../../../../../internal/guest/rpc/frame_test.go) check the frame size and the one-second limit. In [`guestinput_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/guestinput_test.go), `TestCollectPortsCap` and `TestCollectPortsDeadline` check the limits on port events.
