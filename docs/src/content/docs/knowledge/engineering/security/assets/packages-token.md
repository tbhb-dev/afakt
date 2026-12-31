---
type: Asset
title: "GitHub packages token (AF11)"
sidebar:
  order: 11
description: "The classic GitHub token that reads afakt's private image."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-25"
x-afakt-id: 01maq2x1hmfr7b5akjck5q333s
x-afakt-label: AF11
x-afakt-asset-class: restricted
x-afakt-values:
  - text: 366 days
    file: internal/adapter/outbound/secretprovider/githubpackages/account.go
    code: "366 * 24 * time.Hour"
x-afakt-relations:
  crosses:
    - ../boundaries/server-to-registry.md
    - ../boundaries/server-to-signature-services.md
  protected-by:
    - ../controls/packages-token-stays-with-github.md
---

# GitHub packages token (AF11)

A classic token of the account `tbhb-agent`. The server uses it to download [afakt's private image](../../architecture/workloads/container-images.md#sign-in-to-a-private-registry), which has the agents. It can read every package that this account can read, and it can't write.

| Class | Crosses |
| --- | --- |
| Restricted | [TB9](../boundaries/server-to-registry.md), [TB10](../boundaries/server-to-signature-services.md) |

## Location

The user's keychain or, on a server with a [key file](../../architecture/secrets/stores.md#linux-server), its database in encrypted form. It's also in the server's memory during a check or a download. It can stay in that memory afterward, because the server doesn't overwrite each copy.

## When it's destroyed

It ends at its own date, at most 366 days after the server checked it. afakt has no command that deletes it from the store. Its owner can delete it at GitHub, which makes every copy worthless.

## Controls

The server sends it only to GitHub, and refuses a token that can do more than read packages ([C16](../controls/packages-token-stays-with-github.md)).
