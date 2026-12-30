---
type: Threat
title: "Forged webhook (R14)"
sidebar:
  order: 14
description: "Somebody sends a webhook that GitHub never sent."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-29"
x-afakt-id: 01mb27y1dpeeg8qqwq90sjsqv9
x-afakt-label: R14
x-afakt-threat-severity: low
x-afakt-threat-likelihood: unlikely
x-afakt-threat-risk: low
x-afakt-layers: [L4]
x-afakt-asi: [T9]
x-afakt-relations:
  carried-out-by:
    - ../actors/internet-stranger.md
    - ../actors/network-reader.md
---

# Forged webhook (R14)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Low | `Unlikely` | Low | L4 | T9 | [TA4](../actors/network-reader.md), [TA6](../actors/internet-stranger.md) |

## Attack

Somebody reaches the route and sends a made-up `pull_request` webhook. Without the [secret](../assets/webhook-secret.md), they need a signature that the server accepts. With it, they can sign any body. The server refuses a secret with fewer than 32 characters, but can't tell whether a longer one is random.

## Controls

The receiver publishes only for a body that the secret signed ([C19](../controls/webhook-signature.md)).

## Residual

With the secret, a sender can store an event for any pull request and repository number, even for a repository that doesn't exist or that isn't the operator's. The commit and the time of change are the sender's choice too, as long as each has the right form. A new delivery ID makes another event each time. The stream of external events has a size limit and drops its oldest events, so enough forged ones push out real ones.

The route can't change a record in afakt's database, or start work. afakt has no reader for the events yet. A reader has to treat an event as a hint, and [read the record at GitHub](../../architecture/events/index.md).
