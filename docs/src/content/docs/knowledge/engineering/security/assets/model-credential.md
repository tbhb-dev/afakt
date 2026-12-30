---
type: Asset
title: "Model credential (AF8)"
sidebar:
  order: 8
description: "The user's credential for a model provider, which an LLM profile names."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-28"
x-afakt-id: 01manwjcm3ee2byv497g52stk5
x-afakt-label: AF8
x-afakt-asset-class: restricted
x-afakt-relations:
  crosses:
    - ../boundaries/server-to-model-provider.md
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

# Model credential (AF8)

The user's credential for a model provider, which an LLM profile names. For Claude Code, it's a token. For Codex, it's the whole file `auth.json` of a ChatGPT sign-in. For `agy`, it's the file `antigravity-oauth-token-unified` of a Google sign-in. Both files also have a refresh token.

| Class | Crosses |
| --- | --- |
| Restricted | [TB7](../boundaries/server-to-model-provider.md) |

## Location

The user's keychain or, on a server with a [key file](../../architecture/secrets/stores.md#linux-server), its database, encrypted with a key that isn't there. Whoever gets both has every credential. From the first use on, it's also in the server's memory. How a credential gets into the store isn't part of this model yet.

During renewal, the server gives `agy` or `codex` a copy of its whole sign-in, with the refresh token, in a private temporary home. `agy` uses the refresh token to contact Google, and `codex` sends its own to OpenAI.

## When it's destroyed

The copy in memory goes away when the server stops. afakt has no command that deletes the stored one. An `agy` or Codex access token has an end date, and the server refuses to use it after that. Only the provider can [make a credential worthless](../../../../manual/guides/workloads/stop-model-use.md#2-make-the-token-worthless).

After the server makes the replacement current, it deletes the old item in the store. It removes the temporary home when the renewal ends, also after a failure. Each tool has a time limit: 45 seconds for `agy`, and five minutes for `codex`. The home stays longer in one case. While the server retries a save that failed, it keeps the home, and if the server ends first, its next start removes it.

## Controls

The server sends it only to the provider ([C12](../controls/credential-in-the-server.md)). For a renewal, it also gives the sign-in to the provider's own tool. Model requests never have the refresh token. From a Codex sign-in, the server sends the access token and the account ID, and from an `agy` sign-in only the access token. The refresh token goes to the provider through `agy` or `codex`, during a renewal.
