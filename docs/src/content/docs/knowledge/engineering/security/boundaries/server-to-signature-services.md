---
type: Trust Boundary
title: "Server to the token and signature services (TB10)"
sidebar:
  order: 10
description: "The check of the GitHub packages token, and the keys for checking signatures."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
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

## What crosses

When someone saves a packages token, the server sends it to `api.github.com`. The answer has the token's account, scope, and end date.

During a download of the private image, the server fetches the list of trusted keys from `sigstore`. That request says nothing about the image.

## What protects it

HTTPS for both. The server doesn't follow a redirect from `api.github.com` ([C16](../controls/packages-token-stays-with-github.md)). The list of keys has signatures too, which the server checks against a list that's built into afakt ([C15](../controls/private-image-signature.md)).
