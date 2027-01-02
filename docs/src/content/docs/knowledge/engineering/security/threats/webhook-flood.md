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
x-afakt-threat-severity: low
x-afakt-threat-likelihood: likely
x-afakt-threat-risk: medium
x-afakt-layers: [L4]
x-afakt-asi: [T4]
x-afakt-values:
  - text: 5 MiB
    file: internal/adapter/inbound/webhook/github.go
    code: "maxPayload = 5 << 20"
  - text: ten bodies
    file: internal/adapter/inbound/webhook/github.go
    code: "maxBodies = 10"
  - text: 100 signed webhooks
    file: internal/adapter/inbound/webhook/github.go
    code: "signedPerSecond = 100"
  - text: 100 connections
    file: internal/adapter/inbound/httpapi/webhook.go
    code: "webhookConnections = 100"
  - text: 16 KiB
    file: internal/adapter/inbound/httpapi/webhook.go
    code: "webhookHeader     = 12 << 10"
  - text: 2 seconds
    file: internal/adapter/inbound/httpapi/webhook.go
    code: "webhookHeaderTime = 2 * time.Second"
  - text: 3 seconds
    file: internal/adapter/inbound/httpapi/webhook.go
    code: "webhookBodyTime   = 3 * time.Second"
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
| Low | `Likely` | Medium | L4 | T4 | [TA4](../actors/network-reader.md), [TA6](../actors/internet-stranger.md), [TA7](../actors/github-user.md) |

## Attack

Somebody who reaches the route sends a great number of requests at once, or large bodies. They don't need the [secret](../assets/webhook-secret.md). If the server has one, any value in the signature header makes the receiver read the body before it can check it. With the secret, they can also store events. Slow requests hold their connection and the part of the body that has arrived.

## Controls

The route's own listener takes at most 100 connections. A header can have up to 16 KiB and has 2 seconds to arrive, and the body then has 3 seconds. A body over 5 MiB gets 413. The receiver keeps at most ten bodies in memory, and takes at most 100 signed webhooks each second ([C19](../controls/webhook-signature.md)). The stream of external events keeps at most 64 MiB.

## Residual

The limits protect the rest of the server, but not the receiver. Slow requests can take all ten places or all 100 connections, so that GitHub's webhooks don't get through. Signed requests, at up to 100 each second, can still push real events out of the stream. Fast unsigned requests still take processor time. Nobody has measured the server's memory and API under such a load yet.

**These requests don't delay an update.** After `SIGHUP`, the server waits until no API or model request is running, and leaves webhooks out of that count. A stranger who keeps sending them can't keep it from ending. A webhook in flight still gets its answer.

The log counts refused webhooks, but doesn't say who sent them.

afakt's own change events are going to have a stream of their own, which doesn't exist yet. In a [trial](../../architecture/events/delivery.md) of that design with the built-in NATS, tens of thousands of external events arrived each second. The server kept all change events, but needed much more memory.
