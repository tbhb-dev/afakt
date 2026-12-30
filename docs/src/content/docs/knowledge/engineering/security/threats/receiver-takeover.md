---
type: Threat
title: "Server taken over through the webhook receiver (R19)"
sidebar:
  order: 19
description: "A flaw in the code that reads a webhook gives a stranger control of the server."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-29"
x-afakt-id: 01mb2awaeyef6t9w8r6trbj88a
x-afakt-label: R19
x-afakt-threat-severity: critical
x-afakt-threat-likelihood: unlikely
x-afakt-threat-risk: high
x-afakt-layers: [L4, L6]
x-afakt-asi: [T3, T11]
x-afakt-relations:
  carried-out-by:
    - ../actors/internet-stranger.md
---

# Server taken over through the webhook receiver (R19)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Critical | `Unlikely` | High | L4, L6 | T3, T11 | [TA6](../actors/internet-stranger.md) |

## Attack

A stranger sends a request that uses a flaw in Go's HTTP server or in the check of the signature. Both work on requests without a valid signature. The JSON decoder comes later. To use a flaw there, the stranger would also need a signed body.

The receiver runs in the same process as the rest of `afakt-server`. Whoever controls it has the model credentials and every workload.

## Controls

The receiver decodes nothing before it has checked the signature ([C19](../controls/webhook-signature.md)). Go checks the bounds of memory, which prevents the most common flaws of this kind.

## Residual

Nobody knows of such a flaw in the code today. After a security release of Go, the server needs an update soon. A receiver in a process of its own would leave an attacker with much less, but nobody has planned one.
