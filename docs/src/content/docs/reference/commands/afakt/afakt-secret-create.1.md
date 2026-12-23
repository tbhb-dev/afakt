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
    at: "2026-12-23T02:59:07Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-secret-create(1)

This page is a draft. Nobody has built this command yet.

## Name

afakt-secret-create - create a secret by signing in to a service or giving afakt a key

## Synopsis

```text
afakt secret create PROVIDER NAME [--description TEXT] [--expires DATE]
                    [--client-id ID] [--stdin] [--no-browser] [--no-check]
                    [--timeout DURATION] [--dry-run] [--json]
```

## Description

Creates a secret with the name `NAME`. `PROVIDER` is one of the names below. It also becomes the secret's type, and you can't change that later.

A name has 1 to 63 lowercase letters, digits, and dashes, and starts with a letter. You can't rename a secret, because settings refer to it by name.

The provider runs on the server's machine. Your terminal shows its links and questions and never the value. When the value arrives, the server checks it with the service and stores it. For some providers, the check uses a little of your plan or costs less than a cent. If any step fails, the server doesn't store anything, and the name is still free.

## Providers

| Provider | For | How | Options |
| --- | --- | --- | --- |
| `claude-code-oauth-token` | Claude Code with a Claude subscription | Sign-in with a code that you paste | `--no-browser` |
| `codex-login` | Codex with a ChatGPT subscription | Sign-in with a one-time code | `--no-browser` |
| `agy-login` | Antigravity with a Google Account | Sign-in with a code that you paste | `--no-browser` |
| `anthropic-api-key` | The Anthropic API | You paste a key | `--stdin` |
| `openai-api-key` | The OpenAI API | You paste a key | `--stdin` |
| `gemini-api-key` | The Gemini API | You paste a key | `--stdin` |
| `github-app-key` | Private images and repositories on GitHub | You pass the file with the App's private key | `--client-id` and `--stdin`, both required |

The other options work with every provider. The server's machine needs the service's own tool for a sign-in or a check: `claude`, `codex`, or `agy`.

The key of a GitHub App stays in the server. For each image or repository, the server makes a token from it that ends within an hour.

## Options

`--description TEXT`
: A note for people. Don't put a secret in it.

`--expires DATE`
: The day when the value ends, such as `2027-06-30`. afakt warns 30 days, 7 days, and 1 day before. For `claude-code-oauth-token` the default is one year from now.

`--client-id ID`
: The client ID of the GitHub App. Its settings page on GitHub shows it, and it isn't secret.

`--stdin`
: Read the key from standard input without a prompt. One line break at the end doesn't count. For `github-app-key` there's no prompt, because its key has more than one line.

`--no-browser`
: Print the link without opening it.

`--no-check`
: Store the value without a check. Until the first use, the state is `unchecked`.

`--timeout DURATION`
: Give up after this time, such as `5m`. The default is `15m`.

`--dry-run`
: Check the name, the provider, and the store, and stop there.

`--json`
: Write the new secret as JSON on standard output. Links and questions go to standard error.

## Output

One line on standard output. Everything before it, such as the link and the questions, is on standard error.

## JSON output

One object with `schema_version`, which is `v1`, and `secret`, which has the fields of [afakt-secret-view(1)](afakt-secret-view.1.md). It never has the value.

## Exit status

`0`
: The secret exists, and the service accepted it, unless you used `--no-check`.

`1`
: The server didn't create a secret, or an option was wrong.

`2`
: You pressed Ctrl-C. The server ends the sign-in and doesn't store anything.

`4`
: The server needs you to sign in to afakt first.

## Examples

### Codex

```console
$ afakt secret create codex-login codex-primary
Open this link and type the code:

  https://auth.openai.com/codex/device
  Code: EXAMPLE-CODE

Waiting for OpenAI. This stops in 15 minutes. Press Ctrl-C to cancel.
Signed in as robin@example.com (pro).
Created codex-primary (codex-login, version 1).
```

### Claude Code

The code that you paste doesn't appear on the screen:

```console
$ afakt secret create claude-code-oauth-token claude-primary --description "Robin's plan"
Open this link and approve the sign-in:

  https://claude.ai/oauth/authorize?example

Paste the code from the browser:
Checking the token with one short request, which uses a little of the plan.
Created claude-primary (claude-code-oauth-token, version 1).
It expires around 2027-12-23.
```

### API key

`openai-api-key` and `gemini-api-key` work like this too:

```console
$ afakt secret create anthropic-api-key anthropic-ci --expires 2027-06-30
Paste the API key (it stays hidden):
Checking the key with one short request, which costs less than a cent.
Created anthropic-ci (anthropic-api-key, version 1).
It expires on 2027-06-30.
```

Read the key from another program, so that it's never on the screen or in the shell's history:

```sh
op read "op://ci/openai/key" | afakt secret create openai-api-key openai-ci --stdin
```

### Key of a GitHub App

Generate a private key on the settings page of the App, and pass the file that GitHub gives you:

```console
$ afakt secret create github-app-key images-app --client-id EXAMPLE-ID --stdin < images-app.pem
Asking GitHub which App this key belongs to.
Created images-app (github-app-key, version 1) for the App example-images.
Delete the file with the key. If you need another one, GitHub makes it.
```

## Failures

`secret-exists`
: A secret already has this name. Choose another, or use [`afakt secret rotate`](afakt-secret-rotate.1.md) to replace its value.

`provider-tool-missing`, `provider-tool-untested`
: Install the version of `claude`, `codex`, or `agy` that the message shows, on the server's machine.

`provider-timeout`, `sign-in-refused`, `provider-failed`
: Run the command again. If the message has an address, look there for a sign-in that the service may still list, and remove it.

`value-invalid`, `value-refused`
: Check that you copied the whole key, and that it's for this service. The key of a GitHub App has to fit its client ID. If the service itself is down, use `--no-check`.

`secret-store-locked`
: Someone has to open the server's keychain. On a Mac, run `security unlock-keychain` on the server's machine.

`secret-store-denied`
: The system or a person refused afakt access to the keychain. Run the command again, and choose **Always Allow**.

`secret-too-large`
: The value doesn't fit in this store. Choose another store in the server's configuration.

`no-terminal`
: The command needs a terminal for its question. Use `--stdin` for a key.

`usage`
: For `github-app-key`, give both `--client-id` and `--stdin`.

## See also

[afakt-secret(1)](afakt-secret.1.md), [afakt-secret-rotate(1)](afakt-secret-rotate.1.md), [afakt-secret-view(1)](afakt-secret-view.1.md)
