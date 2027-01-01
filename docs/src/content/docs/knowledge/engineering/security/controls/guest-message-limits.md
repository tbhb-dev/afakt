---
type: Security Control
title: "Limits on guest messages (C6)"
sidebar:
  order: 6
description: "The size and number of the messages that a guest can send, and the time it has to send them."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-25"
x-afakt-id: 01mafc4gskfkc9tcpqf5ws54ja
x-afakt-label: C6
x-afakt-tested: partial
x-afakt-relations:
  mitigates:
    - ../threats/host-process-takeover.md
x-afakt-code:
  - file: internal/support/guestconn/message.go
    names: [MaxMessage, ReadMessage]
  - file: internal/support/guestconn/tunnel.go
    names: [MaxPayload, ReadOutput, ReadTransfer]
  - file: internal/adapter/inbound/guestconn/guard.go
    names: [maxFrameBytes, maxFramesPerSecond]
  - file: internal/adapter/inbound/guestconn/session.go
    names: [maxStreams]
  - file: internal/adapter/inbound/guestconn/control.go
    names: [abandonedSet, maxAbandoned]
  - file: internal/adapter/inbound/guestconn/transfer.go
    names: [MaxPatch, patchLimit, transfer]
x-afakt-values:
  - text: 64 KiB
    file: internal/support/guestconn/message.go
    code: "MaxMessage = 64 << 10"
  - text: 32 KiB
    file: internal/support/guestconn/tunnel.go
    code: "MaxPayload = 32 << 10"
  - text: 16 KiB
    file: internal/adapter/inbound/guestconn/guard.go
    code: "maxFrameBytes = 16 << 10"
  - text: 4,096 for each second
    file: internal/adapter/inbound/guestconn/guard.go
    code: "maxFramesPerSecond = 4096"
  - text: "144"
    file: internal/adapter/inbound/guestconn/session.go
    code: "maxStreams = 144"
  - text: 4,096 abandoned calls
    file: internal/adapter/inbound/guestconn/control.go
    code: "maxAbandoned = 4096"
  - text: 8 MiB
    file: internal/adapter/inbound/guestconn/transfer.go
    code: "MaxPatch = 8 << 20"
  - text: 1 minute
    file: internal/adapter/inbound/guestconn/transfer.go
    code: "patchLimit = time.Minute"
x-afakt-requirements:
  - id: message-size
    text: The host refuses a message over 64 KiB before it allocates memory for it.
    evidence:
      - test: internal/support/guestconn/message_test.go#TestMessageLengthRefused
        shows: stand-in
      - test: internal/support/guestconn/message_test.go#TestLengthAloneAllocatesLittle
        shows: stand-in
  - id: output-size
    text: The host and `afakt` refuse a piece of output over 32 KiB.
    evidence:
      - test: internal/support/guestconn/tunnel_test.go#TestFrameRefused
        shows: stand-in
  - id: frame-limits
    text: A guest that breaks a limit on HTTP/2 frames loses its session.
    evidence:
      - test: internal/adapter/inbound/guestconn/guard_test.go#TestRawGuests
        shows: stand-in
      - test: internal/adapter/inbound/guestconn/guard_test.go#TestLimitsArePerSecond
        shows: stand-in
  - id: open-streams
    text: The guest can have 144 streams open at a time.
    evidence: []
  - id: unknown-message
    text: A message that doesn't fit its schema ends the session.
    evidence:
      - test: internal/adapter/inbound/guestconn/control_test.go#TestBadMessages
        shows: stand-in
  - id: unasked-answer
    text: An answer that the host didn't ask for ends the session.
    evidence:
      - test: internal/adapter/inbound/guestconn/control_test.go#TestUnknownAnswersEndSession
        shows: stand-in
      - test: internal/adapter/inbound/guestconn/control_test.go#TestAbandonedLimit
        shows: stand-in
      - test: internal/adapter/inbound/guestconn/control_test.go#TestLateAndUnknownAnswers
        shows: stand-in
  - id: patch-limits
    text: The host takes at most 8 MiB and 1 minute for a patch.
    evidence:
      - test: internal/adapter/inbound/guestconn/diff_test.go#TestDiffMaxPatch
        shows: stand-in
      - test: internal/adapter/inbound/guestconn/diff_test.go#TestDiffTimeLimit
        shows: stand-in
  - id: whole-patch
    text: A patch that broke off, or whose size or digest differs from the guest's, fails the call.
    evidence:
      - test: internal/adapter/inbound/guestconn/diff_test.go#TestDiffWhole
        shows: stand-in
---

# Limits on guest messages (C6)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R1](../threats/host-process-takeover.md) | In part |

## How it works

| What | Limit |
| --- | --- |
| Size of a message | 64 KiB, checked before the host allocates memory |
| Size of a piece of output | 32 KiB |
| Size of an HTTP/2 frame | 16 KiB |
| Frames without data | 4,096 for each second, with lower limits for some kinds |
| Open streams at a time | 144 |
| A patch of the workspace | 8 MiB and 1 minute |

A message that doesn't fit its schema ends the session, and with it the workload. A frame over a limit does the same.

An answer that the host didn't ask for also ends the session. Late ones are different: when the host has given up on a call because the guest was slow, it ignores one answer to that call. It remembers the last 4,096 abandoned calls.

A patch that's too large or too late fails only its call, and the session goes on. The digest finds a transfer that broke, and proves nothing about a hostile guest. The supervisor requests one at the end of an instance that started from a commit.

## Requirements

| What must be true | Tests |
| --- | --- |
| The host refuses a message over 64 KiB before it allocates memory for it. | `TestMessageLengthRefused`, `TestLengthAloneAllocatesLittle` |
| The host and `afakt` refuse a piece of output over 32 KiB. | `TestFrameRefused` |
| A guest that breaks a limit on HTTP/2 frames loses its session. | `TestRawGuests`, `TestLimitsArePerSecond` |
| The guest can have 144 streams open at a time. | None |
| A message that doesn't fit its schema ends the session. | `TestBadMessages` |
| An answer that the host didn't ask for ends the session. | `TestUnknownAnswersEndSession`, `TestAbandonedLimit`, `TestLateAndUnknownAnswers` |
| The host takes at most 8 MiB and 1 minute for a patch. | `TestDiffMaxPatch`, `TestDiffTimeLimit` |
| A patch that broke off, or whose size or digest differs from the guest's, fails the call. | `TestDiffWhole` |

## Limits

- Fuzz tests feed made-up bytes to the readers of messages and output.
- No test checks the limit on open streams.

## Source files

[`message.go`](../../../../../../../../internal/support/guestconn/message.go) and [`tunnel.go`](../../../../../../../../internal/support/guestconn/tunnel.go) read messages and output. [`guard.go`](../../../../../../../../internal/adapter/inbound/guestconn/guard.go) counts the frames, and [`session.go`](../../../../../../../../internal/adapter/inbound/guestconn/session.go) limits the streams. [`control.go`](../../../../../../../../internal/adapter/inbound/guestconn/control.go) matches the answers with the calls, and [`transfer.go`](../../../../../../../../internal/adapter/inbound/guestconn/transfer.go) checks a patch.
