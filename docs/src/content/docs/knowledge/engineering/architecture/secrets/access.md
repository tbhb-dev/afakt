---
type: Architecture
title: Access to secrets
description: Who can manage, use, or see a secret, how afakt gets a token for a private image, how it records each use, and how reveal works.
x-afakt-id: 01magajv3mf3htqh1dv1navjy8
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T03:39:33Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T03:39:33Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Access, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Access to secrets

This page is for people and agents who build the API, the audit log, or a part of the server that needs a secret.

## Who can do what

| Who | Manage, list, and view | Use the value | See the value |
| --- | --- | --- | --- |
| The person who runs afakt | Yes | No | Only through [reveal](#reveal) |
| LLM gateway | Lists and views its own types, and can ask for a refresh | Its own types | |
| `afakt` with `--local` | No | No, but it can get an [image token](#tokens-for-private-images) (proposed) | No |
| A worker, or an agent with an identity of its own | No | No | No |
| A workload | No | Through the gateway, which adds the credential outside the workload | No |

**An agent never gets a permission on secrets.** One rule in the server's policy denies it for every agent and workload identity, and other rules can't override that. An agent can still spend money through the gateway, which has limits for that.

## Reaching the server

Today, anyone who can connect to the API can call it. Until callers have to sign in, **the server accepts requests for secrets only through its Unix socket (proposed)** and answers others with `not-allowed`. Only the person's user can open the socket, or a system group where the server runs as a user of its own. The server also checks which user connects, and records it.

**The commands' side checks the server too.** [`afakt llm profile create`](../../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md) is the first command that does. The socket's file and the process behind it have to belong to the person's user. Otherwise, it keeps the request to itself and fails with `server-not-trusted`. It never repeats a request. After `server-stopped`, nobody knows whether the server finished the work. The person runs the command again.

**A command notices a server that stops while the person is busy.** That code is ready, but no command uses it yet. While it waits for an answer or for a vendor's program, it asks the server every second whether it still runs. After two misses in a row, it ends with `server-stopped`, at most 3 seconds after the stop. One miss isn't enough, because a computer that slept can cause one. The command stops asking before it sends a request that saves something.

For a server on another machine, a person runs the command there over SSH, and opens the link in a browser at hand. For a [Claude token](providers.md#claude), the person pastes the token instead:

```sh
ssh -t build.example.com afakt secret create codex-login codex-primary --no-browser
```

**One gap remains.** An agent that a person runs outside a workload has the same user as the person. Through the socket, it can do everything except `reveal`.

## Grants

A **grant** allows one part of the server to use one secret for one purpose:

| Part | Purpose | Ends |
| --- | --- | --- |
| LLM gateway | The model requests of one launch, through one profile (`model-requests`) | With the launch |
| LLM gateway | Showing a person whether the secret of an LLM profile loads (`profile-load`) | When someone deletes the last profile of the secret |
| Secrets service | One refresh or one check | With the run |
| Secrets service | One image token (proposed) | When GitHub has answered |

**Every grant also ends when the server stops, the secret gets a new version, or someone [deletes](rotation.md#deletion) it.** If the type allows that part, the secrets service writes the [grant's one record](../audit/record.md#the-grant-of-a-credential) and hands out the value. The part keeps the value and the grant's ID in memory. Launches with the same secret share the value there, and each has a grant of its own (proposed). Today, the gateway only has the grant from loading, and all requests share it.

## Tokens for private images

Images with agents in them are private packages in GitHub's container registry. **With `--local`, the `afakt` command pulls them with a short-lived token from the server (proposed).**

One GitHub App can only read packages. Its key is a secret of the type `github-app-key`.

**The key never leaves the server.** A setting says which secret belongs to a registry:

```toml
[registries."ghcr.io"]
secret = "secret:images-app"
```

1. The command sends the image's name to the server through the socket. It does that even when the image is in its cache, because only the registry knows which version the name stands for now.
2. The server writes the audit record of the grant. Then it signs a request with the App's key, and gets an [installation token](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-an-installation-access-token-for-a-github-app) that can only read packages. GitHub ends it after an hour.
3. The command pulls with its own Go code, which keeps the token in memory and sends it only to the registry. It doesn't run the `oras` program, which would need the token in a file or on a command line. A pull of more than an hour needs another token.
4. Afterward it [revokes](https://docs.github.com/en/rest/apps/installations#revoke-an-installation-access-token) the token. After a crash, the token ends by itself.

The token is never in a log or the workload either. It reads every package that the App can read, because GitHub documents a narrower limit only for repositories.

**What lost:** a classic personal access token on each machine, the only kind that GitHub [documents](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry) for such a pull. It works for months, for every package that its owner can read. Pulls through the server lost too, because every image would cross its connection.

## Audit records

**Whoever gets a value waits for the audit record.**

- **For a grant or a `reveal`,** it's on disk before the value leaves.
- **`create` and `rotate`** write one before the value goes into the store, and another one with the result (proposed).
- **An `update`** only changes the database, with the record in the same transaction (proposed).
- **A refusal or a [deletion](rotation.md#deletion) doesn't wait** (proposed), because [taking something away never does](../audit/writing.md#one-rule-for-each-branch).

If the server can't write the record, the first three fail with `audit-unavailable`.

`list` and `view` don't have a record, unless the server refuses them (proposed). The [audit log](../audit/index.md) has the format, and says how long records stay. Today, the server records only a creation and a grant.

| Event | Contents besides time, secret ID, and version |
| --- | --- |
| Created, rotated, updated, deleted | Who, from which client, and which fields changed. An `update` also records the old date. Of the description, it only records that it changed (proposed) |
| Granted | Which part, for which purpose, and which launch it's for, if it has one. For an image token, the image (proposed) |
| Revealed, or refused | Who, from which client, how they proved presence, and where the value went: terminal or pipe |
| Result of a `create` or `rotate` (proposed) | The error code, if it failed. A grant doesn't have a result: if the value doesn't load, no request has the grant's ID |

A model request has a row of its own in the gateway's table, with the ID of its grant (proposed). Audit records never contain a value, a hidden answer, or the text of a vendor's error. They remain after someone deletes the secret.

## LLM profiles

A **profile** pairs one of the gateway's LLM providers with one secret of the type that it takes. `claude-code:primary` and `claude-code:secondary` use the same LLM provider with two secrets. A profile stores the secret's ID, and the gateway refuses a pair that doesn't fit. Profiles with the same secret share its rate limit and its spending cap, because the vendor counts them together too.

## API

The routes start with `/api/v1` (proposed).

| Request | For |
| --- | --- |
| `POST /secrets` | `create`, with a value that the person has already |
| `POST /secret-runs` | `rotate`, with the secret's ID |
| `GET /secret-runs/{id}/events` | What the [provider](providers.md#the-interface) shows, opens, and asks, and the result without the value, as server-sent events. A client that lost the connection continues from the last event |
| `POST /secret-runs/{id}/answer`, `POST /secret-runs/{id}/cancel` | One answer, or the end of the run |
| `GET /secrets`, and `GET`, `PATCH`, or `DELETE /secrets/{id}` | `list`, `view`, `update`, and `delete`. The last two need `If-Match` |
| `POST /secrets/{id}/reveal` | `reveal` |
| `POST /image-tokens` | A private image, by its name |
| `POST /llm-profiles`, `GET /llm-profiles` | [LLM profiles](#llm-profiles): creates one, or lists them with the newest first. With `?secret_id=`, only those with that secret |
| `GET /llm-profiles/{ref}` | One of the LLM profiles, by its ID or a name such as `claude-code:primary`. This request loads the secret, so it can wait for a person. A list never does |
| `PATCH /llm-profiles/{ref}`, `DELETE /llm-profiles/{ref}` | Points one of the LLM profiles to another secret, or deletes it. Both need `If-Match` with the `ETag` of a view. It has the profile's ID and revision. An old one gets status 412, also when a new profile has the same name. The server doesn't load a secret for these requests |

With `?dry_run=true`, a request only checks the caller, the options, the vendor's tool, and the store. Only `POST /secrets` takes it today.

### Creating a secret

**`create` is one request, because the vendor's sign-in runs in the person's terminal.** Today, `afakt server` takes only a Claude token. For any other type, the answer is `type-unavailable`.

1. `POST /secrets?dry_run=true` has the name and the type. The answer is the path of the vendor's program that the server accepts, or an empty path if the sign-in needs none.
2. The command runs that program. Then the person pastes the value.
3. `POST /secrets` has the value too, in base64. The server checks it with the vendor and stores it. The answer is the record. With `skip_check`, there's no check.

A value can have 32 KiB, and a whole request 64 KiB. Other callers get their refusal before the server reads anything, and no request is ever in a log. After 3 minutes, the server gives up. It also does so when the client leaves or when it stops itself, but a save that has started still finishes. A server that stops waits up to a minute for it before it closes the database.

**The server creates secrets only with its own database on disk.** With PostgreSQL or a database in memory, the answer is `secret-store-unavailable`. It's the same when another user could reach the [folder for the vendor's tool](providers.md#vendors-tools).

This works for a [Claude token](providers.md#claude). How `create` signs in to Codex and Antigravity is open.

## Reveal

[`afakt secret reveal`](../../../../manual/reference/commands/afakt/afakt-secret-reveal.1.md) is the only command that shows a value. afakt itself never needs it.

**Each call needs proof that a person is there (proposed).** On macOS, that's [Touch ID, Apple Watch, or the password](https://developer.apple.com/documentation/localauthentication/lapolicy/deviceownerauthentication) of the Mac's user. On Linux with a desktop, it's the user's password, through [`polkit`](https://polkit.pages.freedesktop.org/polkit/polkit.8.html). Anywhere else, also over SSH, the command refuses with `presence-unavailable`.

1. The person types the secret's name. That alone isn't proof, because a program can type it.
2. The system's window shows the secret's name and the program that asked. It closes after 60 seconds.
3. The server writes the audit record, or stops. Then the value goes to the command, in a response that no cache can store.

No option skips the proof. There's no JSON output either, because scripts and logs keep JSON.

Both are exceptions to the standards for commands, `ux-cli-human-023` and `ux-cli-agent-008`. The change that builds the command records them there.

For `codex-login` and `agy-login`, the command warns that using the copy can end afakt's own sign-in. For `github-app-key` (proposed), it always refuses. GitHub makes a new key at any time.

An agent that runs as the same user can start the command. But it can't give a fingerprint, and it doesn't know the password. A rule in the agent's settings can forbid `afakt secret` too. To stop accidents, the command also refuses when it finds `AI_AGENT`, `CLAUDECODE`, or `CODEX_THREAD_ID` in its environment.

**A person can still approve the wrong request.** A window that nobody expected is a reason to refuse. A program that already controls the person's account can also wait for a real `reveal` and read the screen.

## Open questions

1. **Does GitHub's container registry accept an installation token outside GitHub's own workflows?** GitHub documents only a classic personal access token. Recommendation: test it before building any of this, with both of the package permissions that the [API](https://docs.github.com/en/rest/apps/apps#create-an-installation-access-token-for-an-app) knows, `packages` and `organization_packages`. If the registry refuses, pulls go through the server, which adds one classic token as the gateway does for model requests.
