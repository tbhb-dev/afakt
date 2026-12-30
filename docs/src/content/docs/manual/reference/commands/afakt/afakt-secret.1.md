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
    at: "2026-12-23T04:44:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-secret(1)

This page is a draft of a command that nobody has built. The name `afakt secret` won't change. Everything after it can (proposed).

## Name

afakt-secret - create, list, replace, and delete the secrets that afakt uses

## Synopsis

```text
afakt secret create TYPE NAME
afakt secret list
afakt secret view NAME
afakt secret update NAME
afakt secret rotate NAME
afakt secret reveal NAME
afakt secret delete NAME
```

## Description

A secret is a credential that afakt uses for its own calls to a service, such as a Claude sign-in or an API key. afakt keeps the value in the system's keychain, or, if the server has [`AFAKT_SECRET_KEY_FILE`](afakt-server-start.1.md#environment), encrypted in its database. Agents never see a secret.

These commands talk to `afakt server` through its socket, so the server has to be running on the same machine. For a server on another machine, run them there over SSH.

`NAME` is the name of a secret, or its ID. Only `reveal` shows a value. You can't give a value as an option, because other programs can read a command line.

## Commands

[`afakt secret create`](afakt-secret-create.1.md)
: Create a secret by signing in or giving afakt a key.

[`afakt secret list`](afakt-secret-list.1.md)
: List secrets.

[`afakt secret view`](afakt-secret-view.1.md)
: Print everything about a secret except its value.

[`afakt secret update`](afakt-secret-update.1.md)
: Change the description or the expiry date.

[`afakt secret rotate`](afakt-secret-rotate.1.md)
: Replace the value, and keep everything else.

[`afakt secret reveal`](afakt-secret-reveal.1.md)
: Show the value of a secret to a person.

[`afakt secret delete`](afakt-secret-delete.1.md)
: Delete a secret and its value.

## Exit status

`0`
: The command did what you asked.

`1`
: The command failed, or an option was wrong. Standard error has a line `error: CODE: MESSAGE`, and the next step.

`2`
: You pressed Ctrl-C. It ends a check, but the server finishes a save that has started.

`4`
: The server needs you to sign in to afakt first.

## Examples

[Store a Codex sign-in](afakt-secret-create.1.md#store-a-codex-sign-in-through-the-server) through the server's Unix socket and use it with an LLM profile.

[Store a GitHub packages token](afakt-secret-create.1.md#store-a-github-packages-token-through-the-server) through the server's Unix socket.

## Failures

These can happen with every command in this group:

`server-unreachable`
: Start the server with `afakt server start`.

`secret-not-found`
: No secret has that name. The message lists the closest names.

`not-allowed`
: Your account can't do this, or `AFAKT_SERVER` names a server on another machine.

`audit-unavailable`
: The server can't write its audit log and refuses the call. Check the server's database.

`internal-error`
: afakt has a mistake. The server's log says where.

## See also

[afakt(1)](afakt.1.md), [afakt-server(1)](afakt-server.1.md), [afakt.toml(5)](afakt.toml.5.md), [When something fails](../../../guides/when-something-fails.md)
