---
type: CLI Reference
title: afakt-secret-decrypt(1)
sidebar:
  label: afakt secret decrypt
  order: 7.6
description: Show the value of a secret to a person.
tags: [afakt, cli, secrets]
status: draft
updated: "2026-12-23"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-23T02:22:08Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-secret-decrypt(1)

This page is a draft. Nobody has built this command yet.

## Name

afakt-secret-decrypt - show the value of a secret to a person

## Synopsis

```text
afakt secret decrypt NAME [--output FILE | --output -]
```

## Description

Shows the value of one secret. This is the only command that does. Use it to move a secret to another program, or to compare it with the service's own page. afakt itself never needs it.

Each time, it needs two things from you, and no option skips them:

1. You type the name of the secret.
2. You prove that you're there. On a Mac, use Touch ID or your password, and on Windows, use Windows Hello. On a Linux desktop, type your password. For a server on another machine or without a desktop, confirm with a passkey in the web UI. That works only once the server requires a sign-in to afakt.

In a terminal, the value appears on a separate screen until you press a key, and the terminal's history doesn't keep it. A program that records the terminal still does.

The server records each call in its audit log before it sends the value, and it records refused calls too.

The command is for people. It refuses to run for an agent, and an administrator can turn it off with `secrets.decrypt = false` in the server's configuration. It never shows a secret of the type `ssh-signing-key`.

**Be careful with `codex-login` and `agy-login`.** These sign-ins change each time a program refreshes them. If you use the copy elsewhere, afakt's own sign-in can stop working.

## Options

`--output FILE`
: Write the value to a new file that only you can read. The command never overwrites a file.

`--output -`
: Write the value to standard output, even if that's a pipe. Without this option, the command refuses to write to anything except a terminal.

## Output

The exact value, with one line break at the end in a terminal and without one in a file or a pipe. There's no JSON output.

## Exit status

`0`
: The command showed or wrote the value.

`1`
: The command didn't show the value, or an option was wrong.

`2`
: You pressed Ctrl-C.

`4`
: The server needs you to sign in to afakt first.

## Examples

```console
$ afakt secret decrypt anthropic-ci
This shows the value of anthropic-ci (anthropic-api-key) on your screen.
Anyone who gets it can use your Anthropic account. The server records this call.
Type the name of the secret to go on: anthropic-ci
Confirm with Touch ID on this Mac.
```

A separate screen follows, with the value in the place of `(the value)`:

```text
anthropic-ci, version 2

(the value)

Press any key to clear the screen.
```

Pass the value to another program without showing it:

```sh
afakt secret decrypt anthropic-ci --output - | wl-copy
```

For a server without a desktop, the command prints a link:

```console
$ afakt secret decrypt openai-ci --output openai.key
This writes the value of openai-ci (openai-api-key) to openai.key.
Anyone who gets it can use your OpenAI account. The server records this call.
Type the name of the secret to go on: openai-ci
Open this link and confirm with your passkey:

  https://afakt.example.com/confirm/example

Wrote openai.key. Only you can read it.
```

## Failures

`presence-refused`
: You cancelled the confirmation, or it took more than 60 seconds. Run the command again.

`presence-unavailable`
: The server has no way to confirm that you're there. Set up a passkey in the web UI.

`not-allowed`
: The administrator turned this command off, the type doesn't allow it, or the call came from an agent.

`no-terminal`
: The command needs a terminal for its question, or the output isn't a terminal. For a pipe, add `--output -`.

`secret-missing`
: The store has no value for this secret. Run [`afakt secret rotate`](afakt-secret-rotate.1.md).

`audit-unavailable`
: The server can't record the call and doesn't show the value. Check the server's database.

## See also

[afakt-secret(1)](afakt-secret.1.md), [afakt-secret-view(1)](afakt-secret-view.1.md), [afakt-secret-rotate(1)](afakt-secret-rotate.1.md)
