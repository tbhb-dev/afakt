---
type: CLI Reference
title: afakt-next-agent-exec(1)
description: Queue a run of an agent that nobody steers, and wait for its result if asked.
sidebar:
  label: afakt-next agent exec
  order: 6.17
tags: [afakt, cli, agents]
status: draft
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-31T13:10:32Z"
x-afakt-paths:
  - internal/modules/agents/internal/cli/afakt/agent/exec/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# afakt-next-agent-exec(1)

## Name

afakt-next-agent-exec - run an agent that nobody steers

## Synopsis

```text
afakt-next --socket PATH agent exec --harness NAME --llm-profile PROVIDER:NAME --image DIGEST (-p TEXT | -f FILE) [--model NAME] [--effort LEVEL] [--timeout TIME] [--repo REPO [--ref REF]] [--wait]
```

## Description

The command queues one launch of a coding agent in a new workload through the server's Unix socket, and prints the ID of the launch. The agent goes on after the command has ended. Read its result later with [`afakt-next agent result`](afakt-next-agent-result.1.md).

The prompt goes to the agent unchanged. Its limit is 256 KiB, or 184 KiB for `agy`. It has to be UTF-8 text with more than white space, and without a NUL byte.

With `--repo`, the agent starts in a clone of a public repository. A run has no credentials for a forge, so the server can't give it a private one, and the agent can't push. Without `--repo`, it starts in an empty folder. For `agent exec` to work with `--repo`, the worker's virtual machine image has to be one that can clone a repository.

With `--wait`, the ID goes to standard error first. When the launch ends, the agent's standard output goes to standard output and its standard error to standard error. A terminal shows control characters, control sequences, and characters that turn the direction of text as text, other than line breaks, tabs, and colors. A file or a pipe gets the original bytes. With `--json` or `--format json`, standard output gets one object with the whole result instead, which is also the default when a coding agent runs the command. [`agent result`](afakt-next-agent-result.1.md#output) describes the object and the message after a launch that didn't succeed.

Press Ctrl-C to stop waiting. Only the wait ends: the agent goes on, and the message has the command that reads its result. `SIGTERM` and a closed terminal end the wait in the same way. The wait also ends after ten reads in a row have failed, for example because the server has stopped.

The command never sends the request twice. If nobody knows whether the launch started, it says that the agent may be running, with the ID of the launch if the server gave one. Don't run the command again before you've checked, because a second agent uses the account's limits again. `launch-unconfirmed` is the error with an ID, and [`afakt-next agent result`](afakt-next-agent-result.1.md) reads that launch. `launch-unknown` is the error without one, and `afakt-next workload list` shows the workload of a launch that has one.

## Options

`--harness NAME`
: Required. Run `claude` for Claude Code, `codex` for Codex, or `agy` for Antigravity.

`--llm-profile PROVIDER:NAME`
: Required. The stored LLM profile to use, as one of the harness's provider: `claude-code` for `claude`, `codex` for `codex`, and `agy` for `agy`.

`--image DIGEST`
: Required. Give the digest of the image with the agents, as `sha256:` and 64 hexadecimal digits. A tag doesn't work. The worker needs that image in its cache.

`--model NAME`
: Use this model. The default is the harness's own.

`--effort LEVEL`
: Set how hard the model reasons: `low`, `medium`, `high`, `xhigh`, or `max`. The default is the harness's own.

`--timeout TIME`
: Let the run take at most this long, from `1m` to `2h` in whole seconds. The server's default is 30 minutes.

`-p TEXT`, `--prompt TEXT`
: Send this text as the prompt. Give `-p` or `-f`, and not both.

`-f FILE`, `--prompt-file FILE`
: Read the prompt from a file, or with `-f -` from standard input up to its end.

`--repo REPO`
: Clone this repository into the workspace. Give `OWNER/NAME` for a repository on GitHub, or an `https` address without a user name, password, query, or fragment.

`--ref REF`
: Start at this branch, tag, or whole commit ID. It needs `--repo`. The default is the repository's default branch.

`-w`, `--wait`
: Wait for the launch to end, and print the agent's output.

`--socket PATH`
: Give the absolute path of the server's Unix socket. You can also set `AFAKT_NEXT_SOCKET`.

`--json`
: Print the ID, or with `--wait` the result, as JSON, and errors as JSON.

`--format FORMAT`
: Select `human`, `plain`, or `json`.

`--plain`
: Use plain text.

## Exit status

`0`
: The server accepted the launch. With `--wait`, the agent succeeded. Or you asked for help.

`1`
: The command failed, for example because the server refused the launch. With `--wait`, this also covers each outcome other than success.

`2`
: You interrupted the command.

## Examples

Queue a review of a public repository, and read it later. This example uses `AFAKT_NEXT_SOCKET` and the image's digest in `DIGEST`:

```sh
afakt-next agent exec --harness claude --llm-profile claude-code:primary --image "$DIGEST" \
  --repo tbhb-dev/vale-tbhb-dev -p 'Review the last commit.'
```

Wait for the answer, and keep it in a file:

```sh
afakt-next agent exec --harness claude --llm-profile claude-code:primary --image "$DIGEST" \
  -f prompt.md --wait >answer.md
```
