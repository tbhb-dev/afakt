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
afakt-next --socket PATH workload run [--image REF] [--vcpus N] [--memory SIZE] [--llm-profile NAME] [--github-token SECRET] [--allow-private ADDRESS:PORT]... [-i] [-- COMMAND [ARG...]]
```

## Description

The command creates a workload through the server's Unix socket. It copies the workload's standard output and standard error to its own streams, then reads the exit status from the server. Each terminal shows control characters and changes to text direction as text, while allowing line breaks, tabs, and colors. A file or pipe receives the original bytes.

Without `-i`, the workload's command doesn't get any input. With `-i`, `run` reads its own standard input to the end and stores it on the server before it creates the workload. The input is complete before the command starts, and the command gets the whole input, then its end. It can't answer a question later, and `run` has no option for a terminal. In a terminal, press Ctrl-D on an empty line to end the input. The input has at most 8 MiB. The server keeps it until the workload has ended, and at least 24 hours after the upload. A workload whose command has exited hasn't ended, and `afakt-next` can't end one yet, so for now the input stays on the server. The worker's computer keeps a copy, readable only by the worker's account, until the virtual machine is gone.

If a worker refuses the workload for a reason that no worker can get past, such as an image whose `USER` is neither 1000 nor root, `run` prints that reason and returns 125.

Press Ctrl-C to ask the server to stop the workload. Closing the terminal, `SIGTERM`, or an error reading or writing the output or reading the final status also makes this request once the command has the workload ID. The command gives the stop request up to 10 seconds. If the request fails, the warning gives the ID. Use `afakt-next workload view ID` to check it and `afakt-next workload stop ID` to stop it if it's still running. Both commands need the same socket.

`afakt-next workload create` takes the same options as `run`, prints the workload's ID, and doesn't wait.

The server keeps the image as you wrote it, and writes the default into the workload if you left it out. For an image with a tag, it asks the registry once for the tag's digest, without a sign-in, and keeps the digest. Each instance of the workload uses that digest, even if the tag has moved since. `afakt-next workload view ID` shows both. The server doesn't record a workload if the registry doesn't have the tag, doesn't show it without a sign-in, or doesn't answer. For an image by digest, the server skips this step.

If the reader of standard output or standard error goes away, such as `head` in a pipeline, the next write to it fails. That failure sends the stop request, and `run` returns 125. A workload that writes nothing more to that stream keeps running until its command ends.

If you press Ctrl-C while the server hasn't yet answered the request to create the workload, the command has no ID to stop it with. It says `the server may have created the workload; check afakt-next workload list` and returns 2.

When `SIGKILL` ends the client, the workload keeps running. Check `afakt-next workload list` before repeating a run if you lose the ID. The workload record stays on the server.

## Arguments

`COMMAND`, `ARG`
: Put `--` before the command and its arguments. afakt sends those words as the main container's command. Leave them out to let the image supply its command.

## Options

`--image REF`
: The image of the main container, as Docker names it, such as `debian:stable`, or with an `@sha256:` digest. `alpine` and `base-alpine` mean afakt's published Alpine base image, and `ubuntu` and `base-ubuntu` its Ubuntu one. Without the option, it's `ghcr.io/tbhb-dev/afakt-base-alpine:latest`. A tag of afakt's private image doesn't resolve, so give that image with its digest.

`--vcpus N`
: Give the workload 1 to 1,024 virtual CPUs. The default is 4.

`--memory SIZE`
: Set the workload's memory. Give a positive whole number with a `B`, `KiB`, `MiB`, `GiB`, or `TiB` suffix. The default is `6GiB`.

`--llm-profile NAME`
: Let the workload use a stored LLM profile. A bare `NAME` means `claude-code:NAME`. For another provider, give `PROVIDER:NAME`, such as `codex:primary` or `agy:primary`. The command checks the profile first. For a profile that the server doesn't have or can't use, the message says why and what to run, and the command doesn't create a workload.

`--github-token SECRET`
: Give the name of a stored `github-token` secret. Enter only its name on the command line. The workload gets a reference to the credential.

`-i`, `--interactive`
: Read standard input to its end, and give it to the command as its whole input.

`--allow-private ADDRESS:PORT`
: Let the workload open TCP connections to one private IPv4 address (RFC 1918) and port in the worker's network. Repeat the option for each one. Each instance of the workload gets them. Other ports and private addresses stay refused, and so do the host's own addresses.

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

These examples use `AFAKT_NEXT_SOCKET`. The first runs in the default image.

```sh
afakt-next workload run -- sh -c 'echo hello; exit 7'
```

The next one runs Claude Code with the stored profile `claude-code:work`.

```sh
afakt-next workload run --llm-profile work -- claude -p "Say hello."
```

The last one uses an image with a tag, and opens a connection to a database in your network.

```sh
afakt-next workload run --image debian:stable --allow-private 10.0.0.5:5432 -- bash -c 'echo > /dev/tcp/10.0.0.5/5432'
```
