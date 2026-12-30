---
type: Threat Actor
title: "Somebody on the network (TA4)"
sidebar:
  order: 4
description: "Somebody who can read what crosses a network between the user's computer and a service, or who has a device in the user's private network."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-29"
x-afakt-id: 01maz0htape8xa0fnvvqqq36fz
x-afakt-label: TA4
x-afakt-threat-actor-priority: low
---

# Somebody on the network (TA4)

Somebody who can read what crosses a network between the user's computer and a service, or who has a device in the user's private network.

| Priority |
| --- |
| Low |

## Starts with

Access to the private network, or to another one on the way, such as a café's. They don't have an account on the user's computers. If a proxy or tunnel opens the server's [webhook route](../boundaries/webhook-sender-to-server.md) to the internet, anyone there can send to it too.

## Wants

A token that works elsewhere, or to know what the user does.

## Threats

- Telemetry read by others ([R5](../threats/telemetry-read-by-others.md))
- Web UI used by others ([R13](../threats/web-ui-used-by-others.md))
- Forged webhook ([R14](../threats/forged-webhook.md))
- Repeated webhook ([R15](../threats/repeated-webhook.md))
- Flood of webhooks ([R16](../threats/webhook-flood.md))
