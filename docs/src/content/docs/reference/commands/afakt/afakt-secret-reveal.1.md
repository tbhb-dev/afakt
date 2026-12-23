---
type: CLI Reference
title: afakt-secret-reveal(1)
sidebar:
  label: afakt secret reveal
  order: 7.6
description: Show the value of a secret to a person.
tags: [afakt, cli, secrets]
status: draft
updated: "2026-12-23"
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-23T04:10:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-secret-reveal(1)

This page is a draft of a command that nobody has built. Its name and options can still change (proposed). The other candidate for the name was `decrypt`.

## Name

afakt-secret-reveal - show the value of a secret to a person

## Synopsis

```text
afakt secret reveal NAME [--output FILE | --output -]
```

## Description

Shows the value of one secret, so that you can move it to another program or compare it with the service's own page.

Each time, you type the name of the secret, and then prove that you're there. On a Mac, use Touch ID or your password. On a Linux desktop, type your password. No option skips this. It doesn't work on Windows yet, over SSH, or on a server without a desktop.

In a terminal, the value appears on a separate screen until you press a key, and the terminal's history doesn't keep it. A program that records the terminal still does. The server's audit log has an entry for each call, also for a refused one.

The command refuses to run for an agent. It never shows a `github-app-key` (proposed), because GitHub can make another one.

**Be careful with `codex-login` and `agy-login`.** If you use the copy elsewhere, afakt's own sign-in can stop working.

## Options

`--output FILE`
: Write the value to a new file that only you can read. The command never overwrites a file.

`--output -`
: Write the value to standard output, even if that's a pipe. Without this option, the command refuses to write to anything except a terminal.

A file or a pipe gets the exact value, without a line break at the end. There's no JSON output.

## Exit status

`0`
: The command showed or wrote the value.

[afakt-secret(1)](afakt-secret.1.md#exit-status) explains the others.

## Examples

```console
$ afakt secret reveal anthropic-ci
This shows the value of anthropic-ci (anthropic-api-key) on your screen.
Anyone who gets it can use your Anthropic account. The server records this call.
Type the name of the secret to go on: anthropic-ci
Confirm with Touch ID on this Mac.
```

Pass the value to another program without showing it:

```sh
afakt secret reveal anthropic-ci --output - | wl-copy
```

## Failures

`presence-refused`
: You cancelled the confirmation, or it took more than 60 seconds. Run the command again.

`presence-unavailable`
: The server can't confirm that you're there. Run the command on the desktop of its machine.

`not-allowed`
: The type doesn't allow it, or the call came from an agent.

`no-terminal`
: The command needs a terminal for its question, or the output isn't a terminal. For a pipe, add `--output -`.

`secret-missing`
: The store has no value for this secret. Run [`afakt secret rotate`](afakt-secret-rotate.1.md).

## See also

[afakt-secret(1)](afakt-secret.1.md), [afakt-secret-view(1)](afakt-secret-view.1.md), [afakt-secret-rotate(1)](afakt-secret-rotate.1.md)
