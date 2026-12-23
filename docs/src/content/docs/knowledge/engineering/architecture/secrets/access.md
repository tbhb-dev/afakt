---
type: Architecture
title: Access to secrets
description: Who can manage, use, or see a secret, how afakt records each use, and how decrypt works.
x-afakt-id: 01magajv3mf3htqh1dv1navjy8
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:19:25Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T02:19:25Z"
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
| A person who manages the project | Yes | Yes | No | Only through [decrypt](#decrypt) |
| LLM gateway | No, but it can ask the secrets service for a refresh | Its own types | Its own types | |
| Other parts of the server, such as the forge | No | Their own types | Their own types | |
| An agent with an identity of its own | No | No | No | No |
| A workload | No | No | Through the gateway, which adds the credential outside the workload | No |

**An agent never gets a permission on secrets.** One rule in the server's policy denies it for every agent and workload identity, and other rules can't override that. The agents' command, `af`, has no `secret` command, and a workload can't call the management API at all.

**One gap remains until the API has authentication.** An agent that a person runs on their own computer, outside a workload, has the same user as the person. Through the server's socket, it can list, rotate, update, or delete secrets. Only `decrypt` stops it, because that needs [proof of presence](#decrypt).

Even without seeing a secret, an agent can spend money through the gateway. Limits for that belong to the gateway.

## Grants

A **grant** allows one part of the server to use one secret for one purpose. The secrets service gives it out on request:

| Part | Purpose | Ends |
| --- | --- | --- |
| LLM gateway | The model requests of one launch, through one profile | With the launch |
| Secrets service | One refresh or one check | With the run |
| Usage job | One read of a vendor's usage report | With the request |
| Forge, webhooks, telemetry | One operation, or one connection | With it |

The secrets service checks that the type allows that part. It then writes the record and hands out the value. A part keeps the value in memory for as long as its grant lasts, and drops it when the record moves to a new version.

A `POST` with a grant doesn't return the value over the API, not even to an administrator. Grants work only inside the server process.

## Records

**The audit entry comes first.** The server writes one for each grant and each management call, before it does anything else. If it can't, it refuses the call with `audit-unavailable`.

| Event | Contents besides time, secret ID, and version |
| --- | --- |
| Created, rotated, updated, deleted | Who, from which client, and which fields changed. An `update` also records the old description or date |
| Refreshed | Server instance, and the launch that caused it |
| Granted | Which part, for which purpose, and for which launch |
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

With `?dry_run=true`, a request only checks the caller, the options, the provider, and the store. [The provider page](providers.md#runs-in-the-api) has the rest of the requests for a run.

## Decrypt

`afakt secret decrypt NAME` is the only command that shows a value. A person uses it to move a secret elsewhere or to compare it with the vendor's page. afakt itself works without it, and a deployment can turn it off with `secrets.decrypt = false`.

**Each call needs proof that a person is there (proposed).** The command can't answer for the person, and no option skips it. In that, it's the one exception to the rule that every prompt has an option.

| Where the server runs | Proof |
| --- | --- |
| macOS | [Touch ID, Apple Watch, or the password](https://developer.apple.com/documentation/localauthentication/lapolicy/deviceownerauthentication) of the Mac's user |
| Linux with a desktop | The user's password, through [`polkit`](https://polkit.pages.freedesktop.org/polkit/polkit.8.html) |
| Windows | [Windows Hello](https://learn.microsoft.com/en-us/uwp/api/windows.security.credentials.ui.userconsentverifier) |
| Anywhere else, and every remote server | A passkey, in the web UI |

If the command runs on another machine than the server, the proof is always a passkey. The value then crosses the network once, over an encrypted connection. Both need authentication in the API. [Until then](deployment.md#until-the-api-has-authentication), `decrypt` works only on the server's machine, with the proof of that system. If none of these works, it refuses with `presence-unavailable`. A typed confirmation isn't enough, because a program can type it.

A call takes these steps:

1. In the terminal, the command shows the record of the secret, and what a copy can do. To go on, the person types the secret's name.
2. Next, the server requests the proof. A window of the system shows the name of the secret, and closes after 60 seconds.
3. Then it writes the audit entry. Without the entry, it stops.
4. Only now does the value go to the command, in a response that no cache can store.
5. On the person's side, the command shows it on a separate screen of the terminal, and clears that screen at the next key press.

Rules for the output:

- **In a terminal,** the value never becomes part of the history that a person can scroll back to. A terminal that records its session keeps it anyway, and the command says so.
- **`--output FILE`** creates a file that only the user can read. It never overwrites one.
- **`--output -`** writes to a pipe. Without that option, the command refuses to write anywhere but a terminal.
- **One secret for each call.** There's no list and no pattern.
- **There's no JSON output,** because scripts and logs keep JSON.

The type matters too. For `codex-login` and `agy-login`, the command warns that using the copy ends afakt's own sign-in, because each refresh token works once. For `ssh-signing-key`, it always refuses.

### Agents and decrypt

An agent that runs as the same user as the person can start the same commands. These things stand in its way, from strongest to weakest:

1. The proof of presence. An agent can't give a fingerprint, and it doesn't know the password.
2. A policy in the server, for each agent that has an identity of its own.
3. The command's name. A rule in an agent's settings can forbid `afakt secret`, and a workload doesn't have the command.
4. A check of the environment. The command refuses when it finds `AI_AGENT`, `CLAUDECODE`, or `CODEX_THREAD_ID` in its environment. An agent can remove a variable, so this only stops accidents.

**A person can still approve the wrong request.** The window shows which secret and which program asked, so a window that nobody expected is a reason to refuse. A program that already controls the person's account can also wait for a real `decrypt` and read the screen. [Exposure](exposure.md) has the rest.

## Open questions

1. **How does Windows Hello work for a server without a window?** The function needs one. Recommendation: test it from a background process, and use a passkey in the web UI if it fails.
2. **Does `decrypt` need proof of presence each time?** Recommendation: yes. An agent on the person's computer can get around the command's name, and also around a rule in its own settings. It can't give a fingerprint.
3. **Does the web UI show a decrypted value, or only collect the proof?** Recommendation: only the proof. The value goes to the command that asked.
4. **How long do audit entries stay?** Recommendation: as long as every other audit entry of the server.
