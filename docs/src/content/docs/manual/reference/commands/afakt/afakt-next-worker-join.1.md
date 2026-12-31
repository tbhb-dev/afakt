---
type: CLI Reference
title: afakt-next-worker-join(1)
description: Join this computer's worker to a server.
sidebar:
  label: afakt-next worker join
  order: 5.6
tags: [afakt, cli, workloads]
status: draft
generated:
  - role: generated
    harness: claude-code:2.1.346
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-31T06:40:00Z"
x-afakt-paths:
  - internal/modules/workloads/internal/cli/afakt/worker/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-next-worker-join(1)

## Name

afakt-next-worker-join - join this computer's worker to a server

## Synopsis

```text
afakt-next worker join - [--name NAME] [--yes] [--data-dir DIR]
afakt-next worker join --token STRING [--name NAME] [--yes] [--data-dir DIR]
afakt-next worker join --token-file PATH [--name NAME] [--yes] [--data-dir DIR]
```

## Description

A server's operator gets a string that starts with `afakt_wt_`. It says where the server is, how to check it, and has a token that works once. This command gives that string to the worker that runs on your computer, and that worker joins the server. Both talk on the Unix socket `worker.sock` in the worker's folder.

Before anything goes to the worker, you see the server and get a question:

```console
$ echo "$STRING" | afakt-next worker join -
Server:        https://worker-api.example.com:8443
Trust domain:  prod.example.com

This server can then run virtual machines on this computer and use its network.
Join it? [y/N] y
Joined prod.example.com as studio.
```

Whoever runs that server can then start virtual machines on your computer and use its network from there, so join only a server that you know. You answer at the terminal, because standard input can have the string. Only `y` means yes. Any other key means no, and a pasted `y` doesn't count.

An agent, a CI job, and a script without a terminal can't answer, and neither can a run with JSON or plain output. There, the command does nothing unless `--yes` says to join.

While the worker joins, the command waits. Ctrl+C at that point stops the command and not the join. Run the command again to see whether the worker has joined.

A worker has one server. If yours has one already, the command names it, and the worker keeps it. [`afakt-next worker leave`](afakt-next-worker-leave.1.md) makes the worker forget it.

## Arguments

`-`
: Read the string from standard input.

## Options

Give the string in one way only: `-`, `--token`, or `--token-file`.

`--token STRING`
: The string to join with. A program on this computer that lists processes can see it.

`--token-file PATH`
: A file with the string.

`--name NAME`
: A name for the worker, of up to 63 small letters, digits, and hyphens, with a letter first. Without it, the worker gets the computer's name in that form, without `.local`.

`--yes`
: Join without asking.

`--data-dir DIR`
: The absolute folder of the running worker. You can also set `AFAKT_NEXT_STORAGE_ASSETS`, as for the worker itself.

`--json`, `--plain`, `--format FORMAT`
: How afakt writes its errors. `FORMAT` is `human`, `plain`, or `json`. Only `human` can ask, so pass `--yes` with the others.

`--socket PATH`
: The server's socket, which this command doesn't use.

## Exit status

`0`
: The worker has joined, or you asked for help.

`1`
: The worker didn't join, and the error says why. `no-worker` means that no worker runs with that folder. `worker-has-server` means that it has a server. `worker-token-used` means that another worker used the token first, so check the server's list of tokens. `name-in-use`, `worker-token-ended`, `keychain-unavailable`, `server-unavailable`, and `wrong-server` say what they name.

`2`
: You interrupted the command.

## See also

[afakt-next-worker-leave(1)](afakt-next-worker-leave.1.md)
