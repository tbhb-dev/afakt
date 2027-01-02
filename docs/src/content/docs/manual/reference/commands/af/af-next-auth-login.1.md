---
type: CLI Reference
title: af-next-auth-login(1)
description: Sign in to an afakt server with a one-time string.
sidebar:
  label: af-next auth login
  order: 2.1
tags: [af, cli, credentials]
status: draft
x-afakt-paths:
  - internal/modules/identity/internal/cli/af/auth/login/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-next-auth-login(1)

## Name

af-next-auth-login - sign in to an afakt server

## Synopsis

```text
af-next auth login [- | --token-file PATH] [--yes] [--key-in-file]
```

## Description

Run `afakt-next auth token create` on the server. The string expires in five minutes. At a terminal, run `af-next auth login`, paste the string at the hidden prompt, and press Enter after pasting or Ctrl+D when done.

Check the server address and trust domain at the prompt, then enter `y` to let `af-next` start, read, and stop runs and workloads there. In scripts, pipe the string into `af-next auth login - --yes`.

Before sending the token, `af-next` verifies the server. The saved sign-in changes only after that server confirms the new certificate, which lasts 24 hours. If the connection drops after sending, retry with the same string within five minutes or get a fresh one from `afakt-next auth token create`.

Workloads already have an identity from the host, so sign in from outside the workload.

## Options

`-`
: Read the string from a pipe. At a terminal, run the command without this argument.

`--token-file PATH`
: Read the string from a file. Keep the file private.

`--yes`
: Sign in without a confirmation prompt. Pass this when running from a pipe or file without a terminal, in CI, or with JSON output.

`--key-in-file`
: Store the private key in a file. Set `AFAKT_AF_KEY_IN_FILE=true` to select it in a script. Sign out before changing the store of an existing key.

`--json`
: Write the sign-in result as JSON.

## JSON output

The result is one object. `schema_version` is `v1`.

| Field | What it contains |
| --- | --- |
| `address` | The server address. |
| `trust_domain` | The server's trust domain. |
| `new_key` | Whether `af-next` created a new private key. |

## Exit status

`0`
: Sign-in succeeded or the command showed help.

`1`
: Sign-in didn't complete.

`2`
: You interrupted the command.
