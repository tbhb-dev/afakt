---
type: Threat Actor
title: "Stranger on the internet (TA6)"
sidebar:
  order: 6
description: "Anyone on the internet who finds the public address of the webhook route."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-29"
x-afakt-id: 01mb2awaexf4qr7e2x50sks679
x-afakt-label: TA6
x-afakt-threat-actor-priority: high
---

# Stranger on the internet (TA6)

Anyone on the internet who finds the public address of the webhook route.

| Priority |
| --- |
| High |

## Starts with

The address, once the operator has opened the [webhook route](../boundaries/webhook-sender-to-server.md) with a proxy or tunnel. They have no account on the user's computers and don't know the [webhook secret](../assets/webhook-secret.md).

## Wants

To get into the server and its credentials, or to stop it.

## Threats

- Forged webhook ([R14](../threats/forged-webhook.md))
- Flood of webhooks ([R16](../threats/webhook-flood.md))
- Proxy that leads past the receiver ([R18](../threats/proxy-past-the-receiver.md))
- Server taken over through the webhook receiver ([R19](../threats/receiver-takeover.md))
