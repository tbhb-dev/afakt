---
type: Security Control
title: "Limits on guest messages (C6)"
sidebar:
  order: 6
description: "The size and number of the messages that a guest can send, and the time it has to send them."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gskfkc9tcpqf5ws54ja
x-afakt-label: C6
x-afakt-tested: partial
x-afakt-relations:
  mitigates:
    - ../threat-model/threats/host-process-takeover.md
x-afakt-code:
  - file: internal/guest/rpc/frame.go
    names: [maxFrame, Read]
  - file: internal/guest/rpc/session.go
    names: [slotsPerPeer, Serve, serveStream]
  - file: internal/adapter/outbound/vmprovider/prepare_darwin.go
    names: [headerLimit]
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
  - id: image-request-size
    text: The host reads 16 KiB of a request for an image part, and no more.
    evidence: []
  - id: unknown-field
    text: A frame with an unknown field ends its stream.
    evidence: []
---

# Limits on guest messages (C6)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R1](../threat-model/threats/host-process-takeover.md) | In part |

## How it works

| What | Limit |
| --- | --- |
| Size of a frame | 64 KiB, checked before the host allocates memory |
| Open requests at a time | 16 |
| Time to send the first message of a request | One second |
| Size of a request for an image part | 16 KiB |

A frame with an unknown field ends its stream.

## Requirements

| What must be true | Tests |
| --- | --- |
| The host refuses a frame over 64 KiB. | `TestLimits` |
| The host serves 16 requests at a time, and closes any others. | None |
| A request has one second to send its first message. | `TestMissingHeader` |
| The host reads 16 KiB of a request for an image part, and no more. | None |
| A frame with an unknown field ends its stream. | None |

## Limits

- The list of open ports that the supervisor collects during a boot has no size limit.
- No fuzz test exercises the code that reads these messages.
- Tests check the frame size and the one-second limit. No test checks the other limits.

## Source files

[`frame.go`](../../../../../../../internal/guest/rpc/frame.go), [`session.go`](../../../../../../../internal/guest/rpc/session.go), and `incoming` in [`prepare_darwin.go`](../../../../../../../internal/adapter/outbound/vmprovider/prepare_darwin.go). `TestLimits` and `TestMissingHeader` in [`frame_test.go`](../../../../../../../internal/guest/rpc/frame_test.go) check the two tested limits.
