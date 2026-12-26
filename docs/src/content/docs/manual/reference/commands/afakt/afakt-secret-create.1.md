---
type: CLI Reference
title: afakt-secret-create(1)
sidebar:
  label: afakt secret create
  order: 7.1
description: Create a secret by signing in to a service or giving afakt a key.
tags: [afakt, cli, secrets]
status: draft
updated: "2026-12-23"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-23T04:44:00Z"
x-afakt-paths:
  - internal/adapter/outbound/secretprovider/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-secret-create(1)

This page is a draft of a command that nobody has built. Its name and options can still change (proposed).

## Name

afakt-secret-create - create a secret by signing in to a service or giving afakt a key

## Synopsis

```text
afakt secret create TYPE NAME [--description TEXT] [--expires DATE]
                    [--stdin] [--no-browser] [--skip-check]
                    [--timeout DURATION] [--dry-run] [--json]
```

## Description

Creates a secret of the type `TYPE` with the name `NAME`. You can't change either later. A name has 1 to 63 lowercase letters, digits, and dashes, and starts with a letter.

Your terminal shows links and questions, and never shows the value. The service has to accept a key or a Claude token before the server stores it. If any step fails, the server doesn't store anything, and the name is still free.

## Types

| Type | For | How |
| --- | --- | --- |
| `claude-code-oauth-token` | Claude Code with a Claude subscription | Sign-in in the browser of the server's machine, or a token that you paste |
| `codex-login` | Codex with a ChatGPT sign-in | Send the saved `auth.json` through the [server's Unix socket](#store-a-codex-sign-in-through-the-server) |
| `agy-login` | Antigravity with a Google Account | Send `agy`'s file through the [server's Unix socket](#store-an-agy-sign-in-through-the-server), or sign in with [`afakt llm profile create`](afakt-llm-profile-create.1.md#sign-in-to-agy) |
| `anthropic-api-key`, `openai-api-key`, `gemini-api-key` | The vendor's API | You paste a key |
| `github-packages-token` | Private images on GitHub | You paste a classic token with only `read:packages` |

The server uses `claude` to check a Claude token and checks an imported Codex sign-in locally.

**On a server without a browser,** run `claude setup-token` on your own computer, and paste the token that it prints. You get that prompt over SSH, on a machine without a desktop, or with `--no-browser`.

## Options

`--description TEXT`
: A note for people. Don't put a secret in it.

`--expires DATE`
: The day when the value ends, such as `2027-06-30`. afakt warns 30 days, 7 days, and 1 day before. For `claude-code-oauth-token` the default is one year from now. If you made the token earlier, give the day when it ends.

`--stdin`
: Read the key or token from standard input without a prompt. One line break at the end doesn't count.

`--no-browser`
: Print the link without opening it. For `claude-code-oauth-token`, ask for a token.

`--skip-check`
: Store a key or a Claude token in the `unchecked` state. The server requires a check for `codex-login` and `github-packages-token`, including on a dry run.

`--timeout DURATION`
: Give up after this time, such as `5m`. The default is `15m`.

`--dry-run`
: Check the name, the type, and the store, and stop there.

`--json`
: Write the new secret as JSON, in the form of [afakt-secret-view(1)](afakt-secret-view.1.md#json-output).

Only the result goes to standard output. Links and questions go to standard error.

## Exit status

`0`
: The secret exists.

[afakt-secret(1)](afakt-secret.1.md#exit-status) explains the others.

## Examples

```console
$ afakt secret create codex-login codex-primary
Open this link and type the code:

  https://auth.openai.com/codex/device
  Code: EXAMPLE-CODE

Waiting for OpenAI. This stops in 15 minutes. Press Ctrl-C to cancel.
Signed in as robin@example.com (pro).
Created codex-primary (codex-login, version 1).
```

```console
$ afakt secret create anthropic-api-key anthropic-ci --expires 2027-06-30
Paste the API key (it stays hidden), then press Ctrl+D:
Checking the key with one short request, which costs about 0.1 cents.
Created anthropic-ci (anthropic-api-key, version 1).
It expires on 2027-06-30.
```

Create a Claude token on a server without a browser:

```console
$ ssh -t build.example.com afakt secret create claude-code-oauth-token claude-primary
Run this on a computer with a browser: claude setup-token
Paste the token (it stays hidden), then press Ctrl+D:
Checking the token with one short request, which uses a little of your plan.
Created claude-primary (claude-code-oauth-token, version 1).
It expires on about 2027-12-23.
```

Read the key from another program, so that it's never on the screen or in the shell's history:

```sh
op read "op://ci/openai/key" | afakt secret create openai-api-key openai-ci --stdin
```

### Store a Codex sign-in through the server

Sign in to ChatGPT with `codex login` in a separate Codex home that you use only for afakt. Set `cli_auth_credentials_store = "file"` in that home's `config.toml` so that Codex writes `auth.json`. Send the whole file to the server as base64. Keep it out of shell history and terminal output.

```sh
jq -Rs '{name: "chat", type: "codex-login", value: @base64}' auth.json |
  curl --unix-socket "$socket" --json @- http://localhost/api/v1/secrets
afakt llm profile create codex primary --secret chat
```

Set `socket` to the server's Unix socket. Its default on macOS is under [Files in afakt-server-start(1)](afakt-server-start.1.md#files). The server checks the file and records the access token's exact expiry. When it expires, import a new sign-in under a new name and point the profile to it. [See how to update the profile.](afakt-server-start.1.md#description)

### Store a GitHub packages token through the server

Sign in as `tbhb-agent` at [GitHub's token settings](https://github.com/settings/tokens) and create a classic personal access token with only `read:packages`. Choose 90 days. The server accepts an end date up to 366 days away.

With `afakt server start` running on a Mac with its built-in database on disk, run this command in Bash, paste the token, and press Return.

```bash
(
  IFS= read -rs token
  printf '{"name":"images","type":"github-packages-token","value":"%s"}' \
    "$(printf '%s' "$token" | base64 | tr -d '\n')" |
    curl -q --unix-socket "$HOME/Library/Application Support/dev.afakt/run/server.sock" \
      --json @- http://localhost/api/v1/secrets
)
```

Bash hides your input. afakt contacts GitHub without a proxy to check the token at creation time, and GitHub lets the owner change its scopes later.

### Store an agy sign-in through the server

A script can save a sign-in too. It gives `agy login --no-browser` a home folder of its own for afakt, and sets `AGY_UNIFIED_LOGIN=0` and `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1`. `agy` then writes a file. `AGY_UNIFIED_LOGIN=0` selects the older kind of sign-in, because the newer kind doesn't work in a workload. Send the file to the server as base64, with `skip_check` set to `true`:

```sh
jq -Rs '{name: "agy-primary", type: "agy-login", value: @base64, skip_check: true}' \
  "$agy_home/.gemini/antigravity-cli/antigravity-oauth-token" |
  curl --unix-socket "$socket" --json @- http://localhost/api/v1/secrets
afakt llm profile create agy primary --secret agy-primary
```

Set `socket` to the server's Unix socket, whose default on macOS is under [Files in afakt-server-start(1)](afakt-server-start.1.md#files). The server keeps the file unchanged, apart from space at both ends, and it doesn't need `agy` for this.

The server can't check an `agy` sign-in yet, so the secret has the state `unchecked`. Without `skip_check`, the response has status 502 and `check-failed`. A file without both tokens and their end time gets status 422 and `value-invalid`, and so does a file with `"unified": true`, which is the newer kind.

## Failures

`secret-exists`
: Choose another name, or use [`afakt secret rotate`](afakt-secret-rotate.1.md) to replace the value.

`tool-missing`, `tool-untested`
: Install the version of `claude`, `codex`, or `agy` that the message shows, on the server's machine.

`timeout`, `sign-in-refused`, `tool-failed`
: Run the command again. If the message has an address, look there for a sign-in that the service may still list, and remove it.

`value-invalid`, `value-refused`
: Check that you copied the whole key or token. For a GitHub packages token, check its account and scope, then confirm when it ends.

`check-failed`
: Try again when the service can answer. For a GitHub packages token, the server needs direct access to `api.github.com`.

`secret-store-locked`
: Open the keychain on the desktop of the server's machine.

`secret-store-denied`
: Run the command again, and choose **Always Allow**.

`secret-store-unavailable`
: Check the password service of the server's machine.

`secret-too-large`
: The value doesn't fit in this store, such as a Codex sign-in on Windows. Choose another store in the server's configuration.

`no-terminal`
: The command needs a terminal for its question. Use `--stdin` for a key or a Claude token.

`usage`
: An option is wrong.

## See also

[afakt-secret(1)](afakt-secret.1.md), [afakt-secret-rotate(1)](afakt-secret-rotate.1.md), [afakt-secret-view(1)](afakt-secret-view.1.md)
