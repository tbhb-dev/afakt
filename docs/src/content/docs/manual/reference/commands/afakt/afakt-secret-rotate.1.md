---
type: CLI Reference
title: afakt-secret-rotate(1)
sidebar:
  label: afakt secret rotate
  order: 7.5
description: Replace the value of a secret with a new one.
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

# afakt-secret-rotate(1)

This page is a draft of a command that nobody has built. Its name and options can still change (proposed).

## Name

afakt-secret-rotate - replace the value of a secret with a new one

## Synopsis

```text
afakt secret rotate NAME [--expires DATE] [--stdin] [--no-browser]
                    [--skip-check] [--timeout DURATION] [--dry-run] [--json]
```

## Description

Asks for a new value, with the same links and questions as [`afakt secret create`](afakt-secret-create.1.md), and makes the next version. Name, ID, and description remain, and so do the profiles that use the secret. Running agents switch to the new value at their next request. If any step fails, the server goes on with the old value.

A Codex or Antigravity sign-in has to be for the same account as before. For another account, create a second secret. afakt can't tell which account a Claude token or an API key belongs to.

afakt can't revoke the old value at the service. The command prints where you can do that. After a theft, revoke the value there before you run this command.

You don't need this command for the usual refresh of a Codex or Antigravity sign-in. The server does that alone.

To replace a `github-packages-token` today, [store a token under a new name](afakt-secret-create.1.md#store-a-github-packages-token-through-the-server). The server checks the replacement before saving it.

## Options

`--expires DATE`
: The day when the new value ends. Without this option, afakt forgets the old date.

`--stdin`
: Read a key or token from standard input without a prompt. `codex-login` and `agy-login` can't use this option.

`--no-browser`, `--skip-check`, `--timeout DURATION`, `--dry-run`, `--json`
: The same as for [`afakt secret create`](afakt-secret-create.1.md#options).

## Exit status

`0`
: The secret has the new value.

[afakt-secret(1)](afakt-secret.1.md#exit-status) explains the others.

## Examples

```console
$ afakt secret rotate anthropic-ci --expires 2027-12-31
Paste the new API key (it stays hidden), then press Ctrl+D:
Checking the key with one short request, which costs about 0.1 cents.
Rotated anthropic-ci from version 1 to 2.
It expires on 2027-12-31.
The old key still works at Anthropic. Delete it at:
  https://platform.claude.com/keys/api-keys
```

## Failures

`account-mismatch`
: Sign in with the account that the message shows, or create a second secret.

The failures of [`afakt secret create`](afakt-secret-create.1.md#failures) can happen here too, except `secret-exists`.

## See also

[afakt-secret(1)](afakt-secret.1.md), [afakt-secret-create(1)](afakt-secret-create.1.md), [afakt-secret-update(1)](afakt-secret-update.1.md)
