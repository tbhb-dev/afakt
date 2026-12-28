---
type: Threat Actor
title: "Somebody on the network (TA4)"
sidebar:
  order: 4
description: "Somebody who can read what crosses a network between the user's computer and a service."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-28"
x-afakt-id: 01maz0htape8xa0fnvvqqq36fz
x-afakt-label: TA4
x-afakt-threat-actor-priority: low
---

# Somebody on the network (TA4)

Somebody who can read what crosses a network between the user's computer and a service.

| Priority |
| --- |
| Low |

## Starts with

Access to a network on the way, such as a shared one. They have no account on the user's computers.

## Wants

A token that works elsewhere, or to know what the user does.

## Threats

- Telemetry read by others ([R5](../threats/telemetry-read-by-others.md))
