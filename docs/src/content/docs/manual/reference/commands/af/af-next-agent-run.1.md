---
type: CLI Reference
title: af-next-agent-run(1)
description: Queue a run of an agent that nobody steers.
sidebar:
  label: af-next agent run
tags: [af, cli, agents]
status: draft
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-31T13:10:32Z"
x-afakt-paths:
  - internal/modules/agents/internal/cli/af/agent/run/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-next-agent-run(1)

## Name

af-next-agent-run - run an agent that nobody steers

## Synopsis

```text
af-next [--socket PATH] agent run --harness NAME --llm-profile PROVIDER:NAME --image DIGEST (-p TEXT | -f FILE) [--model NAME] [--effort LEVEL] [--timeout TIME] [--repo REPO [--ref REF]]
```

## Description

Run a coding agent in a new workload and print its launch ID. The agent continues after the command ends. Read its result later with [`af-next agent result`](af-next-agent-result.1.md).

Give the agent a UTF-8 prompt with more than white space and no NUL byte. The command passes it unchanged. Its limit is 256 KiB, or 184 KiB for `agy`.

With `--repo`, the agent starts in a clone of a public repository. A run has no credentials for a forge, so the server can't give it a private one, and the agent can't push. Without `--repo`, it starts in an empty folder. For `agent run` to work with `--repo`, the worker's virtual machine image has to be one that can clone a repository.

Each invocation sends the request once. If nobody knows whether the launch started, it says that the agent may be running, with the ID of the launch if the server gave one. Don't run the command again before you've checked, because a second agent uses the account's limits again. `launch-unconfirmed` is the error with an ID, and [`af-next agent result`](af-next-agent-result.1.md) reads that launch. `launch-unknown` is the error without one, and `af-next workload list` shows the workload of a launch that has one.

The command uses the saved sign-in from `af auth login`. On the server's computer, `--socket PATH` or `AFAKT_NEXT_SOCKET` selects its Unix socket instead.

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

`--socket PATH`
: Give the absolute path of the server's Unix socket. You can also set `AFAKT_NEXT_SOCKET`.

`--json`
: Print one object with `schema_version` `v1` and `launch`, which has `launchID` and the `agentID` of the run's agent. If only the launch ID came through, `agentID` is empty. Errors are JSON too.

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

Queue a review of a public repository, and read it later. This example uses `AFAKT_NEXT_SOCKET` and the image's digest in `DIGEST`:

```sh
af-next agent run --harness claude --llm-profile claude-code:primary --image "$DIGEST" \
  --repo tbhb-dev/vale-tbhb-dev -p 'Review the last commit.'
```
