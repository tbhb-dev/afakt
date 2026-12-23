---
type: Architecture
title: Secret providers
description: The program that creates one kind of secret, the messages it exchanges with afakt server, and what the first six providers do.
x-afakt-id: 01magajv3afama3k7xnp04ze2k
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:14:10Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T02:14:10Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Providers, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Secret providers

A secret provider is a Go binary that creates secrets of one [type](types.md). For `codex-login`, it runs the Codex sign-in. For `anthropic-api-key`, it asks for a key. This page is for people and agents who build a provider, or the part of the server that runs one.

## Location

**`afakt server` starts every provider, on its own machine (proposed).** `afakt secret` and the web UI only show what the provider asks and send back the answers. Neither starts a provider.

![The afakt secret command starts a run on the server. The server checks that the name is free and starts the provider binary with an empty folder. For the sign-in, the provider runs codex with that folder as its home. Its link and one-time code go back through the provider and the server to the command, which shows them. A person approves in a browser. Codex writes its sign-in file, and the provider passes the value to the server and ends. The server checks the value and writes the item for version 1, then the record. After that it deletes the folder and returns the record without the value.](./sign-in.d2)

The other way was to run the provider beside the person, and to send the finished secret to the server. It lost for four reasons:

- For [refreshes](rotation.md) and checks, the server needs `claude`, `codex`, and `agy` anyway. One machine is enough to install and pin them on.
- A finished sign-in never crosses the network.
- One machine signs in and uses the sign-in. That works even when a vendor ties a sign-in to one machine.
- Terminal and web UI take the same path. That leaves one flow to build and test.

In return, nobody can sign in through a server that lacks the vendor's tool. An error then gives the tool and the version to install.

## Discovery and trust

- **Name:** `afakt-secret-TYPE`, such as `afakt-secret-codex-login`.
- **Place:** the folder that holds the `afakt` program, and no other. The server never searches `PATH`, and no setting names another folder.
- **Version:** a provider belongs to one afakt release. Server and provider compare their releases in the first message, and the server stops the run when they differ.
- **Trust:** a provider comes in the same signed release as `afakt`. Someone who can replace a provider in that folder can replace `afakt` too, so a separate check wouldn't help.

**Only afakt adds providers (proposed).** A new one is a change to this repository, together with its type. A secret of a kind that nobody foresaw uses the type `generic`. Third-party providers would each see a secret in the clear, and would bring types that no part of the server knows how to use.

## The contract

The server starts one process for each run (proposed). Each message is one JSON object on one line. The server writes to the provider's standard input, and the provider answers on standard output.

| Message | From | Fields | Meaning |
| --- | --- | --- | --- |
| `start` | Server | `release`, `operation`, `secret_type`, `name`, `home`, `options`, `value` | Begin. `operation` is `create` or `refresh`. `value` is there only for `refresh` |
| `ready` | Provider | `release` | The provider can begin |
| `say` | Provider | `text` | Show one line of progress |
| `open` | Provider | `url`, `code` | The person opens this link. `code` is there when the person has to type one in |
| `ask` | Provider | `id`, `prompt`, `hidden`, `choices` | Ask the person. `hidden` turns the echo off |
| `answer` | Server | `id`, `text` | The answer |
| `cancel` | Server | | Stop, and clean up |
| `done` | Provider | `value`, `account`, `expires_at`, `access_expires_at` | The run succeeded. After `refresh`, no `value` means that nothing was due |
| `failed` | Provider | `code`, `message`, `issued` | The run failed. `issued` says whether the vendor had already granted access |

A Codex sign-in looks like this, with the value cut out:

```json
{"type":"start","release":"0.4.0","operation":"create","secret_type":"codex-login","name":"codex-primary","home":"/run/afakt/run-8c1f"}
{"type":"ready","release":"0.4.0"}
{"type":"open","url":"https://auth.openai.com/codex/device","code":"EXAMPLE-CODE"}
{"type":"done","value":"(the value)","account":{"email":"robin@example.com","plan":"pro","suffix":"7c41"},"access_expires_at":"2026-12-23T04:10:00Z"}
```

Rules for both sides:

- **The provider draws nothing.** It runs the vendor's tool on a pseudo-terminal of its own, and turns what it reads there into `open`, `ask`, and `say`. The token that `claude` prints stays in the provider's memory and never reaches a screen.
- **The provider doesn't use the store or the database.** It returns the value and ends.
- **A provider ends when its standard input closes.** After a server crash, none keeps running.
- **One line has at most 128 KiB.** A longer line, an unknown message, or a message out of order ends the run.
- **The server never logs a line.** It decodes `value` and hidden answers into a Go type that prints as `[secret]`.
- **Standard error isn't trusted.** The vendor's tool could write a token there. The server discards it, and reports only the exit status.

## Why this form

| Existing form | What it does | Why afakt differs |
| --- | --- | --- |
| [Docker's credential helpers](https://github.com/docker/docker-credential-helpers) | One process for each call. It exchanges JSON on standard input and output | One question and one answer. There's no way to show a link and wait |
| [Git's credential helpers](https://git-scm.com/docs/gitcredentials) | One process for each call, with `key=value` lines. A helper may write to the terminal itself | A value can't contain a line break, and the web UI has no terminal |
| [Terraform's plugins](https://developer.hashicorp.com/terraform/plugin/terraform-plugin-protocol) | A process that serves gRPC. The protocol has versions, and plugins come from a registry | It's built for plugins from any author. The providers of afakt come from one release |

afakt's form is Docker's, with more than one message in each direction. A sign-in that takes minutes needs that.

An extra pipe for the value alone would keep it apart from the other messages. It lost because Go can't pass extra files to a process [on Windows](https://pkg.go.dev/os/exec#Cmd).

## The isolated home

Vendors' tools keep a sign-in in files, and for `codex` and `agy` nobody can avoid that. These steps limit where the file is and how long it exists:

1. Before the run, the server creates a folder that only its user can open. `start` has the path. On Linux it's in memory, under `$XDG_RUNTIME_DIR` or the service's runtime folder. On macOS and Windows it's on disk, in the user's temporary folder.
2. The provider starts the vendor's tool with that folder as its home, and with a short list of environment variables. It inherits nothing else, so it can't reach an SSH agent or a desktop session. Never put a secret in a variable.
3. Settings make the tool use files: `cli_auth_credentials_store = "file"` for [Codex](https://learn.chatgpt.com/docs/auth), and `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1` for `agy`. Otherwise the tool could write to the keychain of the server's user.
4. For a refresh, the tool can connect only to the vendor's hosts that a refresh needs, through a proxy on the same machine.
5. After the run, the server deletes the folder, but not before the store has the value. At its start, it also deletes the folders that a crash left, except one that a [refresh](rotation.md#after-a-crash) can still use.

On a disk, deleting a file doesn't guarantee that nobody can read its bytes again. Disk encryption covers that case.

## The first six providers

| Provider | What it runs | What the person does | What it returns |
| --- | --- | --- | --- |
| `claude-code-oauth-token` | [`claude setup-token`](https://code.claude.com/docs/en/authentication) | Opens a link, approves, and pastes the code that the browser shows | The token, read from the output of `claude`, which prints it and stores it nowhere |
| `codex-login` | [`codex login --device-auth`](https://learn.chatgpt.com/docs/auth) | Opens a link and types a one-time code there | The contents of `auth.json`, and the account that it names |
| `agy-login` | [`agy login --no-browser`](https://antigravity.google/docs/cli/install) | Opens a link, approves, and pastes a code | The contents of the token files, and the account's address |
| `anthropic-api-key` | Nothing | Pastes a key at a hidden prompt | The key |
| `openai-api-key` | Nothing | Pastes a key at a hidden prompt | The key |
| `gemini-api-key` | Nothing | Pastes a key at a hidden prompt | The key |

- **Tested versions only.** Each sign-in provider lists the versions of the vendor's tool that its tests cover, and refuses others. It has to recognize links, prompts, and tokens in the output, and those change between versions.
- **A provider doesn't guess.** At output that it doesn't recognize, it ends the run with `provider-failed`. The person never sees that output, because it could contain a token.
- **The browser is the person's.** `afakt secret` opens the link on the person's machine, or only prints it with `--no-browser`. On the server, the provider keeps the vendor's tool from opening one.
- **Keys go through one shared package.** The server checks the key afterward, and [that check](types.md#checks) isn't part of the provider.
- **Codex's structured interface (proposed).** Codex's [app server](https://learn.chatgpt.com/docs/app-server) offers the same device sign-in as JSON messages. The link and the code are fields, and the provider doesn't have to read a terminal.

## Runs in the API

A run is a resource, so a terminal and a browser use it in the same way:

| Route | Does |
| --- | --- |
| `POST /api/v1/secret-provider-runs` | Starts a run to create or rotate a secret |
| `GET /api/v1/secret-provider-runs/{id}/events` | Streams `say`, `open`, `ask`, and the end as server-sent events. A client that lost the connection continues from the last event |
| `POST /api/v1/secret-provider-runs/{id}/answer` | Sends one answer |
| `POST /api/v1/secret-provider-runs/{id}/cancel` | Cancels the run |

`done` reaches the client without the value. The server keeps a run in memory and never writes an answer to the database. With more than one server instance, an instance that gets a request for another's run passes it on.

## Time limits, errors, and cancelling

- **A run has 15 minutes in total,** and `--timeout` changes that. There's one limit for the whole run, because a slow person looks the same as a slow vendor.
- **A run ends when nobody has read its events for 2 minutes.** That covers a closed laptop or browser tab.
- **To cancel,** the server sends `cancel` and waits 5 seconds. Then it ends the provider and everything that the provider started.
- **When `issued` is true,** the vendor has granted access that afakt then threw away. The person sees where to revoke it.

| Code | Cause |
| --- | --- |
| `provider-missing` | The binary isn't in the folder of `afakt` |
| `provider-mismatch` | The binary comes from another release |
| `provider-tool-missing` | The server's machine lacks the vendor's tool |
| `provider-tool-untested` | The vendor's tool has a version that the provider doesn't know |
| `provider-failed` | The provider or the vendor's tool ended with an error, or said something unexpected |
| `provider-timeout` | The time limit passed |
| `sign-in-refused` | The vendor refused the sign-in, or the person declined it |
| `value-invalid` | The value isn't what its type expects |
| `cancelled` | The person cancelled |

After the provider ends, the server checks the value and can still fail with `value-refused`. [Failures](failures.md) has the text that a person sees for each code.

## Open questions

1. **Does Codex sign in through `codex login --device-auth` or through its app server?** Recommendation: the app server, after a test shows that it writes the same `auth.json`.
2. **Does `claude setup-token` work with a pasted code when it can't open a browser on the server?** The [documentation](https://code.claude.com/docs/en/authentication) describes a pasted code, but doesn't mention this command. Recommendation: test it on macOS and Linux before building the provider.
3. **Is a folder on an encrypted disk good enough on macOS?** Recommendation: yes. A disk in memory needs extra system tools and shows up as a volume.
4. **Can someone outside afakt add a provider?** Recommendation: no, until a secret turns up that `generic` can't serve.
