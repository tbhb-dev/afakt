---
type: Architecture
title: Access to secrets
description: Who can manage, use, or see a secret, how a worker gets a token from a GitHub App, how afakt records each use, and how decrypt works.
x-afakt-id: 01magajv3mf3htqh1dv1navjy8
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
sidebar: {label: Access, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Access to secrets

People manage secrets, and parts of the server use them. An agent does neither. This page is for people and agents who build the API, the audit log, or a part of the server that needs a secret.

## Who can do what

| Who | Create, rotate, update, delete | List and view | Use the value | See the value |
| --- | --- | --- | --- | --- |
| The person who runs afakt | Yes | Yes | No | Only through [decrypt](#decrypt) |
| LLM gateway | No, but it can ask the secrets service for a refresh | Its own types | Its own types | |
| Other parts of the server, such as the forge | No | Their own types | Their own types | |
| A worker, or `afakt` with `--local` | No | No | No, but it can get a [token for a pull](#tokens-from-a-github-app) | No |
| An agent with an identity of its own | No | No | No | No |
| A workload | No | No | Through the gateway, which adds the credential outside the workload | No |

**An agent never gets a permission on secrets.** One rule in the server's policy denies it for every agent and workload identity, and other rules can't override that. The agents' command, `af`, has no `secret` command, and a workload can't call the management API at all.

**One gap remains until the API has authentication.** An agent that a person runs on their own computer, outside a workload, has the same user as the person. Through the server's socket, it can list, rotate, update, or delete secrets, and get a token that reads private images. Only `decrypt` stops it, because that needs [proof of presence](#decrypt).

Even without seeing a secret, an agent can spend money through the gateway. Limits for that belong to the gateway.

## Grants

A **grant** allows one part of the server to use one secret for one purpose. The secrets service gives it out on request:

| Part | Purpose | Ends |
| --- | --- | --- |
| LLM gateway | The model requests of one launch, through one profile | With the launch |
| Secrets service | One refresh or one check | With the run |
| Usage job | One read of a vendor's usage report | With the request |
| Secrets service | One token from a GitHub App's key | When GitHub has answered |
| Forge, webhooks, telemetry | One operation, or one connection | With it |

The type has to allow that part. If it does, the secrets service writes the record and hands out the value, which the part keeps in memory until its grant ends or the record moves to a new version. No request to the API returns a value for a grant.

## Tokens from a GitHub App

Workload images with agents in them are private packages in GitHub's container registry. The worker pulls and caches them. With `--local`, the `afakt` command does that itself.

**The key of the App never leaves the server (proposed).** With it, the server signs a request and gets an [installation token](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-an-installation-access-token-for-a-github-app) from GitHub. GitHub ends each one after an hour and limits it to the permissions that the server names:

| For | Who gets the token | It allows |
| --- | --- | --- |
| Pulling a private image | The worker, or `afakt` with `--local` | Reading packages |
| Cloning or fetching a repository for a workload | The worker | Reading that repository |
| Pushes, pull requests, and reviews | Nobody. The forge part of the server uses it | What the operation needs, in one repository |

A pull takes these steps:

1. The worker or the `afakt` command sends the image's name to the server and requests a token. It does that each time, even when it has the image in its cache, because only the registry knows which version the name stands for now.
2. The server checks who's calling. A worker gets a token only for an image of a workload that the server gave it.
3. Next comes the audit entry. After that, GitHub makes a token that can only read packages. A setting says which secret belongs to which registry.
4. With the token in memory, the worker or the command signs in to the registry and pulls. A pull of more than an hour needs another token.
5. Afterward it [revokes](https://docs.github.com/en/rest/apps/installations#revoke-an-installation-access-token) the token. After a crash, the token ends by itself.

Both ways work before the API has authentication:

- **A worker** uses its link to the server, where both sides have a certificate. That link exists, but has no requests yet.
- **`afakt` with `--local`** uses the server's Unix socket, which only the person's user can open. That includes [an agent of the same user](#who-can-do-what). Private images need a running server on that computer, though the workload itself doesn't.

A token is never part of the task that starts a workload, because the workflow service keeps tasks in its history. It's also never in a file, a log, a command line, or the workload.

What lost:

- **A classic personal access token on each machine.** That's the only kind that GitHub [documents](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry) for a pull like this. Each worker would keep a token that works for months, for every package that its owner can read.
- **The App's key on each machine.** Whoever took over one worker could make tokens until someone deletes the key.
- **Pulls through the server.** Every image would cross the server's connection. If the registry refuses the App's tokens, this way comes back.

## Records

**The audit entry comes first.** The server writes one for each grant and each management call, before it does anything else. If it can't, it refuses the call with `audit-unavailable`.

| Event | Contents besides time, secret ID, and version |
| --- | --- |
| Created, rotated, updated, deleted | Who, from which client, and which fields changed. An `update` also records the old description or date |
| Refreshed | Server instance, and the launch that caused it |
| Granted | Which part, for which purpose, and for which launch |
| Token made | For whom, for which image or repository, with which permissions, and until when |
| Decrypted, or refused | Who, from which client, how they proved presence, and where the value went: terminal, file, or pipe |
| Failed | What the server tried, and the error code |

A model request has an entry of its own in the gateway's log, with the ID of its grant. One audit entry for each of thousands of requests would add only noise.

Entries never contain a value, a hidden answer, or the text of a vendor's error. They remain after someone deletes the secret.

## Gateway profiles

A **profile** pairs one of the gateway's LLM providers with one secret of the type that this provider takes. `claude-code:primary` and `claude-code:secondary` use the same LLM provider with two secrets.

- **A profile stores the secret's ID,** so a [new secret with the same name](types.md#names-and-references) doesn't become part of it.
- **The gateway refuses a pair that doesn't fit,** such as `codex` with a secret of the type `anthropic-api-key`.
- **Limits belong to the secret.** If two profiles use one secret, they share its rate limit and its spending cap. When the plan runs out, it runs out for both. The vendor counts them together too.
- **An LLM provider and a secret provider aren't the same.** The first is where the gateway sends requests. The second is the program that creates a secret.

## API

| Command | Request |
| --- | --- |
| `create` | `POST /api/v1/secret-provider-runs` |
| `rotate` | `POST /api/v1/secret-provider-runs`, with the secret's ID |
| `list` | `GET /api/v1/secrets` |
| `view` | `GET /api/v1/secrets/{id}` |
| `update` | `PATCH /api/v1/secrets/{id}`, with `If-Match` |
| `delete` | `DELETE /api/v1/secrets/{id}`, with `If-Match` |
| `decrypt` | `POST /api/v1/secrets/{id}/decrypt` |
| `afakt workload create --local`, for a private image | `POST /api/v1/image-tokens`, with the image's name (proposed) |

With `?dry_run=true`, a request only checks the caller, the options, the provider, and the store. [The provider page](providers.md#runs-in-the-api) has the rest of the requests for a run.

## Decrypt

`afakt secret decrypt NAME` is the only command that shows a value. A person uses it to move a secret elsewhere or to compare it with the vendor's page. afakt itself never needs it.

**Each call needs proof that a person is there (proposed).** The command can't answer for the person, and no option skips it. In that, it's the one exception to the rule that every prompt has an option.

| Where the server runs | Proof |
| --- | --- |
| macOS | [Touch ID, Apple Watch, or the password](https://developer.apple.com/documentation/localauthentication/lapolicy/deviceownerauthentication) of the Mac's user |
| Linux with a desktop | The user's password, through [`polkit`](https://polkit.pages.freedesktop.org/polkit/polkit.8.html) |
| Windows | [Windows Hello](https://learn.microsoft.com/en-us/uwp/api/windows.security.credentials.ui.userconsentverifier) |
| Anywhere else, and every remote server | A passkey, in the web UI |

If the command runs on another machine than the server, the proof is always a passkey. The web UI only collects that proof. An encrypted connection takes the value to the command, once. Both need authentication in the API. [Until then](deployment.md#until-the-api-has-authentication), `decrypt` works only on the server's machine, with the proof of that system. If none of these works, it refuses with `presence-unavailable`. A typed confirmation isn't enough, because a program can type it.

The person first types the secret's name. Next comes the proof, in a window of the system that shows the secret's name and closes after 60 seconds. Then the server writes the audit entry, or stops. Only now does the value go to the command, in a response that no cache can store.

[The manual page](../../../../reference/commands/afakt/afakt-secret-decrypt.1.md) describes the output in a terminal, a file, or a pipe. There's no JSON output, because scripts and logs keep JSON, and one call never shows more than one secret.

The type matters too. For `codex-login` and `agy-login`, the command warns that using the copy ends afakt's own sign-in, because each refresh token works once. For `github-app-key` and `ssh-signing-key`, it always refuses. GitHub makes a new App key at any time, so nobody has to copy one out of afakt.

### Agents and decrypt

An agent that runs as the same user as the person can start the same commands. These things stand in its way, from strongest to weakest:

1. The proof of presence. An agent can't give a fingerprint, and it doesn't know the password.
2. A policy in the server, for each agent that has an identity of its own.
3. The command's name. A rule in an agent's settings can forbid `afakt secret`, and a workload doesn't have the command.
4. A check of the environment. The command refuses when it finds `AI_AGENT`, `CLAUDECODE`, or `CODEX_THREAD_ID` in its environment. An agent can remove a variable, so this only stops accidents.

**A person can still approve the wrong request.** The window shows which secret and which program asked, so a window that nobody expected is a reason to refuse. A program that already controls the person's account can also wait for a real `decrypt` and read the screen. [Exposure](exposure.md) has the rest.

## Open questions

1. **How does Windows Hello work for a server without a window?** The function needs one. Recommendation: test it from a background process, and use a passkey in the web UI if it fails.
2. **Does GitHub's container registry accept an installation token outside GitHub's own workflows?** Nobody has tested it, and GitHub documents only a classic personal access token. Recommendation: test it before building any of this, with both of the package permissions that the [API](https://docs.github.com/en/rest/apps/apps#create-an-installation-access-token-for-an-app) knows, `packages` and `organization_packages`. If the registry refuses, pulls go through the server, which adds one classic token as the gateway does for model requests. No worker gets that token.
3. **Can the server limit such a token to one image?** GitHub documents the limit for repositories, not for packages. Recommendation: try it in the same test. If it fails, accept that a token for one image reads every package that its App can read.
