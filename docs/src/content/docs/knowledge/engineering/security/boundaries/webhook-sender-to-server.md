---
type: Trust Boundary
title: "Webhook sender to the server (TB13)"
sidebar:
  order: 13
description: "GitHub, or anyone else who reaches the address, sends the server a webhook."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-30"
x-afakt-id: 01mb27y1ckejn9wq0sa04gqr67
x-afakt-label: TB13
x-afakt-relations:
  goes-from:
    - ../zones/internet.md
  goes-to:
    - ../zones/user-account.md
  protected-by:
    - ../controls/webhook-signature.md
---

# Webhook sender to the server (TB13)

From [Z6](../zones/internet.md) to [Z3](../zones/user-account.md). The sender opens the connection to `POST /webhooks/github` on `afakt-server`. It's meant to be GitHub, but anyone who reaches the address can send a request.

The route has a listener of its own, which the server opens only with `server.webhook_address`. Even without a [secret](../assets/webhook-secret.md), the receiver there answers 401 without reading the body. For the address, the server accepts only a loopback, Tailscale, or private one, so GitHub needs a proxy or a tunnel that the operator sets up.

## Attack surface

| Entry point | Data |
| --- | --- |
| Request to the server | A body of JSON with its signature, and headers that name the event and the delivery. In a real webhook, strangers can write some of the text, such as a title or a branch name |
| Answer to the sender | A status without a body from the route |

## What protects it

Only a body that the secret signed gets through, up to a size limit, and the event keeps numbers, a commit's ID, and times from it ([C19](../controls/webhook-signature.md)). Headers aren't part of the signature.

The listener limits the number of connections, and the time for a header and a body. Behind it, the receiver limits the bodies in memory, and the rate of signed webhooks. Requests arrive over plain HTTP, so encryption is the job of whatever is in front of the server.

The listener has no other route. A tunnel service or a proxy in front of it sees each webhook, and can drop it. One that [leads somewhere else](../threats/proxy-past-the-receiver.md) opens more than this route. Let it pass on only `/webhooks/github`, and [don't open the route to the internet yet](../../architecture/github-webhooks/index.md#today).
