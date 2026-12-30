---
type: Asset
title: "Webhook secret (AF14)"
sidebar:
  order: 14
description: "The key that GitHub signs webhooks with, and that the server checks them against."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-29"
x-afakt-id: 01mb27y1czfmp95gx5tygh6b3e
x-afakt-label: AF14
x-afakt-asset-class: confidential
x-afakt-relations:
  protected-by:
    - ../controls/webhook-signature.md
---

# Webhook secret (AF14)

The key that GitHub signs each webhook with. The server checks the signature with the same key.

| Class | Crosses |
| --- | --- |
| Confidential | None |

Only signatures made with it cross [TB13](../boundaries/webhook-sender-to-server.md), never the secret.

## Location

The server's [secret store](../../architecture/secrets/index.md), with the type `github-webhook-secret`. afakt refuses one with fewer than 32 characters. The server reads it at its start and after each new one, and keeps it in memory. GitHub has a copy too.

## When it's destroyed

The copy in memory ends with the server, or when the server takes a newer secret. The item stays in the store, because afakt can't delete a secret yet. To replace the secret, store another one and change it on GitHub.

## Controls

The server's code holds it in a type that prints only a mask ([C19](../controls/webhook-signature.md)).

With the secret and a way to the route, anyone can [make up webhooks](../threats/forged-webhook.md).
