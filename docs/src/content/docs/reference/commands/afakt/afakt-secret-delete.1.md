---
type: CLI Reference
title: afakt-secret-delete(1)
sidebar:
  label: afakt secret delete
  order: 7.7
description: Delete a secret and its value.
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

# afakt-secret-delete(1)

This page is a draft. Nobody has built this command yet.

## Name

afakt-secret-delete - delete a secret and its value

## Synopsis

```text
afakt secret delete NAME [--force] [--yes] [--dry-run] [--json]
```

## Description

Deletes every version of the value from the store and removes the secret from the list. You can't undo this. Entries in the audit log remain, and the name is free for a new secret.

You have to confirm. While a gateway profile or a setting still uses the secret, `delete` refuses, unless you add `--force`.

afakt can't revoke the value at the service. The command prints where you can do that.

## Options

`--force`
: Delete the secret even if something uses it. Agents that depend on it get errors from their next model request on.

`--yes`
: Don't ask. Without a terminal, you have to add this option.

`--dry-run`
: Show what uses the secret, and stop there.

`--json`
: Write the result as JSON.

## JSON output

One object with `schema_version`, which is `v1`, and `secret`, with `id`, `name`, and the `state` `deleted`. If the store didn't answer, `state_reason` is `cleanup-pending`.

## Exit status

`0`
: The secret no longer exists. If the store didn't answer, the server deletes the value later, and a note on standard error says so.

`1`
: The secret still exists, or an option was wrong.

`2`
: You pressed Ctrl-C.

`4`
: The server needs you to sign in to afakt first.

## Examples

```console
$ afakt secret delete openai-ci
Delete openai-ci (openai-api)? You can't undo this. [y/N] y
Deleted openai-ci.
The key still works at OpenAI. Delete it at:
  https://platform.openai.com/api-keys
```

A secret in use:

```console
$ afakt secret delete codex-primary --yes
error: secret-in-use: The profile codex:primary uses this secret.
Point the profile to another secret first, or add --force.
```

## Failures

`secret-in-use`
: Change what the message lists, or use `--force`.

`secret-refreshing`
: The server is refreshing this secret. Run the command again in a minute.

`no-terminal`
: The command can't ask you. Add `--yes`.

## See also

[afakt-secret(1)](afakt-secret.1.md), [afakt-secret-rotate(1)](afakt-secret-rotate.1.md)
