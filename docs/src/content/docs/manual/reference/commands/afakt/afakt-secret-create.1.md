---
type: CLI Reference
title: afakt-secret-create(1)
sidebar:
  label: afakt secret create
  order: 7.1
description: Create a secret from a sign-in, a token, or a key that you already have.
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

afakt-secret-create - create a secret from a sign-in, a token, or a key

## Synopsis

```text
afakt secret create TYPE NAME [--description TEXT] [--expires DATE]
                    [--stdin] [--skip-check] [--dry-run] [--json]
```

## Description

Creates a secret of the type `TYPE` with the name `NAME`. You can't change either later. A name has 1 to 63 lowercase letters, digits, and dashes, and starts with a letter.

First, sign in with the service's own tool, or create a key there. Then paste the value at the hidden prompt of this command. It's never on the screen. The service has to accept a key or a Claude token before the server stores it. If any step fails, the server doesn't store anything, and the name is still free.

## Types

| Type | For | How |
| --- | --- | --- |
| `claude-code-oauth-token` | Claude Code with a Claude subscription | You paste the token that `claude setup-token` prints |
| `codex-login` | Codex with a ChatGPT sign-in | Send the saved `auth.json` through the [server's Unix socket](#store-a-codex-sign-in-through-the-server) |
| `agy-login` | Antigravity with a Google Account | Send `agy`'s file through the [server's Unix socket](#store-an-agy-sign-in-through-the-server), or sign in with [`afakt llm profile create`](afakt-llm-profile-create.1.md#sign-in-to-agy) |
| `anthropic-api-key`, `openai-api-key`, `gemini-api-key` | The vendor's API | You paste a key |
| `github-packages-token` | Private images on GitHub | You paste a classic token with only `read:packages` |
| `github-webhook-secret` | Checking GitHub's webhooks | Send it through the [server's Unix socket](#store-a-github-webhook-secret-through-the-server) |
| `ssh-key` | Nothing yet. Later, signing an agent's commits | Send the key's file through the [server's Unix socket](#store-an-ssh-key-through-the-server) |
| `github-app` | Nothing yet. Later, pushing as a GitHub App | Send the App's ID and key through the [server's Unix socket](#store-the-key-of-a-github-app-through-the-server) |

The server uses `claude` to check a Claude token and checks an imported Codex sign-in locally.

**For a server without a browser,** run `claude setup-token` on your own computer. Then run this command on the server over SSH, and paste the token.

## Options

`--description TEXT`
: A note for people. Don't put a secret in it.

`--expires DATE`
: The day when the value ends, such as `2027-06-30`. afakt warns 30 days, 7 days, and 1 day before. For `claude-code-oauth-token` the default is one year from now. If you made the token earlier, give the day when it ends.

`--stdin`
: Read the key or token from standard input without a prompt. One line break at the end doesn't count.

`--skip-check`
: Store a key or a Claude token in the `unchecked` state. The server requires a check for `codex-login`, `github-packages-token`, and `ssh-key`, including on a dry run.

`--dry-run`
: Check the name, the type, and the store, and stop there.

`--json`
: Write the new secret as JSON, in the form of [afakt-secret-view(1)](afakt-secret-view.1.md#json-output).

Only the result goes to standard output. Prompts go to standard error.

## Exit status

`0`
: The secret exists.

[afakt-secret(1)](afakt-secret.1.md#exit-status) explains the others.

## Examples

```console
$ afakt secret create anthropic-api-key anthropic-ci --expires 2027-06-30
Paste the API key (it stays hidden), then press Ctrl+D:
Checking the key with one short request, which costs about 0.1 cents.
Created anthropic-ci (anthropic-api-key, version 1).
It expires on 2027-06-30.
```

Store a Claude token on a server without a browser. Run `claude setup-token` on your own computer first:

```console
$ ssh -t build.example.com afakt secret create claude-code-oauth-token claude-primary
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

Give afakt a sign-in of its own. Don't send a copy of your everyday `~/.codex/auth.json`, because both copies would share one refresh token. The server's renewal could then end your own sign-in, and yours could end the server's.

Sign in to ChatGPT with `codex login` in a new folder, with `cli_auth_credentials_store = "file"` in its `config.toml` so that Codex writes `auth.json`. Send the whole file to the server as the string `auth` of `data`. Keep it out of shell history and terminal output. `iconv` stops at a file that isn't UTF-8, which `jq` would change without a word.

```sh
folder=$(mktemp -d)
echo 'cli_auth_credentials_store = "file"' >"$folder/config.toml"
CODEX_HOME=$folder codex login
iconv -f UTF-8 -t UTF-8 "$folder/auth.json" >/dev/null &&
  jq -Rs '{name: "chat", type: "codex-login", data: {auth: .}}' "$folder/auth.json" |
  curl --unix-socket "$socket" --json @- http://localhost/api/v1/secrets
afakt llm profile create codex primary --secret chat
```

Set `socket` to the server's Unix socket. Its default on macOS is under [Files in afakt-server-start(1)](afakt-server-start.1.md#files).

Once the server has saved the secret, delete the folder. Don't run `codex logout` in it first, because that ends the sign-in that the server has now.

```sh
rm -r "$folder"
```

The server checks the file, and takes it also when its access token has ended. It [renews the sign-in](afakt-llm-profile-create.1.md#renewal) with the `codex` on the server's computer, so you don't sign in again while that works.

### Store a GitHub packages token through the server

Sign in as `tbhb-agent` at [GitHub's token settings](https://github.com/settings/tokens) and create a classic personal access token with only `read:packages`. Choose 90 days. The server accepts an end date up to 366 days away.

With `afakt server start` running on a Mac with its built-in database on disk, run this command in Bash, paste the token, and press Return.

```bash
(
  IFS= read -rs token
  printf '%s' "$token" |
    jq -Rs '{name: "images", type: "github-packages-token", data: {token: .}}' |
    curl -q --unix-socket "$HOME/Library/Application Support/dev.afakt/run/server.sock" \
      --json @- http://localhost/api/v1/secrets
)
```

Bash hides your input. afakt contacts GitHub without a proxy to check the token at creation time, and GitHub lets the owner change its scopes later.

### Store a GitHub webhook secret through the server

The secret has 32 to 1,024 characters, without space or a line break at either end. Make one in a password manager, and give [GitHub's webhook](https://docs.github.com/en/webhooks/using-webhooks/validating-webhook-deliveries) the same one.

With `afakt server start` running on a Mac with its built-in database on disk, run this command in Bash, paste the secret, and press Return. Bash hides your input.

```bash
(
  IFS= read -rs secret
  printf '%s' "$secret" |
    jq -Rs '{name: "hooks", type: "github-webhook-secret", data: {secret: .}}' |
    curl -q --unix-socket "$HOME/Library/Application Support/dev.afakt/run/server.sock" \
      --json @- http://localhost/api/v1/secrets
)
```

To take the secret from a file that only you can read, replace the first two commands in the parentheses with `tr -d '\n' <FILE |`. Don't type the secret into a command line, because the shell keeps a history.

The server uses the newest such secret at once. To replace one, store another under a new name, and change the secret on GitHub. Webhooks get status 401 until both sides match.

### Store an agy sign-in through the server

A script can save a sign-in too. It gives `agy login --no-browser` a home folder of its own for afakt, and sets `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1`. `agy` then writes the file `antigravity-oauth-token-unified`. After the browser step, `agy` can ask for the number of a plan. Send the file to the server as the string `signIn` of `data`, with `skipCheck` set to `true`:

```sh
file=$agy_home/.gemini/antigravity-cli/antigravity-oauth-token-unified
iconv -f UTF-8 -t UTF-8 "$file" >/dev/null &&
  jq -Rs '{name: "agy-primary", type: "agy-login", data: {signIn: .}, skipCheck: true}' "$file" |
  curl --unix-socket "$socket" --json @- http://localhost/api/v1/secrets
afakt llm profile create agy primary --secret agy-primary
```

Set `socket` to the server's Unix socket, whose default on macOS is under [Files in afakt-server-start(1)](afakt-server-start.1.md#files). The server keeps the file unchanged, apart from space at both ends, and it doesn't need `agy` for this.

The server can't check an `agy` sign-in yet, so the secret has the state `unchecked`. Without `skipCheck`, the response has status 502 and `check-failed`. A file without both tokens, their end time, and `"unified": true` gets status 422 and `value-invalid`. Sign in again as above, and send the whole file.

### Store an SSH key through the server

Make a key of its own for afakt, without a passphrase, because nobody is there to type one. The server takes an Ed25519, ECDSA, or RSA key in OpenSSH's format, and an RSA key needs at least 2,048 bits.

```sh
folder=$(mktemp -d)
ssh-keygen -t ed25519 -N '' -C afakt-signing -f "$folder/signing"
jq -Rs '{name: "signing", type: "ssh-key", data: {privateKey: .}}' "$folder/signing" |
  curl --unix-socket "$socket" --json @- http://localhost/api/v1/secrets
```

Set `socket` to the server's Unix socket, whose default on macOS is under [Files in afakt-server-start(1)](afakt-server-start.1.md#files). The response shows the state `ready`. Look for it before you go on, because `curl` also ends without an error if the server refuses the key.

Then [add the public key to your GitHub account](https://docs.github.com/en/authentication/connecting-to-github-with-ssh/adding-a-new-ssh-key-to-your-github-account) as a **signing key**. It's the file `signing.pub` in that folder, and afakt doesn't show it yet. After that, delete the folder.

```sh
cat "$folder/signing.pub"
rm -r "$folder"
```

### Store the key of a GitHub App through the server

At GitHub, open the settings of your App, note its App ID, and generate a private key. GitHub downloads it as a `.pem` file. Put the file's path and the ID into this command.

```sh
jq -Rs '{name: "app", type: "github-app", data: {appID: 123456, privateKey: .}, skipCheck: true}' \
  "$HOME/Downloads/my-app.private-key.pem" |
  curl --unix-socket "$socket" --json @- http://localhost/api/v1/secrets
```

The server can't ask GitHub about the key yet, so the secret has the state `unchecked`. Without `skipCheck`, the response has status 502 and `check-failed`. Once the response shows that state, delete the file.

## Failures

`secret-exists`
: Choose another name, or use [`afakt secret rotate`](afakt-secret-rotate.1.md) to replace the value.

`tool-missing`, `tool-untested`
: Install the version of `claude`, `codex`, or `agy` that the message shows, on the server's machine.

`timeout`, `tool-failed`
: Run the command again.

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
: The command needs a terminal for its prompt. Use `--stdin` for a key or a Claude token.

`usage`
: An option is wrong.

## See also

[afakt-secret(1)](afakt-secret.1.md), [afakt-secret-rotate(1)](afakt-secret-rotate.1.md), [afakt-secret-view(1)](afakt-secret-view.1.md)
