---
type: CLI Reference
title: afakt-secret-view(1)
sidebar:
  label: afakt secret view
  order: 7.3
description: Show everything about a secret except its value.
tags: [afakt, cli, secrets]
status: draft
updated: "2026-12-23"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-23T02:59:07Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-secret-view(1)

This page is a draft. Nobody has built this command yet.

## Name

afakt-secret-view - show everything about a secret except its value

## Synopsis

```text
afakt secret view NAME [--json]
```

## Description

Shows the record of one secret: its type, state, account, dates, and what uses it. It never shows the value, any part of it, or its length. To see the value, use [`afakt secret decrypt`](afakt-secret-decrypt.1.md).

The state is one of these:

`ready`
: The service accepted the value at the last check or use.

`unchecked`
: The server hasn't checked the value yet.

`needs-rotation`
: The service refused the value, or a refresh failed. Run [`afakt secret rotate`](afakt-secret-rotate.1.md).

`missing`
: The store has no value for this secret. Run `afakt secret rotate`.

The last line shows where to revoke the value at the service.

## Options

`--json`
: Write JSON.

## JSON output

One object with `schema_version`, which is `v1`, and `secret`, which has these fields:

| Field | Contents |
| --- | --- |
| `id`, `name`, `type`, `description` | As shown |
| `state`, `state_reason` | The state, and an error code or `null` |
| `version` | The number of the current value |
| `revision` | A number that grows with each change to the record |
| `account` | `email`, `plan`, and `suffix` for a sign-in, `client_id` and `app` for a GitHub App, or `null` for a type without this information |
| `expires_at`, `expiry` | A time or `null`, and `exact`, `estimated`, `unknown`, or `none` |
| `created_at`, `rotated_at`, `last_used_at`, `last_decrypted_at` | Times, such as `2026-12-22T18:40:11Z`, or `null` |
| `used_by` | The gateway profiles and settings that refer to the secret |

## Exit status

`0`
: The command showed the secret.

`1`
: The command failed, or no secret has this name.

`2`
: You pressed Ctrl-C.

`4`
: The server needs you to sign in to afakt first.

## Examples

```console
$ afakt secret view codex-primary
Name:            codex-primary
ID:              secret_01magajv44epxvnsc7txd6xftm
Type:            codex-login
Description:     Codex for the build agents
State:           ready
Version:         7
Account:         robin@example.com, plan pro, ID ends in 7c41
Expires:         unknown
Created:         2026-11-02 09:14 UTC
Rotated:         2026-12-22 18:40 UTC
Last used:       2026-12-22 21:02 UTC
Last decrypted:  never
Used by:         profile codex:primary
Revoke at:       https://chatgpt.com (in the settings)
```

## Failures

`secret-not-found`
: No secret has this name. The message lists the closest names.

## See also

[afakt-secret(1)](afakt-secret.1.md), [afakt-secret-list(1)](afakt-secret-list.1.md), [afakt-secret-update(1)](afakt-secret-update.1.md)
