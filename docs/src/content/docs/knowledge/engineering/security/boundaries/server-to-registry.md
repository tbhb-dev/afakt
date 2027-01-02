---
type: Trust Boundary
title: "Server to the registry (TB9)"
sidebar:
  order: 9
description: "The private image with its signatures, and the GitHub packages token."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-30"
x-afakt-id: 01maq2x1hqegq8a5cphvrjpt04
x-afakt-label: TB9
x-afakt-relations:
  goes-from:
    - ../zones/user-account.md
  goes-to:
    - ../zones/image-registry.md
  protected-by:
    - ../controls/private-image-signature.md
    - ../controls/packages-token-stays-with-github.md
---

# Server to the registry (TB9)

From [Z3](../zones/user-account.md) to [Z4](../zones/image-registry.md).

## Attack surface

| Entry point | Data |
| --- | --- |
| Sign-in to the registry | The GitHub packages token |
| Answers of the registry | The private image and its signatures |

This happens each time `afakt workload create` or `run` with `--local` uses the private image, and each time a named worker of the new programs prepares an instance of it. `afakt-server-next` also signs in when somebody creates a workload from the image, to read its index or manifest and configuration. It checks no signature then, and uses nothing from the answer but the processors. The command sends `POST /api/v1/image-pulls` to the server's Unix socket. Any other program of the user can send that request too.

## What protects it

HTTPS, and a check of who signed the image ([C15](../controls/private-image-signature.md)). The token goes only to the registry's own address ([C16](../controls/packages-token-stays-with-github.md)).

The server reads the registry's answers in the same process that has the model credential. That process has no sandbox. A bug in the code that reads them could give the credential to whoever controls the answers.
