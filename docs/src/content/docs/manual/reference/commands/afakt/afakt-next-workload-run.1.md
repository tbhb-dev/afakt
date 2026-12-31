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
afakt-next --socket PATH workload run --image REF [--vcpus N] [--memory SIZE] [--disk NAME=SIZE]... [--llm-profile PROVIDER:NAME] [--github-token SECRET] [-- COMMAND [ARG...]]
```

## Description

The command creates a workload through the server's Unix socket. It copies the workload's standard output and standard error to its own streams, then reads the exit status from the server. Each terminal shows control characters and changes to text direction as text, while allowing line breaks, tabs, and colors. A file or pipe receives the original bytes. The workload can't read input from this command.

Press Ctrl-C to ask the server to stop the workload. Closing the terminal, `SIGTERM`, or an error reading or writing the output or reading the final status also makes this request once the command has the workload ID. The command gives the stop request up to 10 seconds. If the request fails, the warning gives the ID. Use `afakt-next workload view ID` to check it and `afakt-next workload stop ID` to stop it if it's still running. Both commands need the same socket.

If the reader of standard output or standard error goes away, such as `head` in a pipeline, the next write to it fails. That failure sends the stop request, and `run` returns 125. A workload that writes nothing more to that stream keeps running until its command ends.

If you press Ctrl-C while the server hasn't yet answered the request to create the workload, the command has no ID to stop it with. It says `the server may have created the workload; check afakt-next workload list` and returns 2.

When `SIGKILL` ends the client, the workload keeps running. Check `afakt-next workload list` before repeating a run if you lose the ID. The workload record stays on the server.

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

`--disk NAME=SIZE`
: Set the size of `workspace` or `scratch`, as in `--disk workspace=64GiB`. The disk at `/workspace` is `workspace`. The home folder and `/tmp` are on `scratch`. Give the option once per disk.

  Sizes use `B`, `KiB`, `MiB`, `GiB`, or `TiB` and can have a decimal fraction. Give a size above zero and at most 1 TiB. The size rounds up to a power of two, starting at 2 GiB. The defaults are 32 GiB for `workspace` and 64 GiB for `scratch`.

  The server keeps both sizes with the workload, and each instance of it gets them. You can't change the size of a disk later. `afakt-next workload view ID` shows the sizes. `df` in the workload shows somewhat less than the size, because the file system takes a part.

`--llm-profile PROVIDER:NAME`
: Let the workload use a stored LLM profile, such as `claude-code:primary`.

`--github-token SECRET`
: Give the name of a stored `github-token` secret. Enter only its name on the command line. The workload gets a reference to the credential.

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

This example uses `AFAKT_NEXT_SOCKET` and an image reference stored in `IMAGE`.

```sh
afakt-next workload run --image "$IMAGE" -- sh -c 'echo hello; exit 7'
```

The next example runs an agent from the image with a stored Claude Code profile and GitHub token secret.

```sh
afakt-next workload run --image "$IMAGE" --llm-profile claude-code:primary --github-token work -- agent
```
