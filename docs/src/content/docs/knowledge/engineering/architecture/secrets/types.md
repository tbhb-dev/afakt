---
type: Architecture
title: Secrets and their types
description: What afakt records about a secret, how other parts refer to it, and what its type decides.
x-afakt-id: 01magajv36eahsbra2xet9ey32
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T04:10:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T04:10:00Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Types, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Secrets and their types

A secret is a credential that afakt keeps for one project and uses for its own calls to a service. This page is for people and agents who build the secrets service, or a part that uses a secret.

## Record and value

afakt keeps the value in the [secret store](stores.md). The database has a record with everything else (proposed):

| Field | Meaning |
| --- | --- |
| `id` | A permanent ID with the prefix `secret_` |
| `name` | The name that people and settings use, such as `codex-primary` |
| `type` | One of the [types](#types). It never changes |
| `description` | Free text |
| `state` | See [States](#states) |
| `version` | The number of the current value. It grows with each new value, sometimes by more than 1 |
| `revision` | Grows with every change to the record, for `ETag` and `If-Match` |
| `account` | Who the secret belongs to, where the type can tell. A sign-in has an email address, a plan, and the last four characters of the account ID. A GitHub App has a client ID and a name |
| `expires_at`, `expiry` | When a person has to act, and how sure afakt is: `exact`, `estimated`, `unknown`, or `none` |
| `created_at`, `rotated_at` | When the first and the current value arrived |
| `last_used_at`, `last_revealed_at` | The last use by the server, and the last time that a person saw the value. A use doesn't change the `revision` |

**The owner is the project.** The [audit entries](access.md#audit-entries) say which local account acted.

**afakt never records any characters of the value, its length, or a hash,** because those help someone who tries to guess it. A vendor's error message could contain the value, so afakt doesn't record that either.

The API and `--json` use one form, which [afakt-secret-view(1)](../../../../reference/commands/afakt/afakt-secret-view.1.md#json-output) lists. It has no field for the value, not even an empty one.

## Names and references

A name has 1 to 63 lowercase letters, digits, and dashes, and starts with a letter. Within a project, each name exists once.

**Names are permanent (proposed),** because a rename would break the settings that refer to one without a warning.

| Place | How it refers to a secret |
| --- | --- |
| Command line | The name or the ID |
| Configuration | `secret:images-app`, as [the configuration standard](../../../../development/standards/configuration.md) defines it |
| API, database, grants, and gateway profiles | The ID |

A reference never says which store holds the value or which version it wants, so it stays the same after a rotation or in a new store.

A new secret with the name of a deleted one doesn't get its profiles and grants, because those contain the old ID. A setting of the server looks up the name in the server's default project (proposed).

## States

| State | Meaning | What ends it |
| --- | --- | --- |
| `unchecked` | A person skipped the check with `--no-check` | The first successful use or check |
| `ready` | The last check or use succeeded, or the vendor issued the value a moment ago | |
| `needs-rotation` | The vendor refused the value, or a refresh lost it | `afakt secret rotate` |
| `missing` | The record exists, but the store has no value for it | `afakt secret rotate` |
| `deleted` | Someone deleted the secret. The record stays for the audit log | |

Expiry isn't a state, and [warnings](rotation.md#expiry) cover it. An exhausted plan, a rate limit, or a spending cap isn't one either. The gateway keeps those for each secret ID.

## Types

Each type is a Go package in the server, and has a [provider](providers.md) of the same name:

| Type | Value | Expiry | Changes in use | Account | Used by |
| --- | --- | --- | --- | --- | --- |
| `claude-code-oauth-token` | One token | `estimated`: one year after the [sign-in](https://code.claude.com/docs/en/authentication) | No | Unknown | LLM provider `claude-code` |
| `codex-login` | The file `auth.json` | `unknown` | Yes | Known | LLM provider `codex` |
| `agy-login` | The token files of `agy` | `unknown` | Yes | Known, without a plan | LLM provider `agy` |
| `anthropic-api-key`, `openai-api-key`, `gemini-api-key` | One key | `unknown`, or a date that a person gives | No | Unknown | LLM providers `anthropic-api`, `openai-api`, and `gemini-api` |
| `github-app-key` (proposed) | The private key of a GitHub App, in the form of the file that GitHub gives out | `none`: GitHub [doesn't end it](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/managing-private-keys-for-github-apps) | No | Known | [Pulls of private images](access.md#tokens-for-private-images) |

In `codex-login` and `agy-login`, a short access token expires within hours or days, and afakt replaces it without a person. The table is about the whole sign-in.

**The limit for a value is 32 KiB.** Only the part in the last column can get the value. The secrets service refuses a rotation to a different account, and warns about a second secret for the same one.

## Secrets outside the model

The server also has keys of its own, such as those of its certificate authorities and the ones that sign tokens. They use the same [store interface](stores.md), but no `afakt secret` command shows or changes them.

**Whatever opens the database or the store can't be in the store.** The database password and the key of the encrypted file store come from a file that only the server's user can read. A `secret:NAME` reference in one of those settings is an error at start.
