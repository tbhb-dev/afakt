---
type: Security Control
title: "One connection for each boot (C5)"
sidebar:
  order: 5
description: "The supervisor closes the guest port after the first connection, or when no guest connects in time."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-24"
x-afakt-id: 01mafc4gskedaas5qdt2dx8yty
x-afakt-label: C5
x-afakt-tested: partial
x-afakt-relations:
  mitigates:
    - ../threats/host-process-takeover.md
x-afakt-code:
  - file: internal/adapter/outbound/vmprovider/vz_darwin.go
    names: [acceptGuest, bootLimit]
x-afakt-values:
  - text: one minute
    file: internal/adapter/outbound/vmprovider/vz_darwin.go
    code: "bootLimit = time.Minute"
x-afakt-requirements:
  - id: closes-after-first
    text: The supervisor closes the guest port when it accepts the first connection.
    evidence:
      - test: internal/adapter/outbound/vmprovider/vz_darwin_test.go#TestAcceptGuest
        shows: stand-in
  - id: closes-without-guest
    text: The supervisor closes the guest port when no guest connects before the limit.
    evidence:
      - test: internal/adapter/outbound/vmprovider/vz_darwin_test.go#TestAcceptGuestTimeout
        shows: stand-in
  - id: limit-is-a-minute
    text: The limit is one minute.
    evidence: []
  - id: works-after-repeated-dials
    text: The supervisor keeps working when a guest tries to connect again.
    evidence:
      - test: internal/bootstrap/worker/boottest/vz_darwin_test.go#TestRepeatedDial
        shows: real-guest
---

# One connection for each boot (C5)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R1](../threats/host-process-takeover.md) | In part |

## How it works

The guest connects to the supervisor once for each boot. The supervisor closes the port before it reads from that connection. It doesn't see later attempts. If no guest connects within one minute, the supervisor closes the port and the boot fails.

## Requirements

| What must be true | Tests |
| --- | --- |
| The supervisor closes the guest port when it accepts the first connection. | `TestAcceptGuest` |
| The supervisor closes the guest port when no guest connects before the limit. | `TestAcceptGuestTimeout` |
| The limit is one minute. | None |
| The supervisor keeps working when a guest tries to connect again. | `TestRepeatedDial` |

## Limits

- The supervisor doesn't authenticate the guest. The first program in the guest to connect gets the connection.

## Source files

`acceptGuest` in [`vz_darwin.go`](../../../../../../../../internal/adapter/outbound/vmprovider/vz_darwin.go). `TestAcceptGuest` and `TestAcceptGuestTimeout` in [`vz_darwin_test.go`](../../../../../../../../internal/adapter/outbound/vmprovider/vz_darwin_test.go) check it with a stand-in for the guest. With a real guest, `TestRepeatedDial` in [`vz_darwin_test.go`](../../../../../../../../internal/bootstrap/worker/boottest/vz_darwin_test.go) shows that the supervisor keeps working when a guest tries to connect again. It doesn't check for a closed port.
