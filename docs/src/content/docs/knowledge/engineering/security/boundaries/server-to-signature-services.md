---
type: Trust Boundary
title: "Server to the token and signature services (TB10)"
sidebar:
  order: 10
description: "The check of the GitHub packages token, and the keys for checking signatures."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-30"
x-afakt-id: 01maq2x1hvfbtseqq9z7x458re
x-afakt-label: TB10
x-afakt-relations:
  goes-from:
    - ../zones/user-account.md
  goes-to:
    - ../zones/signature-services.md
  protected-by:
    - ../controls/private-image-signature.md
    - ../controls/packages-token-stays-with-github.md
---

# Server to the token and signature services (TB10)

From [Z3](../zones/user-account.md) to [Z7](../zones/signature-services.md).

## Attack surface

| Entry point | Data |
| --- | --- |
| `api.github.com`, when someone saves a packages token | The server sends the token. The answer has the token's account, scope, and end date |
| `sigstore`, during a download of the private image | The list of trusted keys. The request says nothing about the image |

## What protects it

HTTPS for both. The server doesn't follow a redirect from `api.github.com` ([C16](../controls/packages-token-stays-with-github.md)). The list of keys has signatures too, which the server checks against a list that's built into afakt ([C15](../controls/private-image-signature.md)).
