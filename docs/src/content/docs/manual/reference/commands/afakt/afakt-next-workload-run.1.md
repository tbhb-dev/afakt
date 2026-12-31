---
type: CLI Reference
title: afakt-next-workload-run(1)
description: Run a command in a new workload through the server and return its exit status.
sidebar:
  label: afakt-next workload run
  order: 6.16
tags: [afakt, cli, workloads]
status: draft
generated:
  - role: generated
    harness: codex
    model: openai:gpt-6
    at: "2026-12-31T01:28:37Z"
x-afakt-paths:
  - internal/modules/workloads/internal/cli/afakt/workload/run/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-next-workload-run(1)

## Name

afakt-next-workload-run - run a command in a new workload through the server

## Synopsis

```text
afakt-next --socket PATH workload run --image REF [--vcpus N] [--memory SIZE] [--llm-profile PROVIDER:NAME] [--github-token SECRET] [-i] [-- COMMAND [ARG...]]
```

## Description

The command creates a workload through the server's Unix socket. It copies the workload's standard output and standard error to its own streams, then reads the exit status from the server. Each terminal shows control characters and changes to text direction as text, while allowing line breaks, tabs, and colors. A file or pipe receives the original bytes.

Without `-i`, the workload's command doesn't get any input. With `-i`, `run` reads its own standard input to the end and stores it on the server before it creates the workload. The input is complete before the command starts, and the command gets the whole input, then its end. It can't answer a question later, and `run` has no option for a terminal. In a terminal, press Ctrl-D on an empty line to end the input. The input has at most 8 MiB. The server keeps it until the workload has ended, and at least 24 hours after the upload. A workload whose command has exited hasn't ended, and `afakt-next` can't end one yet, so for now the input stays on the server. The worker's computer keeps a copy, readable only by the worker's account, until the virtual machine is gone.

If a worker refuses the workload for a reason that no worker can get past, such as an image whose `USER` is neither 1000 nor root, `run` prints that reason and returns 125.

Press Ctrl-C once, and the command gets `INT`. Send `run` a `SIGTERM`, and the command gets `TERM`. If it still runs 10 seconds later, `KILL` follows. Meanwhile, `run` goes on printing the output, and it returns the command's status, so a command that handles the signal can clean up and exit with its own status. The first process in a container ignores a signal that it doesn't handle. A `sleep`, for one, ends only at the `KILL`, with status 137.

With a second Ctrl-C or `SIGTERM`, there's no 10-second wait. `run` asks the server to end the command at once, and returns 2 after at most 2 seconds. It says `stopped waiting, so workload ID stops its command`. If the server didn't take that stop, the message is `workload ID may still be running`.

Both signals work while nobody reads the output. Before the command has started, a signal stops the workload, and `run` returns 2. The workload and its files stay. With `-i`, `run` returns 2 at once for a signal while it still reads or stores the input, and there's no workload.

If you press Ctrl-C while the server hasn't yet answered the request to create the workload, `run` waits for that answer, which gives it the ID to stop. A second Ctrl-C doesn't wait. It says `the server may have created the workload; check afakt-next workload list` and returns 2. `run` says the same, after one Ctrl-C, if the answer never comes.

While it waits, `run` tells the server every 5 seconds that it's still there. When the server has heard nothing from it for 30 seconds, it stops the workload with `TERM`, and `KILL` 10 seconds later. That ends a command whose `run` you closed with its terminal, or killed with `SIGKILL`. The server counts the 30 seconds only while it has a connection to the worker, and starts anew after a restart of the server and after your computer slept. This never happens to a workload from `create`.

If a request for the output or the state doesn't get a reply, for example after your computer slept, `run` sends it again, and the output goes on from where it stopped. It gives up after about 30 seconds without a reply, or after about 2 minutes if the network doesn't even refuse the connection. `run` then ends without a stop of its own. It prints a warning with the workload's ID and returns 125. The server stops the command once it has heard nothing from `run` for 30 seconds.

If the reader of standard output or standard error goes away, such as `head` in a pipeline, the next write to it fails. `run` then asks the server to stop the workload, and returns 125. A workload that writes nothing more to that stream keeps running until its command ends. If the request fails, the warning gives the ID. Use `afakt-next workload view ID` to check it and `afakt-next workload stop ID` to stop it if it's still running. Both commands need the same socket.

On Windows, a closing console arrives as `SIGTERM`, and `run` counts it as a closed terminal.

## Arguments

`COMMAND`, `ARG`
: Put `--` before the command and its arguments. afakt sends those words as the main container's command. Leave them out to let the image supply its command.

## Options

`--image REF`
: Required. Give an image reference with an `@sha256:` digest of 64 lowercase hexadecimal digits.

`--vcpus N`
: Give the workload 1 to 1,024 virtual CPUs. The default is 4.

`--memory SIZE`
: Set the workload's memory. Give a positive whole number with a `B`, `KiB`, `MiB`, `GiB`, or `TiB` suffix. The default is `6GiB`.

`--llm-profile PROVIDER:NAME`
: Let the workload use a stored LLM profile, such as `claude-code:primary`.

`--github-token SECRET`
: Give the name of a stored `github-token` secret. Enter only its name on the command line. The workload gets a reference to the credential. Its main container gets `GH_TOKEN`, set to a made-up placeholder that isn't the token, so that `gh` starts. The server refuses the workload if the project has no `github-token` secret with that name.

`-i`, `--interactive`
: Read standard input to its end, and give it to the command as its whole input.

`--socket PATH`
: Give the absolute path of the server's Unix socket. You can also set `AFAKT_NEXT_SOCKET`.

`--json`
: Use JSON for afakt errors. The workload's standard output and standard error keep their stream format.

`--format FORMAT`
: Select `human`, `plain`, or `json` for afakt errors.

`--plain`
: Use plain text for afakt errors.

## Exit status

When the server reports a command exit status, `run` returns it. The command can itself return 2 or 125.

`0`
: The command succeeded or you asked for help.

`2`
: A second interrupt ended the wait, the terminal closed, or an interrupt came before the command started, including while `run` read its input.

`125`
: afakt failed, for example because the server refused to start the workload or the client lost its connection to the output.

## Examples

Give a command a file as its input:

```sh
afakt-next workload run --image "$IMAGE" -i -- sha256sum <prompt.txt
```

This example uses `AFAKT_NEXT_SOCKET` and an image reference stored in `IMAGE`.

```sh
afakt-next workload run --image "$IMAGE" -- sh -c 'echo hello; exit 7'
```

The next example runs an agent from the image with a stored Claude Code profile and GitHub token secret.

```sh
afakt-next workload run --image "$IMAGE" --llm-profile claude-code:primary --github-token work -- agent
```
