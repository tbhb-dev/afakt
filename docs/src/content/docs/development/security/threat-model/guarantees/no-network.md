---
type: Host Guarantee
title: "No network (G1)"
sidebar:
  order: 1
description: "The guest has no access to a network, and the host doesn't open connections for it."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gsnejn9864q2ph96rf5
x-afakt-label: G1
---

# No network (G1)

The guest has no access to a network, and the host doesn't open connections for it. This is true whatever the guest does, unless it takes over a process on the Mac.

## Upheld by

- Short device list ([C2](../../controls/short-device-list.md))
- One kind of guest request ([C4](../../controls/one-kind-of-guest-request.md))
