---
type: Asset
title: "Model requests and answers (AF9)"
sidebar:
  order: 9
description: "What programs in a workload send to the model provider, and what comes back."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01manwjcm7fr39qvjbj38ncr91
x-afakt-label: AF9
x-afakt-asset-class: confidential
x-afakt-relations:
  crosses:
    - ../boundaries/guest-to-supervisor.md
    - ../boundaries/supervisor-to-server.md
    - ../boundaries/server-to-model-provider.md
  protected-by:
    - ../controls/one-kind-of-guest-request.md
    - ../controls/private-model-socket.md
---

# Model requests and answers (AF9)

What programs in a workload send to the model provider, and what comes back. An agent's requests contain the user's prompts and the files that it reads.

| Class | Crosses |
| --- | --- |
| Confidential | [TB2](../boundaries/guest-to-supervisor.md), [TB6](../boundaries/supervisor-to-server.md), [TB7](../boundaries/server-to-model-provider.md) |

## Location

The memory of the supervisor and the server, while a request runs. afakt doesn't save them. The provider has its own rules for what it keeps.

## When it's destroyed

On the computer, with the end of each request.

## Controls

The supervisor passes them only to the user's own server ([C13](../controls/private-model-socket.md)), and that sends them only to the provider. Only connections to the model's own name get to the model proxy ([C4](../controls/one-kind-of-guest-request.md)). A program that has the text of a request can still [send it elsewhere](../threats/data-sent-out-by-a-guest.md).
