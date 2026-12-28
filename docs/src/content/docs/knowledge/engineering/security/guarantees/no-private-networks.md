---
type: Host Guarantee
title: "No private networks (G1)"
sidebar:
  order: 1
description: "The host opens connections for a guest only to public addresses and to private ones that the user allowed, and no other computer can connect to the guest."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mafc4gsnejn9864q2ph96rf5
x-afakt-label: G1
---

# No private networks (G1)

The host opens connections for a guest only to public addresses. It refuses private addresses, the computer's own, and each network that the computer has an interface in. For one workload, the user can open the port of a private IPv4 address. That doesn't work for the computer's own addresses. With an LLM profile, there's one more target: `llm.afakt.internal`, where the supervisor itself answers and passes model requests on to the user's own server.

Other computers can't connect to the guest.

afakt doesn't limit [what a program sends out](../threats/data-sent-out-by-a-guest.md). Some public addresses can belong to the user's own site, and [C14](../controls/public-addresses-only.md) lists those that it doesn't refuse.

This is true whatever the guest does, unless it takes over a process on the computer.

## Upheld by

- Short device list ([C2](../controls/short-device-list.md))
- One kind of request from the guest ([C4](../controls/one-kind-of-guest-request.md))
- Public addresses only ([C14](../controls/public-addresses-only.md))
