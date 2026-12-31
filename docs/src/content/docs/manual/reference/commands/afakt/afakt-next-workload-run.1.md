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
afakt-next --socket PATH workload run --image REF [--vcpus N] [--memory SIZE] [--llm-profile PROVIDER:NAME] [--github-token SECRET] [-i] [--rm] [-- COMMAND [ARG...]]
```

## Description

The command creates a workload through the server's Unix socket. It copies the workload's standard output and standard error to its own streams, then reads the exit status from the server. Each terminal shows control characters and changes to text direction as text, while allowing line breaks, tabs, and colors. A file or pipe receives the original bytes.

Without `-i`, the workload's command doesn't get any input. With `-i`, `run` reads its own standard input to the end and stores it on the server before it creates the workload. The input is complete before the command starts, and the command gets the whole input, then its end. It can't answer a question later, and `run` has no option for a terminal. In a terminal, press Ctrl-D on an empty line to end the input. The input has at most 8 MiB. The server keeps it until the workload has ended, and at least 24 hours after the upload. A workload whose command has exited hasn't ended, so its input stays on the server until the workload is [deleted](afakt-next-workload-delete.1.md). The worker's computer keeps a copy, readable only by the worker's account, until the virtual machine is gone.

If a worker refuses the workload for a reason that no worker can get past, such as an image whose `USER` is neither 1000 nor root, `run` prints that reason and returns 125.

Press Ctrl-C to ask the server to stop the workload. Closing the terminal, `SIGTERM`, or an error reading or writing the output or reading the final status also makes this request once the command has the workload ID. The command gives the stop request up to 10 seconds. If the request fails, the warning gives the ID. Use `afakt-next workload view ID` to check it and `afakt-next workload stop ID` to stop it if it's still running. Both commands need the same socket.

If the reader of standard output or standard error goes away, such as `head` in a pipeline, the next write to it fails. That failure sends the stop request, and `run` returns 125. A workload that writes nothing more to that stream keeps running until its command ends.

If you press Ctrl-C while the server hasn't yet answered the request to create the workload, the command has no ID to stop it with. It says `the server may have created the workload; check afakt-next workload list` and returns 2.

When `SIGKILL` ends the client, the command keeps running. That holds until [tbhb-dev/afakt#3244](https://github.com/tbhb-dev/afakt/pull/3244) is merged. With `--rm`, the server deletes the workload after the command ends. Check `afakt-next workload list` before repeating a run if you lose the ID. Without `--rm`, a workload that has ended keeps its files until you [delete](afakt-next-workload-delete.1.md) it.

With `--rm`, the server deletes the workload after it ends. That includes a failed start and a stop by someone else. The server stores this wish when it creates the workload. The deletion also happens after `run` has exited, after a restart of the server or the worker, and once a worker that was off comes back. `run` waits until the files go and returns the command's exit status. After 15 seconds, it warns that the removal goes on. When the worker can't remove a file, `run` warns with the file's path and the `delete` command that tries again, and keeps the command's exit status.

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

`--rm`
: Delete the workload once it has ended.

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
: The client stopped after an interrupt.

`125`
: afakt failed, for example because the server refused to start the workload or the client lost its connection to the output.

## Examples

Give a command a file as its input:

```sh
afakt-next workload run --image "$IMAGE" -i -- sha256sum <prompt.txt
```

This example uses `AFAKT_NEXT_SOCKET` and an image reference stored in `IMAGE`.

```sh
afakt-next workload run --rm --image "$IMAGE" -- sh -c 'echo hello; exit 7'
```

The next example runs an agent from the image with a stored Claude Code profile and GitHub token secret.

```sh
afakt-next workload run --image "$IMAGE" --llm-profile claude-code:primary --github-token work -- agent
```
