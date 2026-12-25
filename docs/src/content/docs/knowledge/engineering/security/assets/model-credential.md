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

The user's credential for a model provider, which an LLM profile names. It's a token for Claude Code.

| Class | Crosses |
| --- | --- |
| Restricted | [TB7](../boundaries/server-to-model-provider.md) |

## Location

The user's keychain, and the server's memory from the first use on. How a credential gets into the keychain isn't part of this model yet.

## When it's destroyed

The copy in memory goes away when the server stops. afakt has no command that deletes the one in the keychain. Only the provider can [make it worthless](../../../../manual/guides/workloads/stop-model-use.md#2-make-the-token-worthless).

## Controls

The server gives it only to the provider ([C12](../controls/credential-in-the-server.md)). Only the user's own programs can use it through the server ([C13](../controls/private-model-socket.md)).
