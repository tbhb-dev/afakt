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
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../requirements/server/cannot-save-sign-in.yaml
    - ../../../../../../requirements/server/other-accounts-refused.yaml
    - ../../../../../../constraints/github-private-images.yaml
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
| Webhook receiver (proposed) | No | The webhook secret of a [forge provider](../project-management/integrations.md#parts-of-an-integration) | No |
| Forge port (proposed) | No | The App's key of a forge provider | No |
| A worker, or an agent with an identity of its own | No | No | No |
| A workload | No | A model's secret through the gateway, and another through [its entries](#values-for-the-entries-of-a-workload). Both add the credential outside the workload | No |

**An agent never gets a permission on secrets.** One rule in the server's policy denies it for every agent and workload identity, and other rules can't override that. An agent can still spend money through the gateway, which has limits for that.

## Reaching the server

Until callers have to sign in, **the server accepts requests for secrets, image pulls, LLM profiles, launches, and its status only through its Unix socket,** and only from its own user. It answers others with `not-allowed`. Where the server runs as a user of its own, a system group gets access, too (proposed).

**The commands' side checks the server too.** [`afakt llm profile create`](../../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md) is the first command that does. The socket's file and the process behind it have to belong to the person's user. Otherwise, it keeps the request to itself and fails with `server-not-trusted`. It never repeats a request. After `server-stopped`, nobody knows whether the server finished the work. The person runs the command again.

**A command notices a server that stops while the person is busy.** That code is ready, but no command uses it yet. While it waits for an answer or for a vendor's program, it asks the server every second whether it still runs. After two misses in a row, it ends with `server-stopped`, at most 3 seconds after the stop. One miss isn't enough, because a computer that slept can cause one. The command stops asking before it sends a request that saves something.

When the server is on another machine, a person first signs in with the vendor's tool on a computer with a browser. The command for the value then runs over SSH (proposed), here for a [Claude token](providers.md#claude):

```sh
ssh -t build.example.com afakt secret create claude-code-oauth-token claude-primary
```

**One gap remains.** An agent that a person runs outside a workload has the same user as the person. Through the socket, it can do everything except `reveal`.

## Grants

A **grant** allows one part of the server, or one entry of a workload, to use one secret for one purpose:

| Part | Purpose | Ends |
| --- | --- | --- |
| LLM gateway | The model requests of one launch, or of one instance without an agent, through one profile | With the launch, or with that instance |
| LLM gateway | Loading the secret of an LLM profile (`profile-load`) | When the server stops, the secret gets a new version, or someone deletes the secret or its last profile |
| Image registry | One pull of afakt's private image (`image-pull`) | With the pull |
| Webhook receiver (proposed) | Checking the signature of webhooks | A day after the secret gets a new version, and at once when the server stops or someone deletes the secret |
| [Forge port](../project-management/integration-service/calls.md#credentials) (proposed) | Calls to a forge | When the server stops, the secret gets a new version, or someone deletes it |
| [An entry of a workload](#values-for-the-entries-of-a-workload) (planned) | The requests that match one entry of one instance | With the instance, or when the server takes the value back |

**Every grant of a part of the server also ends when the server stops, the secret gets a new version, or someone [deletes](rotation.md#deletion) it.** If the type allows that part, the secrets service writes the [grant's one record](../audit/record.md#the-grant-of-a-credential) and hands out the value. The part keeps the value and the grant's ID in memory. Launches with the same secret share the value there, and each has a grant of its own (proposed). Today, the gateway only has the grant from loading, and all requests share it.

**The one exception is the receiver's grant for the old webhook secret** (proposed). It lasts one more day after a new version, so events still pass while GitHub signs with the old value.

## Values for the entries of a workload

A workload uses a secret through an entry of [`credentials`](../../../rfcs/0009-credential-brokering/index.md). Only a person with the right to use that secret can write one. Agents don't get that right. The server [decides by its own record](../../../rfcs/0019-workload-trust-boundary/credentials.md#from-the-server-to-the-proxy) of the instance (planned):

1. It checks that whoever created the workload may use the secret. The secret also has to have the ID in that record, and a type that fits the entry. The entry's host also has to be one of the [secret's own](../../../rfcs/0009-credential-brokering/rules.md#secret-types).
2. It records the [grant](../audit/record.md#the-grant-of-a-credential), and only then gives the value to the supervisor. That passes it to the proxy, and doesn't keep a copy. Each delivery gets a record of its own.

- **A value that the server can't give out has a reason in its place,** such as `SecretNeedsRotation`. A matching request then gets [`403` or `503`](../../../rfcs/0009-credential-brokering/requests.md#changes-to-a-running-instance) and doesn't go out.
- **When somebody removes the entry or deletes the secret,** the proxy forgets the value. Taking away the right to use the secret does the same. Requests that use the value end, and later ones go on without the credential.
- **The [first version](../../../rfcs/0019-workload-trust-boundary/steps.md#gaps) has neither the record for each value nor the withdrawal.** There, a running workload keeps its value until it ends.

## Tokens for private images

Classic GitHub tokens of type `github-packages-token` go through the server's [check and store](../../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-a-github-packages-token-through-the-server) step. Each token reads every package that its owner can read. Using that token, the server downloads afakt's private image on `POST /api/v1/image-pulls`. When somebody creates a workload from that image, `afakt-server-next` asks the registry whether the token can read it. For an instance on a named worker, `afakt-server-next` downloads it too, and [gives the worker the files](../workloads/container-images.md#a-named-worker-gets-the-image-from-its-server), never the token.

Each request must come from the server's own local user on its Unix socket. Callers send only a tag or a SHA-256 digest while the server fixes the package's name and checks the publishing workflow's signature before any part of the image arrives. A caller can have any version that the workflow ever signed downloaded into its own user's cache, and gets neither the token nor a link. That signature shows who published an image, and not that it's the newest one. After each successful pull, the server cleans its cache down to the [size limit](../workloads/container-images.md#cache), unless somebody is using the cache.

[RFC-0020](../../../rfcs/0020-secret-providers/index.md#image-registries) replaces this type with an `http-basic` that an `ImageRegistry` refers to, which afakt hasn't built.

For one pull, the secrets service skips `deleted`, `unchecked`, and tokens past an exact expiry (not an estimated one), then grants the project's newest remaining token when it's `ready`. If that newest token isn't `ready` or has no value in the secret store, the grant fails with `image-token-missing`, and never takes an older one.

## Audit records

**The audit record comes first.** The server writes one before it creates a secret and before each grant. If it can't, it refuses the call with `audit-unavailable`.

The [audit log](../audit/index.md) has the format, and says how long records stay. It adds these (proposed):

- **A `reveal`** has its record on disk before the value leaves.
- **`create` and `rotate`** write one before the value goes into the store, and another one with the result.
- **An `update`** only changes the database, with the record in the same transaction.
- **A refusal or a [deletion](rotation.md#deletion) doesn't wait for its record,** because [taking something away never does](../audit/writing.md#one-rule-for-each-branch).

| Event | Contents besides time, secret ID, and version |
| --- | --- |
| Created, rotated, updated, deleted | Who, from which client, and which fields changed. An `update` also records the old date. Of the description, it only records that it changed (proposed) |
| Granted | Which part, for which purpose, and which launch it's for, if it has one. For an entry's value, the instance, entry, and host |
| Revealed, or refused | Who, from which client, how they proved presence, and where the value went: terminal or pipe |
| Result of a `create` or `rotate` (proposed) | The error code, if it failed. A grant doesn't have a result: if the value doesn't load, no request has the grant's ID |

A model request has an entry of its own in the gateway's log, which gives the secret's ID and version, and later the ID of its grant (proposed). Audit records never contain a value, a hidden answer, or the text of a vendor's error. They remain after someone deletes the secret.

## LLM profiles

A **profile** pairs one of the gateway's LLM providers with one secret of the type that it takes. `claude-code:primary` and `claude-code:secondary` use the same LLM provider with two secrets. A profile stores the secret's ID, and the gateway refuses a pair that doesn't fit. Profiles with the same secret share its rate limit and its spending cap, because the vendor counts them together too.

## API

The routes start with `/api/v1`. Later routes change, delete, or show an existing secret (proposed).

| Request | For |
| --- | --- |
| `POST /secrets` | `create`, with `data` that the person has already |
| `GET /secrets`, and `GET`, `PATCH`, or `DELETE /secrets/{id}` | `list`, `view`, `update`, and `delete`. The last two need `If-Match` |
| `POST /secrets/{id}/reveal` | `reveal` |
| `POST /image-pulls` | Downloads afakt's private image into the server user's cache for a given `reference` (tag or SHA-256 digest), after checking its signature. Returns the signed `digest`, and never the token or a link |
| `POST /llm-profiles`, `GET /llm-profiles` | [LLM profiles](#llm-profiles): creates one, or lists them with the newest first. With `?secretID=`, only those with that secret |
| `GET /llm-profiles/{ref}` | One of the LLM profiles, by its ID or a name such as `claude-code:primary`. This request loads the secret, so it can wait for a person. A list never does |
| `PATCH /llm-profiles/{ref}`, `DELETE /llm-profiles/{ref}` | Points one of the LLM profiles to another secret, or deletes it. Both need `If-Match` with the `ETag` of a view. It has the profile's ID and revision. An old one gets status 412, also when a new profile has the same name. The server doesn't load a secret for these requests |

With `?dryRun=true`, a request only checks the caller, the options, the vendor's tool, and the store. Only `POST /secrets` takes it today.

### Creating a secret

**`create` is one request, because the vendor's sign-in runs in the person's terminal.** Today, `afakt server` takes a Claude token, a saved sign-in of Codex or `agy`, a token for GitHub packages, an SSH key, and the key of a GitHub App. For an API key, the answer is `type-unavailable`.

1. `POST /secrets?dryRun=true` has the name and the type. The answer is the path of the vendor's program that the server accepts, or an empty path if the sign-in needs none.
2. The person runs `claude setup-token` in another terminal. Then they paste the value at the hidden prompt of [`afakt llm profile create`](../../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md#sign-in-to-claude). Later, the command runs the program from step 1 itself (proposed).
3. `POST /secrets` has [`data`](types.md#data) too. The request's own schema leaves it open, and the server checks it against the schema of the type, then with the vendor, and stores it. The answer is the record. With `skipCheck`, there's no check. For `codex-login`, `github-packages-token`, and `ssh-key`, the server refuses that option.

`rotate` is to take a new value in the same way (proposed). It has no route yet.

The encoded `data` can have 32 KiB, and a whole request 64 KiB. The server applies the limit for the request before it reads the JSON. Other callers get their refusal before the server reads anything, and no request is ever in a log. After 3 minutes, the server gives up. It also does so when the client leaves or when it stops itself, but a save that has started still finishes. A server that stops waits up to a minute for it before it closes the database.

**The server creates secrets with a [store](stores.md) for them.** With PostgreSQL, that's only the database, with `AFAKT_SECRET_KEY_FILE`. Otherwise, the answer is `secret-store-unavailable`, with a fixed message giving the reason and what to change. The reason is a system without a store, PostgreSQL without a key file, or a problem with the folder for sign-ins.

[Each provider](providers.md#each-provider) says how a person gets the value of its type.

## Reveal

[`afakt secret reveal`](../../../../manual/reference/commands/afakt/afakt-secret-reveal.1.md) is the only command that shows a value. afakt itself never needs it.

**Each call needs proof that a person is there (proposed).** On macOS, that's [Touch ID, Apple Watch, or the password](https://developer.apple.com/documentation/localauthentication/lapolicy/deviceownerauthentication) of the Mac's user. On Linux with a desktop, it's the user's password, through [`polkit`](https://polkit.pages.freedesktop.org/polkit/polkit.8.html). Anywhere else, also over SSH, the command refuses with `presence-unavailable`.

1. The person types the secret's name. That alone isn't proof, because a program can type it.
2. The system's window shows the secret's name and the program that asked. It closes after 60 seconds.
3. The server writes the audit record, or stops. Then the value goes to the command, in a response that no cache can store.

No option skips the proof. There's no JSON output either, because scripts and logs keep JSON.

Both are exceptions to the standards for commands, `ux-cli-human-023` and `ux-cli-agent-008`. The change that builds the command records them there.

For `codex-login` and `agy-login`, the command warns that using the copy can end afakt's own sign-in.

An agent that runs as the same user can start the command. But it can't give a fingerprint, and it doesn't know the password. A rule in the agent's settings can forbid `afakt secret` too. To stop accidents, the command also refuses when it finds `AI_AGENT`, `CLAUDECODE`, or `CODEX_THREAD_ID` in its environment.

**A person can still approve the wrong request.** A window that nobody expected is a reason to refuse.

A program that already controls the person's account can also wait for a real `reveal` and read the screen.

## Open questions

1. **How does the server pull the private image after GitHub refused an App installation token?** Settled: in a trial, GitHub's registry refused a GitHub App token. Pulls go through the server's `POST /api/v1/image-pulls` route, which keeps a classic `github-packages-token` inside the server and never hands the token or a signed link to a caller.
