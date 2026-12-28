---
type: Asset
title: "Model credential (AF8)"
sidebar:
  order: 8
description: "The user's credential for a model provider, which an LLM profile names."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01manwjcm3ee2byv497g52stk5
x-afakt-label: AF8
x-afakt-asset-class: restricted
x-afakt-relations:
  crosses:
    - ../boundaries/server-to-model-provider.md
  protected-by:
    - ../controls/credential-in-the-server.md
    - ../controls/private-model-socket.md
---

# Model credential (AF8)

The user's credential for a model provider, which an LLM profile names. For Claude Code, it's a token. For Codex, it's the whole file `auth.json` of a ChatGPT sign-in. For `agy`, it's the file `antigravity-oauth-token-unified` of a Google sign-in. Both files also have a refresh token.

| Class | Crosses |
| --- | --- |
| Restricted | [TB7](../boundaries/server-to-model-provider.md) |

## Location

The user's keychain, and the server's memory from the first use on. How a credential gets into the keychain isn't part of this model yet.

During renewal, the server gives `agy` a copy of its sign-in in a private temporary home. `agy` uses the refresh token to contact Google.

## When it's destroyed

The copy in memory goes away when the server stops. afakt has no command that deletes the one in the keychain. An `agy` access token has an end date, and the server refuses to use it after that. Only the provider can [make a credential worthless](../../../../manual/guides/workloads/stop-model-use.md#2-make-the-token-worthless).

After the server makes the replacement current, it deletes the old keychain item. It removes the temporary home when the renewal ends.

## Controls

The server gives it only to the provider ([C12](../controls/credential-in-the-server.md)). From a Codex sign-in, it sends the access token and the account ID, and never the refresh token. An `agy` sign-in gives it only the access token to send. Only the user's own programs can use it through the server ([C13](../controls/private-model-socket.md)).
