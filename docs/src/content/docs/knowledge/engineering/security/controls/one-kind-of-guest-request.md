---
type: Security Control
title: "One kind of request from the guest (C4)"
sidebar:
  order: 4
description: "The supervisor connects a guest to its model at most, and refuses every other request."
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
    - ../threats/data-sent-to-the-model-provider.md
x-afakt-code:
  - file: internal/adapter/supervisor/guest.go
    names: [Start, errNoTunnel]
  - file: internal/bootstrap/workload/dial.go
    names: [Dial, maxNewModel]
  - file: internal/adapter/inbound/llmproxy/proxy.go
    names: [Connect, maxConnections]
x-afakt-values:
  - text: 64 new connections
    file: internal/bootstrap/workload/dial.go
    code: "maxNewModel = 64"
  - text: 16 at a time
    file: internal/adapter/inbound/llmproxy/proxy.go
    code: "maxConnections = 16"
x-afakt-requirements:
  - id: nothing-without-a-profile
    text: Without an LLM profile, the supervisor refuses each connection that the guest requests.
    evidence:
      - test: internal/adapter/supervisor/guesttest/guest_test.go#TestTunnelsRefused
        shows: stand-in
  - id: only-the-model
    text: With an LLM profile, the guest can connect only to `llm.afakt.internal` on port 443.
    evidence:
      - test: internal/bootstrap/workload/dial_internal_test.go#TestDialTargets
        shows: stand-in
      - test: internal/adapter/supervisor/guesttest/model_test.go#TestModelOnly
        shows: stand-in
  - id: fixed-profile
    text: The guest can't choose the workload or the LLM profile of its requests.
    evidence:
      - test: internal/adapter/supervisor/guesttest/model_test.go#TestModelOnly
        shows: stand-in
  - id: limited-connections
    text: The guest can't go over the limits on connections to the model.
    evidence:
      - test: internal/bootstrap/workload/dial_internal_test.go#TestDialLimits
        shows: stand-in
      - test: internal/bootstrap/workload/dial_internal_test.go#TestDialPlaces
        shows: stand-in
  - id: no-other-message
    text: Any other request ends the session.
    evidence:
      - test: internal/adapter/inbound/guestconn/control_test.go#TestBadMessages
        shows: stand-in
      - test: internal/adapter/inbound/guestconn/serve_test.go#TestStreamsThatEndASession
        shows: stand-in
---

# One kind of request from the guest (C4)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| [G1](../guarantees/no-network.md) | [R1](../threats/host-process-takeover.md), [R8](../threats/data-sent-to-the-model-provider.md) | Yes |

## How it works

A guest can request a connection to a name and a port. Any other request ends the session, even one for a container image, because the guest gets that image as a read-only disk.

**Without an LLM profile,** the supervisor doesn't open any connection.

**With an LLM profile,** it accepts `llm.afakt.internal` on port 443, and no other target. It looks up no name. The connection ends in the supervisor, which reads the requests in it and passes each one to [the user's server](private-model-socket.md), together with the workload's ID and the profile that the user chose. The supervisor accepts at most 64 new connections for each second, and 16 at a time.

After a refusal, the guest gets only a status and never a reason. That status tells it whether the target had a wrong form, afakt refused it, or no place was free.

## Requirements

| What must be true | Tests |
| --- | --- |
| Without an LLM profile, the supervisor refuses each connection that the guest requests. | `TestTunnelsRefused` |
| With an LLM profile, the guest can connect only to `llm.afakt.internal` on port 443. | `TestDialTargets`, `TestModelOnly` |
| The guest can't choose the workload or the LLM profile of its requests. | `TestModelOnly` |
| The guest can't go over the limits on connections to the model. | `TestDialLimits`, `TestDialPlaces` |
| Any other request ends the session. | `TestBadMessages`, `TestStreamsThatEndASession` |

## Limits

- The supervisor reads the name and the port of each request before it refuses it ([C6](guest-message-limits.md)).
- What a program sends to the model isn't limited ([R8](../threats/data-sent-to-the-model-provider.md)).
- The guest also sends a message when its container has ended. The supervisor accepts that one, for the container that it started.

## Source files

`Dial` in [`dial.go`](../../../../../../../../internal/bootstrap/workload/dial.go) compares the target, and `Connect` in [`proxy.go`](../../../../../../../../internal/adapter/inbound/llmproxy/proxy.go) limits the open connections. Without an LLM profile, `Start` in [`guest.go`](../../../../../../../../internal/adapter/supervisor/guest.go) refuses every connection.
