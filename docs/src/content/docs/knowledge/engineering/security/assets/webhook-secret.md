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

The secret comes from the file that `AFAKT_WEBHOOKS_GITHUB_SECRET_FILE` names. Until afakt's secret store has a type for the secrets of GitHub's webhooks, put only a test value in that file.

The server reads the file once, at its start, and keeps the secret in memory. It removes one line break at the end. It doesn't check who else can read the file, or how long the secret is. GitHub has a copy too.

## When it's destroyed

The copy in memory ends with the server. afakt doesn't delete the file. To replace the secret, change it at GitHub and in the file, and restart the server.

## Controls

The server's code holds it in a type that prints only a mask ([C19](../controls/webhook-signature.md)).

With the secret and a way to the route, anyone can [make up webhooks](../threats/forged-webhook.md).
