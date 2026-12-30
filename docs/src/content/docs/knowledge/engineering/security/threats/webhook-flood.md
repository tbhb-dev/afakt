---
type: Threat
title: "Flood of webhooks (R16)"
sidebar:
  order: 16
description: "Requests to the webhook route use up the server with their number, size, or slowness."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-29"
x-afakt-id: 01mb27y1egfkdax4gp3f06x4et
x-afakt-label: R16
x-afakt-threat-severity: medium
x-afakt-threat-likelihood: possible
x-afakt-threat-risk: medium
x-afakt-layers: [L4]
x-afakt-asi: [T4]
x-afakt-values:
  - text: 5 MiB
    file: internal/adapter/inbound/webhook/github.go
    code: "maxPayload = 5 << 20"
  - text: 5 seconds
    file: internal/support/health/health.go
    code: "Timeout = 5 * time.Second"
  - text: 64 MiB
    file: internal/adapter/outbound/nats/streams.go
    code: "externalBytes = 64 << 20"
x-afakt-relations:
  carried-out-by:
    - ../actors/network-reader.md
---

# Flood of webhooks (R16)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Medium | `Possible` | Medium | L4 | T4 | [TA4](../actors/network-reader.md) |

## Attack

Somebody who reaches the route sends a great number of requests at once, or large bodies. They don't need the [secret](../assets/webhook-secret.md). If the server has one, any value in the signature header makes the receiver read the body before it can check it. With the secret, they can also store events as fast as NATS takes them.

## Controls

A body over 5 MiB gets 413 ([C19](../controls/webhook-signature.md)), and each request has 5 seconds to arrive. The stream of external events keeps at most 64 MiB.

## Residual

The server doesn't limit connections, the bodies in memory at one time, or the rate. Such traffic can use up the server's memory or processor. That also stops the API, which runs in the same process. Signed requests push real events out of the stream.

afakt's own change events are going to have a stream of their own, which doesn't exist yet. A [trial](../../architecture/events/delivery.md) of that design with the built-in NATS sent tens of thousands of external events each second. They didn't remove any change events, but the server needed much more memory.
