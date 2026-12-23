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
    at: "2026-12-23T04:10:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-secret-delete(1)

This page is a draft of a command that nobody has built. Its name and options can still change (proposed).

## Name

afakt-secret-delete - delete a secret and its value

## Synopsis

```text
afakt secret delete NAME [--force] [--yes] [--dry-run] [--json]
```

## Description

Deletes every version of the value from the store and removes the secret from the list, after you confirm. You can't undo this. Entries in the audit log remain, and the name is free for a new secret.

While a gateway profile or a setting still uses the secret, `delete` refuses, unless you add `--force`. afakt can't revoke the value at the service. The command prints where you can do that.

## Options

`--force`
: Delete the secret even if something uses it. afakt stops using it at once, also for agents that are running. Requests that the service already has still finish, and the next model request of each agent fails. The server pauses those agents until you point their profile to another secret.

`--yes`
: Don't ask. Without a terminal, you have to add this option.

`--dry-run`
: Show what uses the secret, and stop there.

`--json`
: Write one object with `schema_version`, which is `v1`, and `secret`, with `id`, `name`, and the `state` `deleted`. If the store didn't answer, `state_reason` is `cleanup-pending`.

## Exit status

`0`
: The secret no longer exists. If the store didn't answer, the server deletes the value later, and a note on standard error says so.

[afakt-secret(1)](afakt-secret.1.md#exit-status) explains the others.

## Examples

```console
$ afakt secret delete openai-ci
Delete openai-ci (openai-api-key)? You can't undo this. [y/N] y
Deleted openai-ci.
The key still works at OpenAI. Delete it at:
  https://platform.openai.com/api-keys
```

```console
$ afakt secret delete codex-primary --yes
error: secret-in-use: The profile codex:primary uses this secret.
Point the profile to another secret first, or add --force.
```

## Failures

`secret-in-use`
: Change what the message lists, or use `--force`.

`no-terminal`
: The command can't ask you. Add `--yes`.

## See also

[afakt-secret(1)](afakt-secret.1.md), [afakt-secret-rotate(1)](afakt-secret-rotate.1.md)
