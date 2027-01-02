---
type: CLI Reference
title: af-next-agent-result(1)
description: Show the output and the outcome of an agent launch through the server.
sidebar:
  label: af-next agent result
tags: [af, cli, agents]
status: draft
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-31T13:10:32Z"
x-afakt-paths:
  - internal/modules/agents/internal/cli/af/agent/result/
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-next-agent-result(1)

## Name

af-next-agent-result - show how an agent launch ended

## Synopsis

```text
af-next [--socket PATH] agent result LAUNCH
```

## Description

The command reads one launch from the server. Reading doesn't change the launch, so you can do it as often as you like.

Until the launch ends, standard output gets nothing. An error says that the agent hasn't finished, with status 1. The message is the same while the launch still waits for a worker, because the server's answer doesn't distinguish the two.

A server that lost its data, or a different server, has no record of your launch and says so. It never starts an agent.

## Output

After a launch has ended, the agent's standard output goes to standard output and its standard error to standard error. A terminal shows control characters, control sequences, and characters that turn the direction of text as text, other than line breaks, tabs, and colors. A file or a pipe gets the original bytes.

With `--json` or `--format json`, standard output gets one object instead, with `schema_version` `v1` and `launch`. That's also the default when a coding agent runs the command.

`launch` has `launchID`, `worker`, `workloadID`, `outcome`, `exitCode`, `stdout`, `stderr`, and `reason`. `outcome` is `Succeeded`, `Failed`, `TimedOut`, or `Lost`.

After any outcome but success, the command also writes one error line, after the agent's standard error. Its code is `launch-failed`, `launch-timed-out`, or `launch-lost`. The line has the outcome, the reason, the agent's exit status, whether output is missing, and whether the workload may still run. Where the workload may still run, the line ends with the command that shows it.

The server keeps at most 256 KiB of the answer and 16 KiB of standard error. A longer answer fails the launch, and you get its start. The result doesn't tell you when a standard error lost its end.

## Arguments

`LAUNCH`
: The ID of the launch, which `agent run` prints: `agent_launch_` and 26 characters.

The command uses the saved sign-in from `af auth login`. On the server's computer, `--socket PATH` or `AFAKT_NEXT_SOCKET` selects its Unix socket instead.

## Options

`--socket PATH`
: Give the absolute path of the server's Unix socket. You can also set `AFAKT_NEXT_SOCKET`.

`--json`
: Print the result, or an error, as JSON.

`--format FORMAT`
: Select `human`, `plain`, or `json`.

`--plain`
: Use plain text.

## Exit status

`4`
: The command requires a current sign-in. Run `afakt auth token create` on the server and `af auth login` on this computer.

`0`
: The agent succeeded, or you asked for help.

`1`
: The agent didn't succeed or hasn't finished, or the server couldn't say.

`2`
: You interrupted the command.

## Examples

This example uses `AFAKT_NEXT_SOCKET` and the ID that `agent run` printed:

```sh
af-next agent result "$LAUNCH" >answer.md
```
