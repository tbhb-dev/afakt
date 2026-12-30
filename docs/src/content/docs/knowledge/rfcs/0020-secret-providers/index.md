---
type: RFC
title: Secret providers in the module of their vendor
description: Proposes that the module for a vendor registers its secret types, with the adapter that renews a sign-in or makes a token, and that registry credentials are http-basic.
x-afakt-id: 01mb3ehpebem2as115z7c68sjj
x-afakt-label: RFC-0020
x-afakt-rfc-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T12:24:38Z"
tags: [secrets, go, layout]
sidebar: {label: "Secret providers", order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Secret providers in the module of their vendor

## Summary

[RFC-0018](../0018-module-layout/index.md) puts the providers of all secret types into the `secrets` module. It would then have code for GitHub, Anthropic, OpenAI, and Google, although other modules already talk to them.

1. **Each vendor's module registers the secret types of that vendor,** with `RegisterSecretProvider`. It has the adapter that calls the vendor for them.
2. **`secrets` doesn't know any vendor.** It keeps the stored values and their versions, the grants, the audit, and the decision when a renewal runs.
3. **The credentials of a container registry are an `http-basic`.** The type `github-packages-token` goes away.
4. **Sign-ins with OAuth to any service, without a module for it, come later.** No planned part of afakt uses one.

The operator decided the first and the third. The rest is a proposal. afakt hasn't built any of this.

## Types and their modules

| Module | Types |
| --- | --- |
| `models` | `claude-code-oauth-token`, `codex-login`, `agy-login`, `anthropic-api-key`, `openai-api-key`, `gemini-api-key` |
| `github` | `github-app`, `mcp-github-app`, `github-token`, `github-webhook-secret` |
| `secrets` | Those without a vendor: `ssh-key`, `http-basic`, `http-token` |

GitHub's webhooks, reads, and writes are already together in `github`. A later vendor also gets one module with everything about it. As in [RFC-0010](../0010-secret-types/types.md), the schemas of all types stay in `api/`.

**`mcp-github-app` stays apart from `github-app`,** although both hold the key of an App. Tools get an App that can do more than an agent may, so the [gateway for the Model Context Protocol (MCP)](../../engineering/architecture/mcp-gateway/servers.md#credentials) checks each call. With one type for both, a workload's spec could use that App past the gateway.

## Registration

The interface `Provider` of RFC-0010 and its optional ones don't change. They're in the root of `secrets`, where other modules can import them:

```go
// internal/modules/secrets
func (r *Registry) Register(providers ...Provider) error
```

```go
// internal/modules/github/afaktserver
func (m *Module) RegisterSecretProvider(reg *secrets.Registry) error
```

`cmd/afakt-server` makes the registry first, and passes it to `secrets` and to each module that registers something. `github` imports `secrets` for its grants and for the registry. `secrets` calls the provider through the interface, so it doesn't import `github`.

- **The names of a secret's users are in `secrets`,** such as the model gateway. The facts of a provider pick from them.
- **The registry returns an error** if a provider has an unknown user or no schema, and when two modules claim the same type.
- **`secrets` doesn't start while a type in `api/` has no provider.** A forgotten call in `cmd/` then shows at once.
- **A provider gets only the data of its own types.**

No file of the program lists all types. A test in `cmd/afakt-server` does, with the users of each type and the fields that each user gets. Every change to that list then shows in a review.

### In the terminal

`afakt secret create` runs the vendor's own sign-in on the person's computer, and not in the server. `models` registers those in its package for `afakt`:

```go
// internal/modules/models/afakt
func (m *Module) RegisterSecretSignIn(reg *secrets.SignInRegistry) error
```

The options of the command still come from the schemas, so a type without a sign-in doesn't register anything here.

## Renewals and tokens

An adapter can do two jobs for a vendor, and they stay apart:

| | A renewal | A token made from a key |
| --- | --- | --- |
| Example | `codex-login` | `github-app` |
| The stored secret | Gets a new version | Doesn't change |
| Who starts it | `secrets`, one at a time for each secret | `github`, when a caller needs a token |
| Interface | `Refresher` of RFC-0010 | None in `secrets` |
| The result | Goes into the secret store | Stays in the memory of `github` until it ends |

**Only `github` ever gets the key of an App.** The rest of the server gets tokens from it. Each token is for one recipient, with only the repositories and permissions that this recipient needs:

- **The recipient is part of the grant and of its audit record.** It's a workload with its entry, a launch with its MCP server, or `github` itself. Without that record, nobody gets a token.
- **`github` refuses a token of an `mcp-github-app`** for any recipient but the MCP gateway.
- **After a rotation or deletion of the key,** `github` revokes the tokens that it made with it, and without an answer from GitHub they end by themselves within an hour.

## Registry credentials

A container registry takes a user name and a password, so its credentials are an `http-basic`:

| Registry | `username` | `password` | `hosts` |
| --- | --- | --- | --- |
| GitHub's | The account | A classic token with only `read:packages` | `ghcr.io` |
| Another one | What it asks for | What it asks for | Its host, and the one for its sign-in if that's another |

GitHub's registry and some others trade the password for a short-lived token. The library that pulls images does that, so it isn't part of the type. It sends the password only to the secret's `hosts`.

- **A setting lists the secrets for pulls,** with at most one for each host. Today, a pull takes the newest `github-packages-token` of the project. For an `http-basic` that would be a guess, because a person can store one for another purpose.
- **Pulling images gets a grant for `http-basic`,** and that's a new user of the type.
- **afakt no longer asks GitHub about the token when a person stores it.** A wrong one shows at the first pull, with the fault [`image-token-refused`](../../engineering/faults/image-token-refused.md).
- **For the end date, the person passes `--expires`.** afakt can't read it from GitHub anymore, and warns before that date.

A registry whose passwords come from a key and end after some hours gets its own secret type, in the module of its vendor. `github` makes the tokens of an App the same way.

## Left out

| What | When | Reason |
| --- | --- | --- |
| `mcp-login`, a sign-in with OAuth to any MCP server | When afakt uses a server that needs one | The only one planned is GitHub's, which takes [tokens of an App](https://github.com/github/github-mcp-server/blob/main/docs/policies-and-governance.md) according to its documentation |
| A shared package for OAuth | With the second module that repeats the code | The first one shows what's common |
| Connecting a service from the web UI | With the first vendor that needs a browser | No type here does, apart from model sign-ins, which run in a terminal |
| People who sign in to afakt | Never here | That says who may call afakt, and isn't a secret for another service |

**Nobody has tried an App's token with GitHub's MCP server yet.** The [plan of the MCP gateway](../../engineering/architecture/mcp-gateway/plan.md) has that trial. If GitHub refuses it, the token of a machine account takes its place, which doesn't need a sign-in with OAuth either.

## Order of the builds

The move to RFC-0018 goes first and doesn't wait for this. It puts all providers into `secrets`.

1. The registry, `RegisterSecretProvider`, and the test with the list. The providers for models move to `models`, with the code that runs the vendors' tools.
2. `http-basic` for pulls, with its setting. `github-packages-token` goes, and a person stores the token again.
3. `github-app` in `github`, with the tokens for each recipient.
4. `mcp-github-app`, with the MCP gateway.

## After approval

| Page | Update |
| --- | --- |
| [RFC-0018](../0018-module-layout/index.md#forge-and-github) | The secret types of `github` and `models`, `RegisterSecretProvider`, `RegisterSecretSignIn`, and a rule for the test with the list |
| [RFC-0010](../0010-secret-types/types.md#fields-of-each-type) | `github-packages-token` goes, and pulls use `http-basic` |
| [Secrets](../../engineering/architecture/secrets/index.md) | `providers.md`, `types.md`, and the part of `access.md` on private images |
| [MCP gateway](../../engineering/architecture/mcp-gateway/servers.md#credentials) | `mcp-login` is for later |
| Manual | `afakt-secret-create.1.md`, for a registry's credentials |
