---
type: CLI Reference
title: afakt-llm-profile-create(1)
sidebar:
  label: afakt llm profile create
  order: 1.6
description: Create an LLM profile from a saved secret.
tags: [afakt, cli, secrets]
status: stable
updated: "2026-12-25"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-25T00:22:11Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-llm-profile-create(1)

## Name

afakt-llm-profile-create - create an LLM profile from a saved secret

## Synopsis

```text
afakt llm profile create LLM-PROVIDER NAME [--secret SECRET]
```

## Description

Creates an [LLM profile](afakt-llm-profile.1.md#description) from a secret that the server already has. The server then loads that secret once, because a locked keychain or a refused permission would otherwise only show up when an agent needs the profile. When the profile works, `Profile claude-code:primary is ready.` goes to standard output.

macOS can ask for your permission to use the secret. Choose **Always Allow**, or it asks again later. After a second without an answer, a reminder appears on standard error, and the command keeps waiting.

The command needs a running [`afakt server`](afakt-server-start.1.md) on the same computer. It finds the server through the `socket` key in [the `[server]` table](afakt.toml.5.md#the-server-table), which has a default on a Mac. Saving a secret works only on a Mac so far.

No command saves a secret yet. Send a Claude token to the server with [`POST /api/v1/secrets`](afakt-server-start.1.md#description) first.

## Arguments

`LLM-PROVIDER`
: One of `agy`, `anthropic-api`, `claude-code`, `codex`, `gemini-api`, and `openai-api`. The server can save a secret only for `claude-code` so far.

`NAME`
: The name of the new profile. It has 1 to 63 lowercase letters, digits, and hyphens, and starts with a letter. No other profile of the same provider can have it.

## Options

`--secret SECRET`
: Use the saved secret with this name or ID. Without it, the command fails and lists the secrets that work with the provider.

## Exit status

`0`
: The profile is ready.

`1`
: The command failed. If the message says that the profile exists now, don't create it again.

`2`
: An interrupt stopped the command. The message says if the server has already created the profile, or may have.

## Failures

These happen before the command creates a profile:

`usage`
: The provider or the name is wrong.

`server-unreachable`
: Start the server with `afakt server start`.

`profile-exists`
: A profile has this name already. The message has a command with another name, unless yours has 62 or 63 characters.

`secret-required`, `secret-not-found`, `secret-type-mismatch`
: Choose one of the secrets in the message. It never repeats an unknown `SECRET`, in case you pasted a token there.

`server-stopped`, `server-timeout`, and `interrupted` can happen at any time. If the message says that the server may have saved something, run the same command again. When it fails with `profile-exists`, the first one worked.

This can happen at any time too:

`version-mismatch`
: The server and `afakt` have different versions, and `afakt` can't read the server's answer. If the server is older, stop the process in the message, and start the server again with `afakt server start`. Stopping it also ends the jobs in the built-in Temporal and breaks off open model requests. If `afakt` is older, update it. Then run the command again. When it fails with `profile-exists`, the first one worked.

In these cases, the profile exists, but the server can't use its secret:

`secret-store-locked`
: macOS has locked the keychain, or nobody answered its question within 30 seconds. Log in at the Mac, or run `security unlock-keychain`. If macOS asks again, choose **Always Allow**. The profile then works by itself.

`secret-store-denied`
: You or macOS refused access to the secret. Restart the server. The next time something uses the profile, choose **Always Allow**.

`secret-needs-rotation`
: The provider no longer accepts the secret. Save a new one, and create a profile with another name.

`secret-missing`, `secret-deleted`
: The keychain no longer has the value. Save a new secret, and create a profile with another name.

`secret-store-unavailable`, `audit-unavailable`
: The server can't use the keychain or its audit log. The server's log can say why.

## Examples

```console
$ afakt llm profile create claude-code primary --secret claude-code-primary
Profile claude-code:primary is ready.
```

## See also

[afakt-llm-profile(1)](afakt-llm-profile.1.md), [afakt-server-start(1)](afakt-server-start.1.md), [afakt.toml(5)](afakt.toml.5.md)
