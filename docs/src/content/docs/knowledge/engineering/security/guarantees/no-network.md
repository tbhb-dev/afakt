---
type: Host Guarantee
title: "No network (G1)"
sidebar:
  order: 1
description: "The guest has no network. With an LLM profile, it can send requests to the model provider, and to nothing else."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01mafc4gsnejn9864q2ph96rf5
x-afakt-label: G1
---

# No network (G1)

The guest has no network. Without an LLM profile, the host doesn't open connections for it.

With one, the guest can connect to `llm.afakt.internal` on port 443. The user's own server sends those requests to the model provider. [What a program sends there](../threats/data-sent-to-the-model-provider.md) isn't limited.

This is true whatever the guest does, unless it takes over a process on the Mac.

## Upheld by

- Short device list ([C2](../controls/short-device-list.md))
- One kind of request from the guest ([C4](../controls/one-kind-of-guest-request.md))
