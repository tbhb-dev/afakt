---
type: CLI Reference
title: afakt-secret(1)
sidebar:
  label: afakt secret
  order: 7
description: Create, list, replace, and delete the secrets that afakt uses.
tags: [afakt, cli, secrets]
status: draft
updated: "2026-12-23"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-23T02:22:08Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-secret(1)

This page is a draft. Nobody has built this command yet.

## Name

afakt-secret - create, list, replace, and delete the secrets that afakt uses

## Synopsis

```text
afakt secret create PROVIDER NAME
afakt secret list
afakt secret view NAME
afakt secret update NAME
afakt secret rotate NAME
afakt secret decrypt NAME
afakt secret delete NAME
```

## Description

A secret is a credential that afakt uses for its own calls to a service, such as a Claude sign-in or an API key. afakt keeps the value in a secret store, which is the system's keychain unless the server's configuration names another. Agents never see a secret, and their command, `af`, can't manage one.

These commands talk to `afakt server`, which has to be running. Without other settings, they use the socket of the server on this computer. `AFAKT_SERVER` gives the address of another server.

`NAME` is the name of a secret, or its ID.

Only `decrypt` shows a value. You can't give a value as an option, because other programs can read a command line.

To replace the value and keep everything else, use `rotate`. Use `update` to change the description or the expiry date.

## Commands

<!-- vale ai-tells-experimental.SentenceStartRepetition = NO -->

[`afakt secret create`](afakt-secret-create.1.md)
: Create a secret with a provider.

[`afakt secret decrypt`](afakt-secret-decrypt.1.md)
: Show the value of a secret.

[`afakt secret delete`](afakt-secret-delete.1.md)
: Delete a secret and its value.

[`afakt secret list`](afakt-secret-list.1.md)
: List secrets.

[`afakt secret rotate`](afakt-secret-rotate.1.md)
: Replace the value of a secret.

[`afakt secret update`](afakt-secret-update.1.md)
: Change the description or the expiry date.

[`afakt secret view`](afakt-secret-view.1.md)
: Show a secret without its value.

<!-- vale ai-tells-experimental.SentenceStartRepetition = YES -->

## Exit status

`0`
: The command did what you asked.

`1`
: The command failed, or an option was wrong. Standard error has a line `error: CODE: MESSAGE`, and the next step.

`2`
: You pressed Ctrl-C.

`4`
: The server needs you to sign in to afakt first.

## Examples

Sign in to Codex, look at the result, and replace the sign-in later:

```sh
afakt secret create codex-login codex-primary
afakt secret view codex-primary
afakt secret rotate codex-primary
```

Use a secret in the server's configuration:

```toml
[webhooks.github]
secret = "secret:github-webhook"
```

## Failures

These can happen with every command in this group:

`server-unreachable`
: Start the server with `afakt server start`, or check `AFAKT_SERVER`.

`secret-not-found`
: No secret has that name. `afakt secret list` shows them all.

`not-allowed`
: Your account can't do this, or the server accepts these commands only on its own machine.

`audit-unavailable`
: The server can't write its audit log and refuses the call. Check the server's database.

## See also

[afakt(1)](afakt.1.md), [afakt-server(1)](afakt-server.1.md), [afakt.toml(5)](afakt.toml.5.md)
