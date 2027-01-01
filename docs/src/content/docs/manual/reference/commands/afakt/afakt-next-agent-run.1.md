---
type: CLI Reference
title: afakt-next-agent-run(1)
description: Queue a run of an agent that nobody steers.
sidebar:
  label: afakt-next agent run
  order: 6.17
tags: [afakt, cli, agents]
status: draft
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-31T13:10:32Z"
x-afakt-paths:
  - internal/modules/agents/internal/cli/afakt/agent/run/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-next-agent-run(1)

## Name

afakt-next-agent-run - run an agent that nobody steers

## Synopsis

```text
afakt-next --socket PATH agent run --harness NAME --llm-profile PROVIDER:NAME --image DIGEST -p TEXT
```

## Description

The command queues one launch of a coding agent in a new workload through the server's Unix socket, and prints the ID of the launch. After the command has ended, the agent goes on. Read its result later with [`afakt-next agent result`](afakt-next-agent-result.1.md).

Your prompt goes to the agent unchanged. Its limit is 256 KiB, or 184 KiB for `agy`. It has to be UTF-8 text with more than white space, and without a NUL byte.

Each run starts in an empty folder.

The command never sends the request twice. If nobody knows whether the launch started, it says that the agent may be running, with the ID of the launch if the server gave one. Don't run the command again before you've checked, because a second agent uses the account's limits again. `launch-unconfirmed` is the error with an ID, and [`afakt-next agent result`](afakt-next-agent-result.1.md) reads that launch. `launch-unknown` is the error without one, and `afakt-next workload list` shows the workload of a launch that has one.

## Options

`--harness NAME`
: Required. Run `claude` for Claude Code, `codex` for Codex, or `agy` for Antigravity.

`--llm-profile PROVIDER:NAME`
: Required. The stored LLM profile to use, as one of the harness's provider: `claude-code` for `claude`, `codex` for `codex`, and `agy` for `agy`.

`--image DIGEST`
: Required. Give the digest of the image with the agents, as `sha256:` and 64 hexadecimal digits. A tag doesn't work. The worker needs that image in its cache.

`-p TEXT`, `--prompt TEXT`
: Required. Send this text as the prompt.

`--socket PATH`
: Give the absolute path of the server's Unix socket. You can also set `AFAKT_NEXT_SOCKET`.

`--json`
: Print the ID as JSON, and errors as JSON.

`--format FORMAT`
: Select `human`, `plain`, or `json`.

`--plain`
: Use plain text.

## Exit status

`0`
: The server accepted the launch, or you asked for help.

`1`
: The command failed, for example because the server refused the launch.

`2`
: You interrupted the command.

## Examples

Queue a run, and read it later. This example uses `AFAKT_NEXT_SOCKET` and the image's digest in `DIGEST`:

```sh
afakt-next agent run --harness claude --llm-profile claude-code:primary --image "$DIGEST" \
  -p 'Name three prime numbers.'
```
