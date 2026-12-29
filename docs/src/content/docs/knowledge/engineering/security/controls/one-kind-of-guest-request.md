---
type: Security Control
title: "One kind of request from the guest (C4)"
sidebar:
  order: 4
description: "A guest can request a connection, and any other request ends its session."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-28"
x-afakt-id: 01mafc4gskfe0a6psxrn8x4t8v
x-afakt-label: C4
x-afakt-tested: automated
x-afakt-relations:
  satisfies:
    - ../guarantees/no-private-networks.md
  mitigates:
    - ../threats/host-process-takeover.md
x-afakt-code:
  - file: internal/adapter/inbound/guestconn/connect.go
    names: [connect, maxTunnels]
  - file: internal/domain/network/network.go
    names: [RouteTo]
  - file: internal/app/supervisor/dial.go
    names: [ModelDialer, maxNewModel]
  - file: internal/adapter/inbound/llmproxy/proxy.go
    names: [Dial, maxConnections]
x-afakt-values:
  - text: 64 connections
    file: internal/adapter/inbound/guestconn/connect.go
    code: "maxTunnels = 64"
  - text: 64 new connections
    file: internal/app/supervisor/dial.go
    code: "maxNewModel = 64"
  - text: 16 at a time
    file: internal/adapter/inbound/llmproxy/proxy.go
    code: "maxConnections = 16"
x-afakt-requirements:
  - id: no-reason
    text: After a refusal, the guest gets a status without the reason.
    evidence:
      - test: internal/adapter/supervisor/guesttest/guest_test.go#TestTunnelsRefused
        shows: stand-in
      - test: internal/bootstrap/workload/workload_internal_test.go#TestModelOnly
        shows: stand-in
  - id: open-connections
    text: The guest can't have more than 64 connections open.
    evidence:
      - test: internal/adapter/inbound/guestconn/connect_test.go#TestTunnelTargetsAndLimit
        shows: stand-in
  - id: only-the-model
    text: The model proxy accepts only `llm.afakt.internal` on port 443 and, for `agy` profiles, `oauth2.googleapis.com` on port 443. It accepts at most 16 at a time for each host.
    evidence:
      - test: internal/domain/network/network_test.go#TestTokenCasePortDot
        shows: stand-in
      - test: internal/app/supervisor/dial_internal_test.go#TestDialTargets
        shows: stand-in
      - test: internal/bootstrap/workload/workload_internal_test.go#TestModelOnly
        shows: stand-in
      - test: internal/adapter/inbound/llmproxy/token_test.go#TestTokenPlaces
        shows: stand-in
      - test: internal/bootstrap/workload/workload_internal_test.go#TestAgyTokenProxy
        shows: stand-in
  - id: fixed-profile
    text: The guest can't choose the workload or the LLM profile of its requests.
    evidence:
      - test: internal/bootstrap/workload/workload_internal_test.go#TestModelOnly
        shows: stand-in
  - id: limited-connections
    text: The guest can't go over the limits on connections to the model.
    evidence:
      - test: internal/app/supervisor/dial_internal_test.go#TestDialLimits
        shows: stand-in
      - test: internal/bootstrap/workload/workload_internal_test.go#TestDialPlaces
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
| [G1](../guarantees/no-private-networks.md) | [R1](../threats/host-process-takeover.md) | Yes |

## How it works

A guest can request a connection to a name and a port. Any other request ends the session, even one for a container image, because the guest gets that image as a read-only disk.

One workload can have at most 64 connections at a time. Where a connection goes depends on its target:

**A public address or name.** The supervisor connects to it, after [a check of each address](public-addresses-only.md), and copies the bytes in both directions without reading them.

**A private address that the user allowed.** For each `--allow-private ADDRESS:PORT` of a new workload, the supervisor also connects to that private IPv4 address, and only on that port. It never does that for [the computer's own addresses](public-addresses-only.md).

**The model.** With an LLM profile, `llm.afakt.internal` on port 443 leads to the model proxy. That connection ends in the supervisor, which reads the requests in it and passes each one to [the user's server](../boundaries/supervisor-to-server.md), together with the workload's ID and the profile that the user chose. For an `agy` profile, `oauth2.googleapis.com` on port 443 also leads to the proxy. The token request ends in the supervisor, which sends the placeholder directly to the guest. The supervisor refuses other ports or spellings of the token host. Across these hosts it accepts at most 64 new connections each second, with at most 16 open at a time for each host.

After a refusal, the guest gets only a status and never a reason. That status tells it whether the target had a wrong form, afakt refused it, or no place was free.

## Requirements

| What must be true | Tests |
| --- | --- |
| After a refusal, the guest gets a status without the reason. | `TestTunnelsRefused`, `TestModelOnly` |
| The guest can't have more than 64 connections open. | `TestTunnelTargetsAndLimit` |
| The model proxy accepts only `llm.afakt.internal` on port 443 and, for `agy` profiles, `oauth2.googleapis.com` on port 443. It accepts at most 16 at a time for each host. | `TestTokenCasePortDot`, `TestDialTargets`, `TestModelOnly`, `TestTokenPlaces`, `TestAgyTokenProxy` |
| The guest can't choose the workload or the LLM profile of its requests. | `TestModelOnly` |
| The guest can't go over the limits on connections to the model. | `TestDialLimits`, `TestDialPlaces` |
| Any other request ends the session. | `TestBadMessages`, `TestStreamsThatEndASession` |

## Limits

- The supervisor reads the name and the port of each request before it refuses it ([C6](guest-message-limits.md)).
- What a program sends isn't limited ([R8](../threats/data-sent-out-by-a-guest.md)).
- Connections to the model and to public addresses share the 64 places. A program that uses up the 64 also blocks the workload's model requests.
- The guest also sends a message when its container has ended. The supervisor accepts that one, for the container that it started.

## Source files

`RouteTo` in [`network.go`](../../../../../../../../internal/domain/network/network.go) compares the target. `ModelDialer` in [`dial.go`](../../../../../../../../internal/app/supervisor/dial.go) limits the new connections to the model proxy, and `Dial` in [`proxy.go`](../../../../../../../../internal/adapter/inbound/llmproxy/proxy.go) limits the open connections. `connect` in [`connect.go`](../../../../../../../../internal/adapter/inbound/guestconn/connect.go) limits the open connections of a guest.
