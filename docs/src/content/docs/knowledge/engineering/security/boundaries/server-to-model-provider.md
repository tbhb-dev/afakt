---
type: Trust Boundary
title: "Server to the model provider (TB7)"
sidebar:
  order: 7
description: "The model requests with the user's credential, and the provider's answers."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01manwjcmkfjbvf5p91trcmq92
x-afakt-label: TB7
x-afakt-relations:
  goes-from:
    - ../zones/user-account.md
  goes-to:
    - ../zones/model-provider.md
  protected-by:
    - ../controls/credential-in-the-server.md
---

# Server to the model provider (TB7)

From [Z3](../zones/user-account.md) to [Z5](../zones/model-provider.md).

## What crosses

The model requests with the user's credential, and the provider's answers. The server passes the answers on to the guest. During renewal, the server runs the installed `agy` tool, which sends its own requests to Google with the stored sign-in.

## What protects it

For forwarded model requests, the gateway uses HTTPS to fixed names and checks the provider's certificate and address ([C12](../controls/credential-in-the-server.md)). For renewal, `agy` controls its own Google connections. The server doesn't check what the requests contain ([R8](../threats/data-sent-out-by-a-guest.md)).
