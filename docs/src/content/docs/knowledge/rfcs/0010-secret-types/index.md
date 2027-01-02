---
type: RFC
title: Secret types with a schema and a generator
description: Structured data for each secret, a JSON Schema for each type in api/, generators, a rework of the provider interface, and one command for every type.
x-afakt-id: 01mb1vj55mew2b09ca51xaj90e
x-afakt-label: RFC-0010
x-afakt-rfc-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T21:34:53Z"
tags: [secrets, security]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Secret types with a schema and a generator

## Summary

A secret with one value, a string of bytes, fits a token. It doesn't fit the key of a GitHub App, which needs the App's ID beside it, or an SSH key, whose public half a person has to copy to GitHub.

1. **A secret gets `data`, a structured object,** in place of `value`.
2. **Each type has a JSON Schema for its `data`,** in `api/` with the other schemas. It also marks the fields that afakt may show, such as a public key.
3. **A type can have a generator,** which makes the value. The one for `ssh-key` runs in the server, so the command and the web UI both use it. Those for model sign-ins run in the person's terminal.
4. **One provider in Go covers everything about a type.** It builds on the interface of today's providers, and adds `data` and generators.
5. **`afakt secret create` takes its options from the schema.** Secret values come from a file, from standard input, or from a hidden prompt.

The operator decided these points:

- A secret has `data`, a structured object.
- Each type has a JSON Schema, in `api/`.
- An extension of JSON Schema marks what afakt may show in plain text.
- A type can have a generator, and generators aren't limited to the command line. Those for model sign-ins are.
- A person can create an `ssh-key` with `afakt secret create`, and also in the web UI.
- Secret types have one good provider interface.
- Names follow [the conventions of the Kubernetes API](https://github.com/kubernetes/community/blob/48e09ee386966b817f332c6299ff524be475b277/contributors/devel/sig-architecture/api-conventions.md), such as `appID` for a field and `GitSigning` for a value.

The operator approved the rest with this RFC. **afakt has built a part of it.** A secret has `data`, and each type has a schema in `api/` and a provider. The server can hand a `github-token` to the part of it that runs workloads. Public and computed fields, generators in the server, and options of the command from the schema aren't built.

## Two examples

afakt generates a key for signing commits. The person sees only its public half, and adds it to the GitHub account:

```console
$ afakt secret create ssh-key github-bot
Created github-bot (ssh-key, version 1).
Public key:
ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIExampleExampleExampleExampleExampleExample0
```

A person stores the key of a GitHub App from the file that GitHub gave them:

```sh
afakt secret create github-app widgets-reader --app-id 123456 --private-key-file widgets.pem
```

## Pages

| Page | Covers |
| --- | --- |
| [Types and providers](types.md) | The schema of a type, public and computed fields, every type's fields, the interface in Go, and generators |
| [Creating a secret](create.md) | The command, the API, the web UI, and rotation |
| [Dropped, replaced, and later](changes.md) | Changes to today's design, work left out, the order of the builds, and updates after approval |

The folder of this RFC in the repository also has three complete schemas: `schema/ssh-key.json`, `schema/github-app.json`, and `schema/http-basic.json`.

## Saved sign-ins

**After the update, a person signs in again once,** as the operator decided. The sign-ins that a server has already saved have a `value` and no `data`. afakt doesn't convert them.
