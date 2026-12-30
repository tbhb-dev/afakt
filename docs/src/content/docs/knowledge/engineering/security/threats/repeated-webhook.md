---
type: Threat
title: "Repeated webhook (R15)"
sidebar:
  order: 15
description: "Somebody sends a signed webhook again."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-29"
x-afakt-id: 01mb27y1e3e5zrnh4p47fqfz6c
x-afakt-label: R15
x-afakt-threat-severity: low
x-afakt-threat-likelihood: unlikely
x-afakt-threat-risk: low
x-afakt-layers: [L4]
x-afakt-asi: [T9]
x-afakt-values:
  - text: two minutes
    file: internal/adapter/outbound/nats/streams.go
    code: "externalRepeats = 2 * time.Minute"
x-afakt-relations:
  carried-out-by:
    - ../actors/network-reader.md
---

# Repeated webhook (R15)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Low | `Unlikely` | Low | L4 | T9 | [TA4](../actors/network-reader.md) |

## Attack

Somebody gets a copy of a signed webhook, for example from a proxy's log or from a network where it goes without encryption. They send it again, days later if they like. A signature has no time in it, so it stays good as long as the secret does.

## Controls

None stops it. NATS keeps only one of two events with the same ID within two minutes. The ID comes from the delivery header, which the signature doesn't cover. A sender who changes it gets past that. Encryption on the way from GitHub to the proxy makes it hard to get a copy, and the rating assumes it.

## Residual

Each repeat can store another event, which has an old commit and an old time of change. Enough repeats push older events out of the stream. A copy can also hide a real webhook. If it arrives first and has the same ID, NATS drops the event of the real one as a repeat, although GitHub gets 202 for it. A reader must not treat an event as the newest state of a pull request.
