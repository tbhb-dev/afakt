---
type: RFC
title: Secret providers in the module of their vendor
description: Proposes that the module for a vendor registers its secret types, with the adapter that renews a sign-in or makes a token, and that a new resource, ImageRegistry, refers to the http-basic for its registry.
x-afakt-id: 01mb3ehpebem2as115z7c68sjj
x-afakt-label: RFC-0020
x-afakt-rfc-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T12:24:38Z"
tags: [secrets, go, layout]
sidebar: {label: "Overview", order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Secret providers in the module of their vendor

## Summary

[RFC-0018](../0018-module-layout/index.md) puts the providers of all secret types into the `secrets` module. It would then have code for GitHub, Anthropic, OpenAI, and Google, although other modules already talk to them.

1. **Each vendor's module registers the secret types of that vendor,** with `RegisterSecretProvider`. It has the adapter that calls the vendor for them.
2. **`secrets` doesn't know any vendor.** It keeps the stored values and their versions, the grants, the audit, and the decision when a renewal runs.
3. **A container registry is a resource of the server, `ImageRegistry`.** Its spec refers to the secret to use, an `http-basic`. The type `github-packages-token` goes away.
4. **One type `github-app` is for Git and for tools.** Only the `github` module uses the key of an App.
5. **Sign-ins with OAuth to any service, without a module for it, come later.** No planned part of afakt uses one.

The operator decided the first, the third, and the fourth, and approved the rest with this RFC. afakt hasn't built any of this.

## Types and their modules

| Module | Types |
| --- | --- |
| `models` | `claude-code-oauth-token`, `codex-login`, `agy-login`, `anthropic-api-key`, `openai-api-key`, `gemini-api-key` |
| `github` | `github-app`, `github-token`, `github-webhook-secret` |
| `secrets` | Those without a vendor: `ssh-key`, `http-basic`, `http-token` |

GitHub's webhooks, reads, and writes are already together in `github`. A later vendor also gets one module with everything about it. As in [RFC-0010](../0010-secret-types/types.md), the schemas of all types stay in `api/`.

## Registration

The interface `Provider` of RFC-0010 and its optional ones don't change, except that RFC-0010 gets [one more optional one](../0010-secret-types/types.md#the-provider-interface), with the method `Placeholder()`. They're in the root of `secrets`, where other modules can import them:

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
| The result | Goes into the secret store | Is only in memory: in `github`, and for a workload where [credential brokering](../0009-credential-brokering/index.md) keeps its credentials |

**Only `github` ever gets the key of an App.** The rest of the server gets tokens from it. Each token is for one recipient, with only the repositories and permissions that this recipient needs:

- **The recipient is part of the grant and of its audit record.** It's a workload with its entry, a launch with its server for the Model Context Protocol (MCP), the record of an MCP server, or `github` itself. Without that record, nobody gets a token.
- **The server also lists an MCP server's tools without a launch,** such as when a person creates the MCP server, and in its daily check. `github` gives such a token to the MCP server's own record for that one listing, and revokes it right after. The audit record names that MCP server.
- **For tools, the token goes only to GitHub's own MCP server.** `github` refuses any other, so a changed address can't get one.
- **A token never goes to a second recipient,** even one with the same repositories and permissions. Otherwise, the audit record would be wrong, and the end of one recipient would take the other's token away.
- **`github` revokes a token** when its recipient ends, and after a rotation or deletion of the key. Without an answer from GitHub, or after a restart of the server, which loses the tokens in memory, they end by themselves within an hour.

## Image registries

A person tells afakt about a registry once, and each pull from its host uses that:

```yaml
kind: ImageRegistry
metadata:
  name: github
spec:
  host: ghcr.io
  secretName: github-images
```

| Field | Meaning | Without it |
| --- | --- | --- |
| `host` | The registry's host. A project has at most one `ImageRegistry` for each | Required |
| `secretName` | An `http-basic` of the same project | afakt pulls without a sign-in |

A public image from a host without an `ImageRegistry` still works. For GitHub's registry, the secret has the account as `username` and a classic token with only `read:packages` as `password`.

- **The resource is in a new module, `images`.** The code for pulls, signatures, and the cache moves there from `workloads`. `workloads` asks `images` for an image, and `images` gets the grant from `secrets`.
- **The password goes only to the secret's `hosts`,** also when the registry gives another address for its sign-in or redirects there. The server refuses an `ImageRegistry` whose `host` isn't one of them.
- **A pull with a secret runs in the server,** as for afakt's private image today. The check of that image's signature stays. How the files get to a worker on another computer isn't part of this RFC.
- **afakt no longer asks GitHub about the token when a person stores it.** A wrong one shows at the first pull, with the fault [`image-token-refused`](../../engineering/faults/image-token-refused.md), and in the `status` of the `ImageRegistry`. Today's check also refuses a token with more rights than `read:packages`, and after this nobody notices one.
- **For the end date, the person passes `--expires`** with the secret. afakt can't read it from GitHub anymore, and warns before that date.

A registry whose passwords come from a key and end after some hours gets its own secret type, in the module of its vendor. An `ImageRegistry` can then refer to that one too.

## Secrets that workloads can't use

**A workload's `credentials` can't have a secret that an `ImageRegistry` or an MCP server uses,** and neither of those can refer to one that a workload already has. Whoever needs both stores two secrets.

- **For a registry,** the password then never leaves the server. If it may also push, an agent could otherwise replace an image that afakt runs later.
- **For tools,** the App can do more than an agent may, and the [MCP gateway](../../engineering/architecture/mcp-gateway/servers.md#credentials) checks each call. A workload with a token of that App would get past those checks. With this rule, `github-app` is enough for both.

`secrets` has the list of what refers to each secret, because it also refuses to delete one in use. It checks the rule for each new reference, and once more before each grant.

## Left out

| What | When | Reason |
| --- | --- | --- |
| `mcp-login`, a sign-in with OAuth to any MCP server | When afakt uses a server that needs one | The only one planned is GitHub's, which takes [tokens of an App](https://github.com/github/github-mcp-server/blob/207d8afeace9a8e764f0a54b1aeabe80be6c9b76/docs/policies-and-governance.md) according to its documentation |
| A shared package for OAuth | With the second module that repeats the code | The first one shows what's common |
| Connecting a service from the web UI | With the first vendor that needs a browser | No type here does, apart from model sign-ins, which run in a terminal |
| People who sign in to afakt | Never here | That says who may call afakt, and isn't a secret for another service |

**Nobody has tried an App's token with GitHub's MCP server yet.** The [plan of the MCP gateway](../../engineering/architecture/mcp-gateway/plan.md) has that trial. If GitHub refuses it, the token of a machine account takes its place, which doesn't need a sign-in with OAuth either.

## Order of the builds

RFC-0018 comes first. Its move doesn't wait for this, and puts all providers into `secrets` until the first build here takes those of a vendor out again.

1. `RegisterSecretProvider` with its registry, and the test with the list. Those for models move to `models`, with the code that runs the vendors' tools.
2. The module `images` with `ImageRegistry`, and `http-basic` for pulls. `github-packages-token` goes.
3. `github-app` in `github`, with the tokens for each recipient, and the rule for `credentials`.
4. Tokens of an App for the MCP gateway, together with the gateway.

Whoever saved a `github-packages-token` stores it again as an `http-basic`, because afakt doesn't convert it. The new server of RFC-0018 [starts with an empty database](../0018-module-layout/moving.md), and people sign in to the models again then.

## After approval

| Page | Update |
| --- | --- |
| [RFC-0018](../0018-module-layout/index.md#forge-and-github) | The secret types of `github` and `models`, `RegisterSecretProvider`, `RegisterSecretSignIn`, and a rule for the test with the list |
| [RFC-0010](../0010-secret-types/types.md#fields-of-each-type) | `github-packages-token` goes, and `ImageRegistry` uses `http-basic` |
| [Secrets](../../engineering/architecture/secrets/index.md) | `providers.md`, `types.md`, and the part of `access.md` on private images |
| [MCP gateway](../../engineering/architecture/mcp-gateway/servers.md#credentials) | `mcp-login` is for later, and `github-app` replaces `mcp-github-app`. The account of the App goes into the MCP server's spec |
| [Container images](../../engineering/architecture/workloads/container-images.md#sign-in-to-a-private-registry) | `ImageRegistry`, with its API, commands, schema, and object record, and the module `images` |
| [The control for the packages token](../../engineering/security/controls/packages-token-stays-with-github.md) | It's about any registry, and says that the password goes only to the secret's `hosts`. Its tests have a registry that gives a foreign address for its sign-in, and one that redirects to a foreign host |
| Manual | `afakt-secret-create.1.md`, for a registry's credentials |
