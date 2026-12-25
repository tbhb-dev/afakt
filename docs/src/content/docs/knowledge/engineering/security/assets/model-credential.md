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

The user's credential for a model provider, which an LLM profile names. For Claude Code, it's a token. For Codex, it's the whole file `auth.json` of a ChatGPT sign-in. For `agy`, it's the file `antigravity-oauth-token`. Both sign-in files contain refresh tokens.

| Class | Crosses |
| --- | --- |
| Restricted | [TB7](../boundaries/server-to-model-provider.md) |

## Location

The user's keychain, and the server's memory from the first use on. During renewal, the server also gives `agy` a copy in a private temporary home.

## When it's destroyed

The copy in memory goes away when the server stops. After renewal, the server deletes the old keychain item and removes the temporary home after saving the replacement. Only the provider can [make it worthless](../../../../manual/guides/workloads/stop-model-use.md#2-make-the-token-worthless).

## Controls

The gateway sends the access token with every model request that uses an `agy` or Codex profile's placeholder ([C12](../controls/credential-in-the-server.md)). Codex requests also get the account ID. During renewal, `agy` uses the refresh token to contact Google. Only the user's own programs can use the credential through the server ([C13](../controls/private-model-socket.md)).
