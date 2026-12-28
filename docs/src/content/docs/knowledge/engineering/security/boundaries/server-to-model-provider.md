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
x-afakt-values:
  - text: 45 seconds
    file: internal/app/secrets/secrets.go
    code: "agyRenewalLimit = 45 * time.Second"
  - text: five minutes
    file: internal/app/secrets/secrets.go
    code: "codexRenewalLimit = 5 * time.Minute"
---

# Server to the model provider (TB7)

From [Z3](../zones/user-account.md) to [Z5](../zones/model-provider.md).

## What crosses

The model requests with the user's credential, and the provider's answers. The server passes the answers on to the guest. During renewal, the server runs the installed `agy` or `codex` tool in a private temporary home, which has the whole sign-in with its refresh token. `agy` sends its own requests to Google with it, and `codex` to OpenAI. The tool writes the new sign-in to a file there.

## What protects it

For forwarded model requests, the gateway uses HTTPS to fixed names and checks the provider's certificate and address ([C12](../controls/credential-in-the-server.md)). For renewal, `agy` and `codex` control their own connections. The server doesn't check what the requests contain ([R8](../threats/data-sent-out-by-a-guest.md)). On a Mac, it runs `agy` only with Google's signature, and `codex` only with OpenAI's. Time is limited, too. The server ends `agy` after at most 45 seconds, and `codex` after at most five minutes. A new Codex sign-in needs the same account ID in its file and has to end later, but the server doesn't compare the account in the new token.
