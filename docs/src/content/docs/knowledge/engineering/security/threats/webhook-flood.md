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
x-afakt-threat-severity: high
x-afakt-threat-likelihood: likely
x-afakt-threat-risk: critical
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
    - ../actors/internet-stranger.md
    - ../actors/github-user.md
---

# Flood of webhooks (R16)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| High | `Likely` | Critical | L4 | T4 | [TA4](../actors/network-reader.md), [TA6](../actors/internet-stranger.md), [TA7](../actors/github-user.md) |

## Attack

Somebody who reaches the route sends a great number of requests at once, or large bodies. They don't need the [secret](../assets/webhook-secret.md). If the server has one, any value in the signature header makes the receiver read the body before it can check it. With the secret, they can also store events as fast as NATS takes them. Slow requests hold their connection and the part of the body that has arrived.

## Controls

A body over 5 MiB gets 413 ([C19](../controls/webhook-signature.md)), and each request has 5 seconds to arrive. The stream of external events keeps at most 64 MiB.

## Residual

The server doesn't limit connections, the bodies in memory at one time, or the rate. Such traffic can use up the server's memory or processor. That also stops the API, which runs in the same process. Signed requests push real events out of the stream.

**An update of the server waits for these requests too.** After `SIGHUP`, the server ends once no request is running, and requests to the webhook route count. Three slow ones that overlap were enough to delay it in a trial, for as long as they went on.

Refused signatures don't get into the log, so the operator doesn't notice such an attack there.

afakt's own change events are going to have a stream of their own, which doesn't exist yet. In a [trial](../../architecture/events/delivery.md) of that design with the built-in NATS, tens of thousands of external events arrived each second. The server kept all change events, but needed much more memory.
