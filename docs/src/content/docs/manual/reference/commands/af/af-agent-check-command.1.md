---
type: CLI Reference
title: af-agent-check-command(1)
sidebar:
  label: af agent check-command
description: Refuse a shell command outside a list before Claude Code or Codex runs it.
tags: [af, cli, agents]
status: stable
x-afakt-paths:
  - internal/cmd/af/agent/check-command/
  - internal/adapter/outbound/shellguard/
  - internal/domain/agent/commands.go
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-agent-check-command(1)

## Name

af-agent-check-command - check every Bash command against a list

## Synopsis

```text
af agent check-command --hook NAME --list FILE
```

## Description

Before running a shell tool, Claude Code or Codex can send one JSON object to `af` on standard input. If any command in the Bash text fails the check, the harness refuses the whole call before the first command starts.

`af` checks both sides of a pipe, conditions, loops, groups such as `(cd src && cat a)`, and assignments. It finds command and process substitutions, including commands inside `[[ … ]]` and in a here document that the shell expands. With a quoted delimiter such as `<<'EOF'`, the body is data.

This check helps an agent avoid mistakes. It can't stop a hostile agent or make a review read-only. Redirections can write files, and an assignment can change `PATH`. An allowed program can start other programs. Codex leaves its choice of shell and any input to a running program out of the hook call.

## Options

`--hook NAME`
: Use `claude` for Claude Code or `codex` for Codex. Both send `PreToolUse` in `hook_event_name`. Claude Code can also send `PreSkillShellCommand`. Set `tool_name` to `Bash` and put the shell text in `tool_input.command`.

`--list FILE`
: Read a JSON array of allowed commands from this file. A missing, unreadable, invalid, or empty list refuses every call.

## List

Each entry needs a command and can also restrict its options.

`command`
: The program name and any words that must follow it, separated by spaces. `git diff` allows `git diff HEAD`, and `git` alone allows every Git subcommand. A variable in place of the program name fails the check.

`refused_options`
: An optional array of options that rule out this match. `--output` also matches `--output=a`, and `-i` matches `-ni`. The check stops looking for options at `--`. It doesn't recognize shortened long options.

Each command must match at least one entry. Words have to occur in order, so `git -C repo diff` doesn't match `git diff`.

The check treats `env`, `command`, `xargs`, `sh`, and `bash` as programs in their own right. Listing one can let it run other commands. For example, `command -v` allows a lookup, while `command` alone also allows execution.

## Exit status

`0`
: With empty standard output, the harness continues its other checks. For a refusal, including a Bash syntax error, `af` writes one JSON object to standard output. Its `hookSpecificOutput` field contains `permissionDecision` set to `deny`, the reason in `permissionDecisionReason`, and the original event in `hookEventName`.

`2`
: Block the call because of a usage error, bad hook input, or a failure to write the answer. Look on standard error for the reason.

On each JSON refusal, `af` tries to append one line to the workload's standard error through `/proc/1/fd/2`. It writes `af: refused:` followed by the shell text. A failed write leaves the decision in place.

## Examples

Allow a file read and a Git diff without an output file. The caller supplies the list.

```sh
printf '%s\n' '[{"command":"cat"},{"command":"git diff","refused_options":["--output"]}]' >commands.json
echo '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"git diff HEAD"}}' |
  af agent check-command --hook claude --list commands.json
```

The harness blocks this whole pipeline because the list leaves out `make test`.

```sh
echo '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"cat a | make test"}}' |
  af agent check-command --hook codex --list commands.json
```

```json
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"The list does not permit make test."}}
```

## See also

[af-agent(1)](af-agent.1.md)
