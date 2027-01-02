---
type: Threat
title: "Proxy that leads past the receiver (R18)"
sidebar:
  order: 18
description: "The proxy or tunnel for webhooks passes on requests to another service on the computer."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-29"
x-afakt-id: 01mb2awaexffmbym7zsey78pbx
x-afakt-label: R18
x-afakt-threat-severity: critical
x-afakt-threat-likelihood: unlikely
x-afakt-threat-risk: high
x-afakt-layers: [L4, L6]
x-afakt-asi: [T3, T43]
x-afakt-relations:
  carried-out-by:
    - ../actors/internet-stranger.md
---

# Proxy that leads past the receiver (R18)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Critical | `Unlikely` | High | L4, L6 | T3, T43 | [TA6](../actors/internet-stranger.md) |

## Attack

The operator sets up a proxy or tunnel for the webhook route, and by mistake it also leads somewhere else. Somebody who takes over the operator's account at the tunnel's provider can change its routes on purpose, if the provider manages them. That opens one of these to strangers:

- **`server.sock`.** The server only checks which user the caller runs as. A tunnel that runs as the same user passes that check, so everyone behind it can use the whole API. That includes the lists of secrets and workloads, and the start of agents.
- **The Temporal service,** which [has no sign-in](../boundaries/server-and-workers-to-temporal.md). Whoever connects can start agents and read their results.

## Controls

Only the TCP address has one. There, the private routes of the API refuse every caller. A test covers that, but it has no control page. The socket and Temporal don't have such a protection.

## Residual

afakt can't see where a proxy or tunnel leads. Give it one route, to the webhook address alone, in a file on the computer and not in the provider's account. Run it as a user of its own, so that the socket refuses it.
