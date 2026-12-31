---
type: Architecture
title: Secrets and their types
description: What afakt records about a secret, how other parts refer to it, and what its type decides.
x-afakt-id: 01magajv36eahsbra2xet9ey32
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:31:22Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T02:31:22Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Types, order: 2}
x-afakt-paths:
  - internal/app/secrets/
  - internal/domain/secret/
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../requirements/server/secrets-stay-inside.yaml
    - ../../../../../../requirements/server/taken-profile-name.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Secrets and their types

A secret is a credential that afakt keeps for one project and uses for its own work with a service, such as a call or the check of a webhook. This page is for people and agents who build the secrets service, or a part that uses a secret.

## Record and value

afakt keeps the value of a secret, its [`data`](#data), in the [secret store](stores.md). The database has a record with everything else. The API and `--json` have the same fields, which the API spells in `camelCase`, and [afakt-secret-view(1)](../../../../manual/reference/commands/afakt/afakt-secret-view.1.md#json-output) lists the fields. There's no field for the value. Some fields need more words:

| Field | Meaning |
| --- | --- |
| `id` | A permanent ID with the prefix `secret_` |
| `version` | The number of the current value. It grows with each new value, sometimes by more than 1 |
| `revision` | Grows with every change to the record, for `ETag` and `If-Match`. A use doesn't change it |
| `account` | Who the secret belongs to, where the type can tell. A sign-in has an email address, a plan, and the last four characters of the account ID |
| `expiresAt`, `expiry` | When a person has to act, and how sure afakt is: `exact`, `estimated`, `unknown`, or `none` |

**The owner is the project.** The [audit records](access.md#audit-records) say which local account acted.

**afakt never records any characters of the value, its length, or a hash,** because those help someone who tries to guess it. It doesn't record a vendor's error message either. OpenAI's answer to a refused key repeats the last four characters.

## Data

`data` is an object with the fields of one secret. Each type has a schema file of its own, in `api/server/secrets/v1/` for `afakt server start` and in `api/secrets/v1/data/` for `afakt-server-next`. For the types here, every field is secret.

The schema requires each field and gives it the type `string`, or `integer` for the `appID` of a `github-app`. It doesn't allow other fields. Before the type's [provider](providers.md) gets `data`, the server checks it against that file, and it checks again when it reads an item from the store. The error gives a field and a rule, such as `token: TooLong`. It leaves out the name of an unknown field, because a person could have pasted a token there.

**The store has the encoded `data` as one item.** A sign-in file is one string with the whole file, byte for byte. A file or a request that isn't UTF-8 is refused, and nothing repairs it.

**An item from before a secret had `data` counts as missing.** afakt neither converts nor deletes it. When something needs it, the record gets the state `missing`, and a person signs in again.

## Names and references

A name has 1 to 63 lowercase letters, digits, and dashes, and starts with a letter. Within a project, each name exists once.

**Names are permanent (proposed),** because a rename would break the settings that refer to one without a warning.

| Place | How it refers to a secret |
| --- | --- |
| Command line | The name or the ID |
| Configuration | `secret:images-app`, as [the configuration standard](../../../../../../rules/engineering/configuration.yaml) defines it |
| API, database, grants, and LLM profiles | The ID |

A reference never says which store holds the value or which version it wants, so it stays the same after a rotation or in a new store.

A new secret with the name of a deleted one doesn't get its profiles and grants, because those contain the old ID. A setting of the server looks up the name in the server's default project (proposed).

## States

[afakt-secret-view(1)](../../../../manual/reference/commands/afakt/afakt-secret-view.1.md) explains the states (proposed). `unchecked` ends with the first successful use or check. `needs-rotation` and `missing` end with `afakt secret rotate`. No command shows a secret in the state `deleted`, but its record stays for the audit log.

Expiry isn't a state, and [warnings](rotation.md#expiry) cover it. An exhausted plan, a rate limit, or a spending cap isn't one either. The gateway keeps those for each secret ID.

## Types

`afakt server start` and `afakt-server-next` both know the types in this table, except `github-token`, which only `afakt-server-next` has, and `github-webhook-secret`, which neither has yet. A type has a [provider](providers.md) of the same name. Neither server has one for the three types of API key yet, so neither can create such a secret.

| Type | Field of `data` | Expiry | Changes in use | Account | Used by |
| --- | --- | --- | --- | --- | --- |
| `claude-code-oauth-token` | `token`, one token | `estimated`: one year after the [sign-in](https://code.claude.com/docs/en/authentication), or after the day when a person pasted the token | No | Unknown | LLM provider `claude-code` |
| `codex-login` | `auth`, the file `auth.json` | `unknown` | Yes | In the saved value | LLM provider `codex` |
| `agy-login` | `signIn`, the file `antigravity-oauth-token-unified` of `agy` | `unknown` | Yes | Known, without a plan | LLM provider `agy` |
| `anthropic-api-key`, `openai-api-key`, `gemini-api-key` | `apiKey`, one key | `unknown`, or a date that a person gives | No | Unknown | LLM providers `anthropic-api`, `openai-api`, and `gemini-api` |
| `github-packages-token` | `token`, a classic token for `tbhb-agent` with only `read:packages` | `exact` from GitHub | No | Known | [Pulls of private images](access.md#tokens-for-private-images) |
| `ssh-key` | `privateKey`, a key in OpenSSH's format without a passphrase | `unknown` | No | Unknown | Nothing yet |
| `github-app` | `appID`, a whole number, and `privateKey`, an RSA key as in a `.pem` file | `unknown` | No | Unknown | Nothing yet |
| `github-token` | `token`, a personal access token of GitHub. The check looks only at its form | `unknown` | No | Unknown | A workload that `afakt-next` starts with `--github-token`, only for `api.github.com` and `github.com` |
| `github-webhook-secret` (proposed) | `secret`, a text of 32 to 1024 characters | `unknown` | No | Unknown | The [webhook receiver](../github-webhooks/index.md#app-and-secret) |

No entry in a workload's spec takes a `github-webhook-secret`. Its schema is beside the pages of the [integration service](../project-management/integration-service/calls.md#credentials).

For a `codex-login` and an `agy-login`, the server [renews the access token](rotation.md#sign-ins-that-change-in-use). The end of that token isn't the end of the sign-in. Expiry stays `unknown`.

**The limit for the encoded `data` of a new secret is 32 KiB.** A [renewed sign-in](rotation.md#sign-ins-that-change-in-use) can be longer. Only the part in the last column can get the value, which is the one field in the second column. Where the type can tell the account, the secrets service refuses a rotation to a different one. It warns about a second secret for the same account.

## Secrets outside the model

The server also has keys of its own, such as those of its certificate authorities and the ones that sign tokens. They use the same [store interface](stores.md), but no `afakt secret` command shows or changes them.

**Whatever opens the database or the store can't be in the store.** The database password and the key of the values in the database come from files of their own, which other users can't change. A `secret:NAME` reference in one of those settings is an error at start.
