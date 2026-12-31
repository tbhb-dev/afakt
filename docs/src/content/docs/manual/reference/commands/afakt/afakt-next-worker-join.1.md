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
  - cmd/afakt-worker-next/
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
: The worker didn't join, and the error says why. `no-worker` means that no worker runs with that folder. `worker-has-server` means that it has a server. `worker-token-used` means that another worker used the token first, so check the server's list of tokens. `name-in-use`, `worker-token-ended`, `keychain-unavailable`, `server-unavailable`, and `wrong-server` say what they name. `no-key-store` means that the worker's computer doesn't have a store for the lasting key. Start the worker with `--key-in-file` then.

`2`
: You interrupted the command.

## The worker's program

`afakt-worker-next` is the worker of the new programs. It starts without a server. It opens `worker.sock` in its data folder and waits for this command, and its log says so once. You don't set a server's address anywhere. After a join, and after a [leave](afakt-next-worker-leave.1.md) and another join, it goes on without a restart.

```text
afakt-worker-next --data-dir DIR [--link-socket PATH] [--key-in-file]
```

`--data-dir DIR` or `AFAKT_NEXT_STORAGE_ASSETS`
: The absolute data folder of the worker, which the worker makes private.

`--link-socket PATH` or `AFAKT_NEXT_LINK_SOCKET`
: The server's `link.sock`, which supervisors and proxies use until they have tokens. Leave it out on another computer. Without it, the worker joins and reports, and it isn't ready, with the reason `TakesNoLaunchesYet`. The server doesn't give it a workload.

`--key-in-file` or `AFAKT_NEXT_WORKER_KEY_IN_FILE=true`
: Keep the lasting key that proves the worker in `lasting.key` in the data folder. That's what Linux always does. It's off by default. Without it, a worker on macOS and Windows keeps the key in the keychain, and never looks in another place. A logon over SSH on Windows has no Credential Manager, so start such a worker with it. If the store is missing, the error of a join and of a start mentions this setting. Keep the setting for as long as the worker lives, because it doesn't move a key from one place to the other.

`--vm-image`, `--health-address`, `--log-level`, and `--log-format`
: As their names say.

`/healthz` answers as long as the program runs. `/readyz` fails until the server has taken a report from this program.

When the server removes the worker, it stops its virtual machines and keeps their disks. It forgets its server but keeps its lasting key, and waits for a join with a new token.

## See also

[afakt-next-worker-leave(1)](afakt-next-worker-leave.1.md)
