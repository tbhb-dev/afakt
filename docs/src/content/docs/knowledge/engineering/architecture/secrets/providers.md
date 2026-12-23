---
type: Architecture
title: Secret providers
description: The program that creates and checks secrets, the messages it exchanges with afakt server, and what each provider does.
x-afakt-id: 01magajv3afama3k7xnp04ze2k
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T04:10:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T04:10:00Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Providers, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Secret providers

A secret provider is a Go binary that creates, checks, and refreshes secrets of one [type](types.md). This page is for people and agents who build a provider, or the part of the server that runs one. Treat everything here as a proposal, apart from [what's settled](index.md#whats-settled).

## Location

**`afakt server` starts every provider, on its own machine (proposed).** `afakt secret` only shows questions and sends back the answers.

![After a create command, the server checks the name and starts the provider with an empty folder. In that folder, the provider runs codex. The link and code go back to the person, who approves in a browser. Then the provider returns the value and ends. The server writes the item for version 1 and the record. It deletes the folder and answers without the value.](./sign-in.d2)

Running the provider beside the person lost, because a finished sign-in would cross the network. For [refreshes](rotation.md) and checks, the server needs `claude`, `codex`, and `agy` anyway.

**Name and place:** `afakt-secret-TYPE`, such as `afakt-secret-codex-login`, in the folder that holds the `afakt` program. The server never searches `PATH`, and no setting names another folder. Both come in one signed release, so neither checks the other.

## The contract

Each run is one process. It exchanges JSON objects with the server, one on each line, on its standard input and output (proposed).

| Message | From | Fields | Meaning |
| --- | --- | --- | --- |
| `start` | Server | `operation`, `secret_type`, `name`, `home`, `options`, `value` | Begin. `operation` is `create`, `check`, or `refresh`. `value` is there for the last two |
| `progress` | Provider | `text` | Show one line |
| `open_url` | Provider | `url`, `user_code` | The person opens this link. `user_code` is there when the person has to type one in |
| `prompt` | Provider | `id`, `text`, `hidden`, `choices` | Ask the person. `hidden` turns the echo off |
| `response` | Server | `id`, `text` | The answer |
| `cancel` | Server | | Stop, and clean up |
| `result` | Provider | `value`, `account`, `expires_at`, `access_expires_at` | The run succeeded. After `check`, and after a `refresh` that wasn't due, there's no `value` |
| `error` | Provider | `code`, `message`, `issued` | The run failed. `issued` says whether the vendor had already granted access |

In a Codex sign-in, the provider writes these two lines:

```json
{"type":"open_url","url":"https://auth.openai.com/codex/device","user_code":"EXAMPLE-CODE"}
{"type":"result","value":"(the value)","account":{"email":"robin@example.com","plan":"pro","suffix":"7c41"},"access_expires_at":"2026-12-23T04:10:00Z"}
```

Rules for both sides:

- **The provider draws nothing.** It runs the vendor's tool on a pseudo-terminal, and turns what it reads there into messages. The token that `claude` prints never reaches a screen.
- **The provider doesn't use the store or the database.** It returns the value and ends. It also ends when its standard input closes, so none keeps running after a server crash.
- **One line has at most 128 KiB.** A longer line, an unknown message, or a message out of order ends the run.
- **The server never logs a line.** It decodes `value` and hidden answers into a Go type that prints as `[secret]`.
- **The server discards standard error,** because the vendor's tool could write a token there. It reports only the exit status.

This is the form of [Docker's credential helpers](https://github.com/docker/docker-credential-helpers), with more than one message in each direction, because a sign-in needs that. The values of [Git's helpers](https://git-scm.com/docs/gitcredentials) can't have line breaks. [Terraform's plugins](https://developer.hashicorp.com/terraform/plugin/terraform-plugin-protocol) need gRPC.

## The temporary home

1. Before the run, the server creates a folder that only its user can open. On Linux it's in memory, under `$XDG_RUNTIME_DIR` or the service's runtime folder. On macOS and Windows it's in the user's temporary folder on disk, where disk encryption has to protect the bytes of a deleted file.
2. The provider starts the vendor's tool with that folder as its home, and with a short list of environment variables. It inherits nothing else, so it can't reach an SSH agent or a desktop session. A value goes into a file there and not into a variable, with [one exception](#checks).
3. Settings make the tool use files and not the keychain. For [Codex](https://learn.chatgpt.com/docs/auth), that's `cli_auth_credentials_store = "file"`. For `agy`, it's the variable `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1`. Google's [documentation](https://antigravity.google/docs/cli/install) describes only the keyring. The variable's name is in the program itself, in versions 1.6.0 and 1.6.2, and other versions need a test first.
4. For a refresh or a check, the tool can connect only to the vendor's hosts that it needs, through a proxy on the same machine.
5. After the run, the server deletes the folder, but not before the store has the value. At its start, it also deletes the folders that a crash left, except one that a [refresh](rotation.md#after-a-crash) can still use.

## Each provider

| Provider | What it runs | What the person does | What it returns |
| --- | --- | --- | --- |
| `claude-code-oauth-token` | [`claude setup-token`](https://code.claude.com/docs/en/authentication) | Opens a link, approves, and pastes a code | The token, read from the output |
| `codex-login` | [`codex login --device-auth`](https://learn.chatgpt.com/docs/auth) | Opens a link and types a one-time code there | `auth.json`, and the account that it names |
| `agy-login` | [`agy login --no-browser`](https://antigravity.google/docs/cli/install) | Opens a link, approves, and pastes a code | The token files, and the account's address |
| `anthropic-api-key`, `openai-api-key`, `gemini-api-key` | A [check](#checks) | Pastes a key at a hidden prompt | The key |
| `github-app-key` (proposed) | A [check](#checks) | Passes the file from GitHub, and the client ID as an option | The key, the client ID, and the App's name |

- **Tested versions only.** Each provider lists the versions of the vendor's tool that its tests cover, and refuses others, because the output changes between versions.
- **A provider doesn't guess.** At output that it doesn't recognize, it ends the run with `provider-failed`, and doesn't show that output.
- **Only `afakt secret` opens a browser,** and never the vendor's tool on the server. With `--no-browser`, it only prints the link.

### Checks

**The provider that gets a value also checks it, before the server stores it (proposed).** For a stored value, after a [refused request](rotation.md#refused-requests), the server starts the same provider again. The operation is `check`, or `refresh` for `codex-login` and `agy-login`, because the vendor's tool can change those during a check.

| Type | Check | Of a new value | Cost |
| --- | --- | --- | --- |
| `claude-code-oauth-token` | `claude` sends one short model request. The token is in the user settings of the temporary home | Yes, because the provider read it from a terminal | A little of the plan |
| `codex-login`, `agy-login` | A [refresh](rotation.md#sign-ins-that-change-in-use), which asks for the account's limits or usage | No, the vendor's tool wrote the file | None |
| `anthropic-api-key` | `claude` sends one short model request. The key is in the same settings | Yes | Less than a cent |
| `openai-api-key` | `codex` sends one. It gets the key through `codex login --with-api-key`, on standard input | Yes | Less than a cent |
| `gemini-api-key` | `agy` sends one, with the key in the variable `GEMINI_API_KEY`, and `modelProvider` set to `gemini` in its settings. Nobody has tested this | Yes | Less than a cent |
| `github-app-key` (proposed) | The provider asks GitHub [which App](https://docs.github.com/en/rest/apps/apps#get-the-authenticated-app) the key belongs to | Yes | None |

- **The vendor's own tool sends each model request.** Asking the vendor for its list of models lost, because afakt doesn't send requests of its own there.
- **`agy` is the exception for variables (proposed).** It [reads a key](https://antigravity.google/docs/cli/install) only from its environment, so other programs of the server's user can see the key for those seconds.
- **A check fails in two ways.** Either the vendor refuses the value, `value-refused`, or the check can't finish, `check-failed`. A new value isn't stored then.
- **`--no-check` skips the check of a new value,** which helps while the vendor is down.

## Time limits, errors, and cancelling

- **A run has 15 minutes in total,** and `--timeout` changes that. A check or refresh without a person has 2 minutes.
- **A run ends when nobody has read its events for 2 minutes.**
- **To cancel,** the server sends `cancel` and waits 5 seconds. Then it ends the provider and everything that the provider started.
- **When `issued` is true,** the person sees where to revoke the access that afakt threw away.

The server keeps a run in memory and never writes an answer to the database. [Access](access.md#api) has the requests for a run.

## Open questions

1. **Does Codex sign in through `codex login --device-auth` or through its [app server](https://learn.chatgpt.com/docs/app-server)?** Recommendation: the app server, after a test shows that it writes the same `auth.json`. Its messages are JSON, so the provider doesn't have to read a terminal.
2. **Does `claude setup-token` work with a pasted code when it can't open a browser on the server?** The [documentation](https://code.claude.com/docs/en/authentication) describes a pasted code, but doesn't mention this command. Recommendation: test it on macOS and Linux before building the provider.
