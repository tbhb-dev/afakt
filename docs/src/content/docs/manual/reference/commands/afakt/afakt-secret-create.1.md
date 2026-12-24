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
                    [--client-id ID] [--stdin] [--no-browser] [--no-check]
                    [--timeout DURATION] [--dry-run] [--json]
```

## Description

Creates a secret of the type `TYPE` with the name `NAME`. You can't change either later. A name has 1 to 63 lowercase letters, digits, and dashes, and starts with a letter.

Your terminal shows links and questions, and never shows the value. The service has to accept a key or a Claude token before the server stores it. If any step fails, the server doesn't store anything, and the name is still free.

## Types

| Type | For | How |
| --- | --- | --- |
| `claude-code-oauth-token` | Claude Code with a Claude subscription | Sign-in in the browser of the server's machine, or a token that you paste |
| `codex-login` | Codex with a ChatGPT subscription | Sign-in with a one-time code |
| `agy-login` | Antigravity with a Google Account | Sign-in with a code that you paste, and a plan that you pick |
| `anthropic-api-key`, `openai-api-key`, `gemini-api-key` | The vendor's API | You paste a key |
| `github-app-key` (proposed) | Private images on GitHub | You pass the file with the App's private key, with `--client-id` and `--stdin` |

The server's machine needs the service's own tool for a sign-in or a check: `claude`, `codex`, or `agy`. For `codex-login`, first allow device codes in the security settings of ChatGPT.

**On a server without a browser,** run `claude setup-token` on your own computer, and paste the token that it prints. You get that prompt over SSH, on a machine without a desktop, or with `--no-browser`.

## Options

`--description TEXT`
: A note for people. Don't put a secret in it.

`--expires DATE`
: The day when the value ends, such as `2027-06-30`. afakt warns 30 days, 7 days, and 1 day before. For `claude-code-oauth-token` the default is one year from now. If you made the token earlier, give the day when it ends.

`--client-id ID`
: The client ID of the GitHub App, from its settings page. It isn't secret.

`--stdin`
: Read the key or the Claude token from standard input without a prompt. One line break at the end doesn't count.

`--no-browser`
: Print the link without opening it. For `claude-code-oauth-token`, ask for a token.

`--no-check`
: Store a key or a Claude token without a check. Until the first use, the state is `unchecked`.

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

Generate a private key on the settings page of a GitHub App, pass the file, and delete it afterward (proposed):

```sh
afakt secret create github-app-key images-app --client-id EXAMPLE-ID --stdin < images-app.pem
```

## Failures

`secret-exists`
: Choose another name, or use [`afakt secret rotate`](afakt-secret-rotate.1.md) to replace the value.

`tool-missing`, `tool-untested`
: Install the version of `claude`, `codex`, or `agy` that the message shows, on the server's machine.

`timeout`, `sign-in-refused`, `tool-failed`
: Run the command again. If the message has an address, look there for a sign-in that the service may still list, and remove it.

`value-invalid`, `value-refused`
: Check that you copied the whole key, and that it's for this service. The key of a GitHub App has to fit its client ID.

`check-failed`
: The service didn't answer. Try later, or use `--no-check`.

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
: An option is wrong. `github-app-key` needs both `--client-id` and `--stdin`.

## See also

[afakt-secret(1)](afakt-secret.1.md), [afakt-secret-rotate(1)](afakt-secret-rotate.1.md), [afakt-secret-view(1)](afakt-secret-view.1.md)
