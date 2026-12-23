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
    at: "2026-12-23T02:22:08Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-secret-rotate(1)

This page is a draft. Nobody has built this command yet.

## Name

afakt-secret-rotate - replace the value of a secret with a new one

## Synopsis

```text
afakt secret rotate NAME [--expires DATE] [--stdin] [--no-browser]
                    [--no-check] [--timeout DURATION] [--dry-run] [--json]
```

## Description

Runs the provider of the secret again, with the same links and questions as [`afakt secret create`](afakt-secret-create.1.md). This makes the next version. Name, ID, and description remain, and so do the profiles that use the secret. Running agents switch to the new value at their next request.

Until the server has checked and stored the new value, it uses the old one. If any step fails, nothing changes.

A sign-in has to be for the same account as before. For another account, create a second secret.

afakt can't revoke the old value at the service. The command prints where you can do that. After a theft, revoke the value there before you run this command.

You don't need this command for the usual refresh of a Codex or Antigravity sign-in. The server does that alone.

## Options

`--expires DATE`
: The day when the new value ends. Without this option, afakt forgets the old date.

`--stdin`
: Read a key from standard input without a prompt. A sign-in can't use this option.

`--no-browser`
: Print the link without opening it.

`--no-check`
: Store the value without a check.

`--timeout DURATION`
: Give up after this time. The default is `15m`.

`--dry-run`
: Check the secret, the provider, and the store, and stop there.

`--json`
: Write the secret as JSON on standard output. Links and questions go to standard error.

## JSON output

The same object as [afakt-secret-view(1)](afakt-secret-view.1.md), with the new `version`.

## Exit status

`0`
: The secret has the new value.

`1`
: The old value remains, or an option was wrong.

`2`
: You pressed Ctrl-C. The old value remains.

`4`
: The server needs you to sign in to afakt first.

## Examples

```console
$ afakt secret rotate anthropic-ci --expires 2027-12-31
Paste the new API key (it stays hidden):
Checking the key with Anthropic.
Rotated anthropic-ci from version 1 to 2.
It expires on 2027-12-31.
The old key still works at Anthropic. Delete it at:
  https://console.anthropic.com/settings/keys
```

A sign-in for the wrong account doesn't change the secret:

```console
$ afakt secret rotate codex-primary
Open this link and type the code:

  https://auth.openai.com/codex/device
  Code: EXAMPLE-CODE

Waiting for OpenAI. This stops in 15 minutes. Press Ctrl-C to cancel.
error: account-mismatch: You signed in as sam@example.com, and codex-primary belongs to robin@example.com.
Sign in with that account, or create a second secret:
  afakt secret create codex-login NAME
```

## Failures

`account-mismatch`
: Sign in with the account that the message shows.

`secret-refreshing`
: The server is refreshing this secret, and the wait took more than 60 seconds. Run the command again.

`value-refused`
: The service didn't accept the new value. The old value remains.

The failures of [`afakt secret create`](afakt-secret-create.1.md#failures) can happen here too, except `secret-exists`.

## See also

[afakt-secret(1)](afakt-secret.1.md), [afakt-secret-create(1)](afakt-secret-create.1.md), [afakt-secret-update(1)](afakt-secret-update.1.md)
