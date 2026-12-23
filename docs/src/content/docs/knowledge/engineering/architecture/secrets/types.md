---
type: Architecture
title: Secrets and their types
description: What afakt records about a secret, how other parts refer to it, and what its type decides.
x-afakt-id: 01magajv36eahsbra2xet9ey32
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T03:03:26Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T03:03:26Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Types, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Secrets and their types

A secret is a credential that afakt keeps for one project and uses for its own calls to a service. It has a name, a type, and a value that can change over time. This page is for people and agents who build the secrets service, or a part of the server that uses a secret.

## Record and value

afakt keeps the value in the [secret store](stores.md) and everything else in the database. The record in the database has these fields:

| Field | Meaning |
| --- | --- |
| `id` | A permanent ID with the prefix `secret_` |
| `name` | The name that people and settings use, such as `codex-primary` |
| `type` | One of the [types](#first-types). It never changes |
| `description` | Free text. The commands warn people not to put a secret in it |
| `state` | See [States](#states) |
| `version` | The number of the current value: 1, then 2, and so on. It grows with each new value |
| `revision` | Grows with every change to the record, for `ETag` and `If-Match` |
| `account` | Who the secret belongs to, where the type can tell. For a sign-in that's the email address, the plan, and the last four characters of the account ID. For a GitHub App it's the client ID and the App's name |
| `expires_at`, `expiry` | When a person has to act, and how sure afakt is: `exact`, `estimated`, `unknown`, or `none` |
| `created_at`, `rotated_at` | When the first and the current value arrived |
| `last_used_at`, `last_decrypted_at` | The last use by the server, and the last time that a person saw the value |

**The owner is the project.** The [audit records](access.md#records) say which local account acted.

**Some facts never go beside a secret.** afakt doesn't record any characters of the value, its length, or a hash, because those help someone who tries to guess the value or to recognize it in another place. A vendor's error message could contain the value. afakt doesn't record that either.

## Names and references

A name has 1 to 63 lowercase letters, digits, and dashes, and starts with a letter. Within a project, each name exists once.

**Names are permanent.** Settings refer to a secret by name, and a rename would break them without a warning. To change a name, create a second secret. Then point the settings and profiles to it.

| Place | How it refers to a secret |
| --- | --- |
| Command line | The name: `afakt secret view codex-primary` |
| Configuration | `secret:codex-primary`, as [the configuration standard](../../../../development/standards/configuration.md) defines it |
| API | The ID in a path. A list can filter by name |
| Database records, grants, and gateway profiles | The ID |

A reference never says which store holds the value or which version it wants, so it stays the same after a rotation or in a new store.

If someone deletes `codex-primary` and creates a new secret with that name, the old profiles and grants don't apply to it, because they contain the old ID. A setting of the server itself, such as the secret of a webhook, looks up the name in the project that the setting belongs to. Where a setting has no project, the server uses its default project (proposed).

## States

| State | Meaning | What ends it |
| --- | --- | --- |
| `unchecked` | afakt has a value that it couldn't check yet | The first successful use or check |
| `ready` | The last check or use succeeded | |
| `needs-rotation` | The vendor refused the value, or a refresh lost it | `afakt secret rotate` |
| `missing` | The record exists, but the store has no value for it | `afakt secret rotate` |
| `deleted` | Someone deleted the secret. The record stays for the audit log | |

Expiry isn't a state. A secret can be `ready` and expire tomorrow, and [warnings](rotation.md#expiry) cover that. An exhausted plan, a rate limit, or a spending cap isn't one either. Those belong to the gateway, which keeps them for each secret ID.

## Contents of a type

Each type is a Go package in the server. The [provider](providers.md) creates values, and the type says what the server can do with them:

- **Format:** how to recognize a complete value, and its largest size. The limit for every type is 32 KiB.
- **Account:** which of the account's details the value itself gives away. The secrets service refuses a rotation to a different account, and warns about a second secret for the same one.
- **Expiry:** whether the vendor says when the value ends.
- **Change in use:** whether using the secret can produce a new value. If so, only a [refresh](rotation.md) does that.
- **Check:** the smallest request that shows whether the vendor accepts the value. [Checks](#checks) says who sends it and what it costs.
- **Users:** which parts of the server can use it. The gateway can't get a signing key, and the forge can't get a model login.
- **Tokens:** whether the server makes short-lived tokens from the value. Only `github-app-key` does that so far.
- **Decrypt:** whether [`afakt secret decrypt`](access.md#decrypt) can show it, and whether it warns first.

## First types

| Type | Value | Expiry | Changes in use | Account | Used by |
| --- | --- | --- | --- | --- | --- |
| `claude-code-oauth-token` | One token | `estimated`: one year after the [sign-in](https://code.claude.com/docs/en/authentication) | No | Unknown. The token doesn't say, and afakt doesn't call an undocumented address to find out | LLM gateway, provider `claude-code` |
| `codex-login` | The file `auth.json` | `unknown` | Yes | The email address, plan, and account ID | LLM gateway, provider `codex` |
| `agy-login` | The token files of `agy` | `unknown` | Yes | The email address | LLM gateway, provider `agy` |
| `anthropic-api-key` | One key | `unknown`, or a date that a person gives | No | Unknown | LLM gateway, provider `anthropic-api` |
| `openai-api-key` | One key | `unknown`, or a date that a person gives | No | Unknown | LLM gateway, provider `openai-api` |
| `gemini-api-key` | One key | `unknown`, or a date that a person gives | No | Unknown | LLM gateway, provider `gemini-api` |
| `github-app-key` (proposed) | The private key of a GitHub App, in the form of the file that GitHub gives out | `none`: GitHub [doesn't end it](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/managing-private-keys-for-github-apps) | No | The App's client ID and name | [Image pulls and the forge](access.md#tokens-from-a-github-app), through short-lived tokens |

For `codex-login` and `agy-login`, a short access token expires within hours or days, and afakt replaces it without a person. The `expires_at` field is about the whole sign-in, and the vendors don't publish a date for that.

Gateway and types don't share names for API keys: the LLM provider `anthropic-api` takes a secret of the type `anthropic-api-key`.

**`github-app-key` also covers the forge.** Pushes, pull requests, and reviews use tokens from an App too, with other permissions. A type for a pasted forge token lost, because such a token works for months, in every repository that it covers, and acts as a person.

**Each App has a secret of its own, and there are three Apps (proposed).** The author and the reviewer are two Apps, because GitHub doesn't let an account approve its own pull request. A third one makes the tokens for workers and `--local`. It can only read, so no mistake in the server hands out a token that writes.

### Checks

afakt never sends a request of its own to a model vendor, because a vendor could treat that as misuse of a subscription. For a check, the server runs the vendor's own tool in an empty home, pointed at the gateway. That home has a placeholder and no secret. The gateway adds the credential, as it does for a workload.

| Type | Request | Cost |
| --- | --- | --- |
| `codex-login`, `agy-login` | A question about the account's limits or usage | None |
| `claude-code-oauth-token` | One short model request | A little of the plan |
| `anthropic-api-key`, `openai-api-key`, `gemini-api-key` | One short model request | Less than a cent |
| `github-app-key` | The server itself asks GitHub [which App](https://docs.github.com/en/rest/apps/apps#get-the-authenticated-app) the key belongs to | None |

`create` and `rotate` check a new value before they store it. `--no-check` skips that, and the secret is `unchecked` until its first use.

## Other secrets

Most other secrets that afakt needs fit the same model (proposed). The feature that needs one settles its type and adds the provider:

| Type | How it comes in | What differs |
| --- | --- | --- |
| `ssh-signing-key` | afakt generates it | Shows its public key. Nobody can decrypt it |
| `webhook-secret` | afakt generates it, or a person pastes it | For a while, the old and the new version both count, because the sender changes later |
| `telemetry-headers` | A person pastes it | Header lines for a telemetry service |
| `mcp-login` | A sign-in in the browser | Changes in use |
| `anthropic-admin-api-key`, `openai-admin-api-key` | A person pastes it | Only the job that reads usage reports can get one. The gateway never sends a model request with it |
| `google-service-account` | A person pastes the file | The same job uses it |
| `generic` | A person pastes it | afakt can store, show, and replace it, but never uses it by itself |

### Secrets outside the model

The server also has keys of its own, such as those of its certificate authorities and the ones that sign tokens. They use the same [store interface](stores.md) but aren't secrets in the sense of this page. A person never creates, views, or decrypts one, and `afakt secret list` doesn't show them.

**Whatever opens the database or the store can't be in the store.** The database password, the token for 1Password Connect, and the key of the encrypted file store come from a file that only the server's user can read. A `secret:NAME` reference in one of those settings is an error at start.

Database credentials for other services fit `generic` until afakt itself connects with them.

## JSON

The API and `--json` use one form, and [afakt-secret-view(1)](../../../../reference/commands/afakt/afakt-secret-view.1.md#json-output) lists its fields. It never has a field for the value, not even an empty one.

## Open questions

1. **Which project does a server setting without a project use?** Recommendation: a default project that the server creates at first start.
2. **Can a check cost money or a part of a plan?** Recommendation: yes, because without a check, a person learns about a wrong key only when an agent fails.
