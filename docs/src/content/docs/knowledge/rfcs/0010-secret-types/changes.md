---
type: RFC Page
title: Dropped, replaced, and later
description: What the new secret types replace in today's design, the work left out, the order of the builds, and the updates after approval.
x-afakt-id: 01mb1vj6cafjgte0xqwcs79k7c
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T21:34:53Z"
x-afakt-relations: {part-of: [index.md]}
tags: [secrets, security]
sidebar: {label: "Dropped, replaced, later", order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Dropped, replaced, and later

## Today's design

| Part | Where | Fate |
| --- | --- | --- |
| `value`, one string in base64 | `new-secret.json`, [the API](../../engineering/architecture/secrets/access.md#api) | **Replaced by** `data` |
| No field of a record says anything about the value | `secret.json`, [types](../../engineering/architecture/secrets/types.md#record-and-value), [`secrets-stay-inside`](../../../../../requirements/server/secrets-stay-inside.yaml) | **Replaced by** the same rule for secret fields only. Public fields are in `publicData` |
| The provider's `Clean` | [Providers](../../engineering/architecture/secrets/providers.md#the-interface) | **Replaced by** `Complete`, which also fills in computed fields |
| `Check` in every provider | The same page | **Replaced by** the optional `Checker` |
| Tables in the server's code that say who may use a type and whether it needs a check | `internal/domain/secret/types.go`, `internal/app/secrets/secrets.go` | **Replaced by** the provider's facts |
| `--stdin` | [The manual page](../../../manual/reference/commands/afakt/afakt-secret-create.1.md) | **Replaced by** `-` as the path of a field's file |
| The scripts with `curl` for a Codex sign-in, an `agy` sign-in, and a packages token | The same page | **Dropped.** The command does it |
| `privateKeyBase64` of a `github-app` | [RFC-0009](../0009-credential-brokering/rules.md#secret-types) | **Replaced by** `privateKey`, as text |
| The hosts of a secret on its record, as a part of their own | The same page | **Replaced by** the public field `hosts` |

## Work left out

| What | When | Reason |
| --- | --- | --- |
| External providers | Later | The operator decided that providers are a part of the server |
| Fields inside of fields | Later | The types here don't need them, and a flat object gives simple options and forms |
| One file with the whole `data` as an option of the command | Later | A script can send the same JSON to the API |
| Changing a public field | No | A new secret does it, and [the limit on hosts](types.md#fixed-fields) stays certain |
| A generator for the keys of a GitHub App | Later | Only GitHub makes them |
| A type that a person defines | No | The server has to know what a secret is for before it can limit its use |

## Order of the builds

1. The files in `api/secret/v1` for the types on main, the two keywords, `data` in the API and the store, and the new interface. `afakt llm profile create` changes with it.
2. `afakt secret create`, `list`, and `view` for these types, with the generators in the terminal.
3. `ssh-key` with its generator, before RFC-0009 needs it for signing.
4. The rest of RFC-0009's types, each with the part that uses it.
5. Creation in the web UI, after its sign-in.

**Nobody has tested this yet:** first, whether the code generator for `api/` can give a secret field a Go type that prints as `[secret]`. If not, only `secret.Data` does. Second, a `codex login` that the command starts in a new folder, on a computer with a browser. The first two builds find out.

## After approval

| Area | Updates |
| --- | --- |
| Architecture | The secrets pages `types.md`, `providers.md`, `access.md`, `rotation.md`, `stores.md`, and `failures.md`, and the audit pages where they name a value |
| Schemas | `new-secret.json`, `secret.json`, and `lint.json` |
| Requirements | [`sign-ins-after-restart.yaml`](../../../../../requirements/server/sign-ins-after-restart.yaml), whose case for an update doesn't cover [this one change](index.md#saved-sign-ins). `secrets-stay-inside.yaml`, and new ones: afakt hides a field without a marker, and refuses a computed or fixed field that a caller sends |
| Object and experience | [`secret.yaml`](../../../../../objects/secret.yaml), which never shows the value, and the [Secrets screen](../../product/experiences/secrets.md), for its action to create one |
| Terms | [Secret](../../terms/secret.md) and [secret provider](../../terms/provider-secret.md), and a new one for a generator |
| Manual | `afakt-secret-create.1.md`, `afakt-secret-rotate.1.md`, a new page for `afakt secret activate`, `afakt-secret-view.1.md`, and `afakt-secret-reveal.1.md` |
| RFC-0009 | The types, with their fields |
