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
AFAKT_ALLOWED_COMMANDS=LIST af agent check-command
```

## Description

Before running a shell tool, Claude Code or Codex can send one JSON object to `af` on standard input. If any command in the Bash text fails the check, the harness refuses the whole call before the first command starts.

From that object, `af` needs `hook_event_name`, `tool_name`, and `tool_input.command`. The event is `PreToolUse`, or `PreSkillShellCommand` for commands inside a skill of Claude Code. `af` refuses every tool except `Bash`.

`af` checks both sides of a pipe, conditions, loops, functions, and groups such as `(cd src && cat a)`. It also finds command and process substitutions, including those inside `[[ … ]]` and in a here document that the shell expands. With a quoted delimiter such as `<<'EOF'`, the body is data.

This check helps an agent avoid mistakes. It can't stop a hostile agent or make a review read-only. Redirections can write files, and an assignment can change `PATH`. An allowed program can start other programs. Codex leaves its choice of shell and any input to a running program out of the hook call.

## Environment

`AFAKT_ALLOWED_COMMANDS`
: A JSON array of at most 8 KiB with the allowed commands. With `[]`, the check refuses every command.

Each entry has these fields:

`command`
: The program name and any words that must directly follow it, with one space between them. `git diff` allows `git diff HEAD`, and `git` alone allows every Git subcommand. `/usr/bin/git` needs its own entry. Each command can stand in the list once.

`refused_options`
: An optional array of options that the command may not have. `--output` also matches `--output=a`, and `-i` matches every group of short options with that letter, such as `-ni`. A longer option with one dash, such as `-exec`, matches only the whole word. The check doesn't recognize shortened long options.

## Matching

- If more than one entry matches, the one with the most words decides.
- The check skips assignments, `[[ … ]]`, `(( … ))`, `time`, and redirections. The commands inside them need entries. Shell commands such as `cd` and `echo` need entries.
- The program and the words of the entry can't come from a variable or a substitution.
- Refused options count in every later word, also after `--`. Write a file with such a name as `./-O`. If the entry refuses any option, a word with a variable, a substitution, or braces fails the check.
- Before a fixed Git subcommand, the check skips `-C DIR` with a fixed folder, `--no-pager`, `-P`, `-p`, `--paginate`, `--no-optional-locks`, and `--literal-pathspecs`. It refuses other options there, even with an entry for `git`.
- The check refuses an extended pattern such as `@($(make))` that contains a dollar sign or a backtick.

### Programs that run a program

A matching entry stops the search. Without a matching entry, `af` checks the command inside, even in a call such as `env A=1 bash -c 'git diff'`. Other options or a missing command fail the check.

| Program | What can come before the command |
| --- | --- |
| `env` | `-i`, `-u NAME`, and assignments such as `A=1` |
| `command` | Nothing |
| `sh`, `bash` | `-e`, `-u`, `-x`, `-l`, and `-o pipefail`, then `-c`. Options can share a group, as in `bash -lc 'git diff'`. The check parses the fixed text after `-c` as Bash. Later words are arguments |
| `xargs` | `-0`, `--null`, `-r`, `--no-run-if-empty`, and `-t`, or a group such as `-0r`. The options `-n`, `-I`, `-P`, `-L`, and `-d` take a value, as in `-n 1` or `-n1` |

Write the program and any Git subcommand as fixed words after `xargs`. A word with the placeholder of `-I` isn't fixed. Since the input can supply options, `af` refuses calls through `xargs` when the entry refuses any option.

## Exit status

`0`
: With empty standard output, the harness continues its other checks. For a refusal, `af` writes one JSON object to standard output. Its `hookSpecificOutput` field contains `permissionDecision` set to `deny`, the reason in `permissionDecisionReason`, and the original event in `hookEventName`. Invalid Bash gets a refusal, too.

`1`
: The command has an argument or an unknown flag.

`2`
: The harness blocks the call if the list or hook call is missing or invalid, or if `af` can't write the answer. After 5 seconds, `af` ends the check with status 2. This limit includes reads and writes. Look on standard error for the reason if that stream works.

On each JSON refusal, `af` tries to append one line to the workload's standard error through `/proc/1/fd/2`. The line starts with `af: refused:` and has the refused command. A failed write leaves the decision in place.

## Examples

Allow a file read and a Git diff without an output file.

```sh
export AFAKT_ALLOWED_COMMANDS='[{"command":"cat"},{"command":"git diff","refused_options":["--output"]}]'
echo '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"git diff HEAD"}}' |
  af agent check-command
```

The harness blocks this whole pipeline because the list leaves out `make test`.

```sh
echo '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"cat a | make test"}}' |
  af agent check-command
```

```json
{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"af: refused: make test"}}
```

## See also

[af-agent(1)](af-agent.1.md)
