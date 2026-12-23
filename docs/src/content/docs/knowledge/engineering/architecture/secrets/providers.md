---
type: Architecture
title: Secret providers
description: The Go interface that creates, checks, and refreshes secrets, how the server runs the vendors' own tools, and what each provider does.
x-afakt-id: 01magajv3afama3k7xnp04ze2k
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T04:44:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: high
      at: "2026-12-23T04:44:00Z"
tags: [afakt, secrets, architecture]
sidebar: {label: Providers, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Secret providers

A secret provider is the Go code in `afakt server` that creates, checks, and refreshes secrets of one [type](types.md). This page is for people and agents who build a provider, or the part of the server that calls one. Everything here is a proposal, apart from [what's settled](index.md#whats-settled).

## The interface

Each provider is a Go package with these three methods (proposed):

```go
// Provider creates, checks, and refreshes secrets of one type.
type Provider interface {
	Create(ctx context.Context, person Person, options Options) (Result, error)
	Check(ctx context.Context, value Value) error
	Refresh(ctx context.Context, value Value) (Result, error)
}

type Person interface {
	Show(ctx context.Context, line string) error
	Open(ctx context.Context, url, code string) error
	Ask(ctx context.Context, question Question) (Value, error)
}
```

- **`Person`** stands for whoever runs the command. `Show` gives them a line, `Open` a link with an optional code, and `Ask` a question that can hide the answer or offer choices. The server passes these through the [API](access.md#api) to `afakt secret`, and later to the web UI.
- **`Options`** has the client ID of a GitHub App, and whether there's a browser on the server's machine.
- **`Result`** has the value, the account, and when the value and its access token end. The server stores it, because a provider doesn't use the store or the database.
- **`Refresh`** is for types that [change in use](rotation.md#sign-ins-that-change-in-use), and `Check` for the others. The one that a type doesn't need returns `errors.ErrUnsupported`.
- **`Value`** prints as `[secret]`.
- **An error has a code,** and says whether the vendor had already [granted access](failures.md#rules).

![After a create command, the server checks the name and calls the provider. The provider runs codex in an empty folder. The link and code go back to the person, who approves in a browser. Then the provider returns the value. The server writes the item for version 1 and the record. It deletes the folder and answers without the value.](./sign-in.d2)

### Panics, limits, and cancelling

**Each call has goroutines of its own, and each of them turns a panic into the error `internal-error` and logs only the place in the code.** At the time limit, the server ends the vendor's tool and stops waiting. It ignores a late result, so a call that hangs holds up only its own secret.

`create` and `rotate` have 15 minutes, and `--timeout` changes that. They also end when the person cancels, or when nobody has read their events for 2 minutes. A check or a refresh has 2 minutes. The server never writes an answer to the database.

## Vendors' tools

`claude`, `codex`, and `agy` run as child processes of the server, which needs them for refreshes and checks too. Beside the person, a finished sign-in would have to cross the network.

1. Before the run, the server creates a folder that only its user can open, as the tool's temporary home. On Linux it's in memory, under `$XDG_RUNTIME_DIR` or the service's runtime folder. On macOS and Windows it's in the user's temporary folder on disk, where disk encryption has to protect the bytes of a deleted file.
2. The tool gets a short list of environment variables and inherits nothing else, such as an SSH agent. Only `claude setup-token` also gets what it needs to open a browser on a Linux desktop. A value goes into a file and not into a variable, with [one exception](#checks).
3. Settings make the tool use files and not the keychain. For [Codex](https://learn.chatgpt.com/docs/auth), that's `cli_auth_credentials_store = "file"`. For `agy`, it's the variable `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1`. Google [documents](https://antigravity.google/docs/cli/install) only the keyring. The variable's name is in the program itself, in versions 1.6.0 and 1.6.2.
4. For a refresh or a check, the tool can connect only to the vendor's hosts that it needs, through a proxy on the same machine.
5. After the run, the server deletes the folder, but not before the store has the value.

**The tool's output is never in a log or on a screen.** A provider reads it from a pseudo-terminal or a pipe, because `claude` prints the token there. At output that it doesn't recognize, it fails with `tool-failed`, and the error has only the exit status.

**Ending a tool ends everything that it started,** through its process group, or a job object on Windows. A file in the folder has the tool's process ID and start time. After a crash of the server, the next start ends a tool that's still running. Then it deletes the folder, unless a [refresh](rotation.md#after-a-crash) can still use it.

**Tested versions only.** Each provider lists the versions of the tool that its tests cover, and refuses others, because the output changes between versions.

## Each provider

| Provider | What it runs | What the person does | What it returns |
| --- | --- | --- | --- |
| `claude-code-oauth-token` | [`claude setup-token`](https://code.claude.com/docs/en/authentication), or nothing | [Approves in the browser, or pastes a token](#claude) | The token |
| `codex-login` | [`codex login --device-auth`](https://learn.chatgpt.com/docs/auth) | Opens a link on any computer, and types a one-time code there | `auth.json`, and the account that it names |
| `agy-login` | [`agy login --no-browser`](https://antigravity.google/docs/cli/install) | Opens a link on any computer, approves, pastes a code, and picks a plan | The token files, and the account's address |
| `anthropic-api-key`, `openai-api-key`, `gemini-api-key` | Nothing | Pastes a key at a hidden prompt | The key |
| `github-app-key` (proposed) | Nothing | Passes the file from GitHub, and the client ID as an option | The key, the client ID, and the App's name |

- **Codex:** a real sign-in worked on a server without a browser, and the test stored it. The person first has to allow [device codes](https://learn.chatgpt.com/docs/auth) in ChatGPT's security settings.
- **`agy`:** a real sign-in worked in a terminal on a Mac. A Linux server then used the stored files for a model request.

### Claude

**With a browser on the server's machine,** as on a Mac with `--local`, the provider runs `claude setup-token`. The tool opens the browser itself, and the provider reads the token from its output.

**Without one, the person runs `claude setup-token` on their own computer,** and gives the token to `afakt secret create` at a hidden prompt. That also happens over SSH, and with `--no-browser` or `--stdin` (proposed).

- **Tested with a real account:** on a server without a browser, the command failed twice with a pasted code. The reason may be the test's helper, which had changed the address that the browser returns to. On a computer with a browser it worked, and the person pasted the printed token at a hidden prompt.
- **Tested only with a made-up answer:** reading the token from the tool's output. If that fails, the prompt takes its place on a Mac too.

## Checks

**Before the server stores a new key or Claude token, it checks the value (proposed).** After a [refused request](rotation.md#refused-requests), it checks the stored value again.

| Type | Check | Cost |
| --- | --- | --- |
| `claude-code-oauth-token` | `claude` sends one short model request. The token is in the user settings of the temporary home | A little of the plan |
| `codex-login`, `agy-login` | Not for a new value, because the vendor's tool wrote the file. Later, a [refresh](rotation.md#sign-ins-that-change-in-use) | None |
| `anthropic-api-key` | `claude` sends one short model request. The key is in the same settings | About 0.1 cents |
| `openai-api-key` | `codex` sends one. It gets the key through `codex login --with-api-key`, on standard input | About 0.1 cents |
| `gemini-api-key` | `agy` sends one, with the key in the variable `GEMINI_API_KEY`, and `modelProvider` set to `gemini` in its settings | About 0.4 cents |
| `github-app-key` (proposed) | The provider asks GitHub [which App](https://docs.github.com/en/rest/apps/apps#get-the-authenticated-app) the key belongs to | None |

- **The costs come from short runs with real keys,** for Gemini with Google's `gemini` command. `agy` has run only with a made-up key against a made-up model.
- **`agy` [reads a key](https://antigravity.google/docs/cli/install) only from its environment (proposed),** so other programs of the server's user can see it for those seconds.
- **A check fails in two ways.** Either the vendor refuses the value, `value-refused`, or the check can't finish, `check-failed`. A new value isn't stored then.
- **`--no-check` skips the check of a new value,** which helps while the vendor is down.

## Open questions

1. **Can afakt check an API key with a request for the vendor's list of models?** That's free and doesn't need the vendor's tool. In a test, all three vendors answered it. But today's [rule](index.md#whats-settled) says that the vendor's tool makes this check. Recommendation: allow it for API keys, because the rule protects subscriptions.
