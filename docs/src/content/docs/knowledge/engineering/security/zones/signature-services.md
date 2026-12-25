---
type: Trust Zone
title: "The token and signature services (Z6)"
sidebar:
  order: 6
description: "The services that tell the server whose a packages token is and who signed an image."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01maq2x1hyebdac9fysdd70tj3
x-afakt-label: Z6

---

# The token and signature services (Z6)

The services that tell the server whose a packages token is and who signed an image.

| Trust |
| --- |
| External |

GitHub's API knows the owner of a token. `sigstore` publishes the keys that show who signed an image.

## Boundaries

- Server to the token and signature services ([TB9](../boundaries/server-to-signature-services.md))
