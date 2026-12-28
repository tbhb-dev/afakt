---
type: Security Control
title: "Packages token goes only to GitHub (C16)"
sidebar:
  order: 16
description: "The server sends the GitHub packages token only to GitHub, and refuses one that can do more than read packages."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-26"
x-afakt-id: 01maq2x1j5f7jaacjxbj4jkata
x-afakt-label: C16
x-afakt-tested: automated
x-afakt-values:
  - text: 366 days
    file: internal/adapter/outbound/secretprovider/githubpackages/account.go
    code: "366 * 24 * time.Hour"
x-afakt-relations:
  mitigates:
    - ../threats/packages-token-misuse.md
x-afakt-code:
  - file: internal/adapter/outbound/secretprovider/githubpackages/provider.go
    names: [New, Check]
  - file: internal/adapter/outbound/secretprovider/githubpackages/account.go
    names: [readAccount, readExpiration]
  - file: internal/adapter/outbound/registryhttp/registry.go
    names: [SignIn]
x-afakt-requirements:
  - id: narrow-token
    text: The server refuses a token with another scope or another account, and one without an end date.
    evidence:
      - test: internal/adapter/outbound/secretprovider/githubpackages/provider_internal_test.go#TestCheck
        shows: stand-in
  - id: own-address
    text: During a download, the token goes only to the registry's own address, over HTTPS.
    evidence:
      - test: internal/adapter/outbound/vmimage/image_test.go#TestSignInStaysHome
        shows: stand-in
  - id: no-redirect
    text: The check of a new token doesn't follow a redirect.
    evidence:
      - test: internal/adapter/outbound/secretprovider/githubpackages/provider_internal_test.go#TestCheck
        shows: stand-in
  - id: not-in-own-text
    text: The token isn't in the server's answers or its log.
    evidence:
      - test: internal/bootstrap/server/imagepulls_internal_test.go#TestImagePullRoute
        shows: stand-in
      - test: internal/adapter/outbound/vmimage/private_test.go#TestPrivateFailure
        shows: stand-in
  - id: own-user
    text: Another account on the computer can't start a download.
    evidence:
      - test: internal/adapter/inbound/httpapi/imagepulls_test.go#TestImagePullRefusesOthers
        shows: stand-in
---

# Packages token goes only to GitHub (C16)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R11](../threats/packages-token-misuse.md) | Yes |

## How it works

Before it saves a token, the server gets these facts from `api.github.com` and checks them:

- `tbhb-agent` is the token's account.
- `read:packages` is its only scope.
- Its end date is at most 366 days away.

For a download, the server signs in at `ghcr.io` and nowhere else. The registry can send it to another address for a part of the image, but the request there has no token. The caller gets the image's digest, without the token.

The audit log has an entry for each use, which the server writes before the download starts.

## Requirements

| What must be true | Tests |
| --- | --- |
| The server refuses a token with another scope or another account, and one without an end date. | `TestCheck` |
| During a download, the token goes only to the registry's own address, over HTTPS. | `TestSignInStaysHome` |
| The check of a new token doesn't follow a redirect. | `TestCheck` |
| The token isn't in the server's answers or its log. | `TestImagePullRoute`, `TestPrivateFailure` |
| Another account on the computer can't start a download. | `TestImagePullRefusesOthers` |

## Limits

- The token reads every package that its owner can read, because GitHub has no narrower classic token.
- The server checks the scope only when someone saves the token. Its owner can add scopes later.
- Any program of the user can start a download. It can choose any version of the image with a good signature.

## Source files

[`provider.go`](../../../../../../../../internal/adapter/outbound/secretprovider/githubpackages/provider.go) and [`account.go`](../../../../../../../../internal/adapter/outbound/secretprovider/githubpackages/account.go) check a new token. `SignIn` in [`registry.go`](../../../../../../../../internal/adapter/outbound/registryhttp/registry.go) decides which address gets it.
