---
type: RFC Page
title: Allowed commands
description: The list of shell commands that an agent may run, how the check matches a command against it, and what the check doesn't cover.
x-afakt-id: 01mb05qv6sekkaspck6rar59kt
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:52:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, sessions]
sidebar: {label: Allowed commands, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Allowed commands

`harness_settings.allowed_commands` limits the shell commands that a harness starts, including those of subagents and in the background. A [hook](../../terms/hook.md) calls `af agent check-command` before each. This page is a proposal. [Rendering](rendering.md#allowed-commands) has what each harness gets.

The list prevents mistakes and isn't a security boundary: the workload is that.

## The list

```json
[{"command": "git diff", "refused_options": ["--output", "--ext-diff", "--textconv"]}, {"command": "cat"}]
```

| Part | Meaning |
| --- | --- |
| `command` | The program, and the words that must follow it. `git` alone allows every Git command |
| `refused_options` | Options that the command may not have |

- Without a list, afakt doesn't add the hook, and the harness runs every command. With `[]`, the hook refuses every command.
- Each string isn't empty, is valid UTF-8, and has no NUL or control characters. The encoded list is at most 8 KiB.
- Shell commands such as `echo`, `cd`, and `[` need entries too.

## Matching

`af` parses the text as Bash and checks every command in it, also in loops, pipelines, substitutions, `[[ ... ]]`, assignments such as `x=$(...)`, and here-documents that expand. A quoted here-document is data. **One refused command refuses the whole text,** before any of it starts.

| Rule | Detail |
| --- | --- |
| Long options | `--output` matches `--output x` and `--output=x`. An option in the list can't have a `=` |
| Short options | A letter also matches inside a group: `-i` matches `-ni` |
| End of options | What follows `--` is an argument |
| Before a Git subcommand | Only `-C DIR`, `--no-pager`, `-P`, `-p`, `--paginate`, `--no-optional-locks`, and `--literal-pathspecs` may stand there. The check refuses any other option, such as `-c`, `--config-env`, or `--git-dir`, also if the entry is only `git` |
| Other programs | The words of an entry follow the program directly. `gh -R x/y pr view` doesn't match `gh pr view` |
| Quotes | The check compares words without their quotes, as Bash would pass them on |
| Paths | `/usr/bin/git` doesn't match `git`. It needs an entry of its own |
| More than one entry matches | The one with the most words decides |
| A variable among the arguments | Refused if the entry has `refused_options`, because the variable could be one of them |
| Programs that run a program | The check looks through `env`, `command`, `xargs`, and `sh` or `bash` with `-c` (also `-lc`, `-ec`) to the command they run. After `env`, only `-i`, `-u NAME`, and `NAME=value` may stand |
| `command` with its own entry | An entry such as `command -v` matches directly |
| `xargs` | The check skips its own options and their values, such as `-n 1`, `-I {}`, `-P`, `-L`, `-d`, `-E`, `-s`, `-a` |
| A shell without `-c` | The check refuses it, unless the list names it, because it can't see what such a shell runs |
| Unreadable text | The check refuses text that isn't valid Bash, and a variable as the program or as a word of the entry. It also refuses every call of PowerShell |

## Examples

| Command | List | Answer | Why |
| --- | --- | --- | --- |
| `git --no-pager diff` | `git diff` | allowed | That option may stand there |
| `git -c a.b=c diff` | `git diff` | refused | `-c` may not |
| `git log -c -1` | `git log` | allowed | This `-c` follows the subcommand |
| `git diff --output=f` | `git diff`, refusing `--output` | refused | A value doesn't hide the option |
| `sed -ni p f` | `sed`, refusing `-i` | refused | `-i` is in the group |
| `cat a \| bazel test` | `cat` | refused | Each command of a pipeline counts |
| `x=$(bazel version)` | `cat` | refused | Substitutions count |
| `cat <<'E'`, with `$(bazel version)` inside | `cat` | allowed | A quoted here-document is data |
| `cat <<E`, with `$(bazel version)` inside | `cat` | refused | This one expands |
| `bash -lc 'git diff'` | `git diff` | allowed | Looked through |
| `bash file.sh` | `cat` | refused | A shell without `-c` |
| `/usr/bin/git diff` | `git diff` | refused | A path isn't the name |
| `git diff $X` | `git diff` without `--output` | refused | The variable could be the option |
| `xargs -n 1 grep x` | `grep` | allowed | Looked through |
| `$CMD x` | `cat` | refused | The program is a variable |
| `git diff > f` | `git diff` | allowed | Redirections aren't checked |

## The hook's call

`af agent check-command` reads the hook's JSON from its input, and the list from the variable `AFAKT_ALLOWED_COMMANDS`. From the JSON, it needs `hook_event_name`, `tool_name`, and `tool_input.command`.

| Answer | Output | Exit status |
| --- | --- | --- |
| Allowed | Nothing | 0 |
| Refused | The JSON below | 0 |
| The check itself failed | The reason on standard error | 2 |

```json
{"hookSpecificOutput": {"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": "af: refused: bazel test //docs:all"}}
```

`hookEventName` repeats the `hook_event_name` of the input. The model gets the reason, and the run goes on. The documentation of Claude Code and the schema of Codex have the same fields for this answer.

| Harness | Events of the hook |
| --- | --- |
| Claude Code | `PreToolUse`, and `PreSkillShellCommand` for commands inside skills. Both have the same three fields, according to its documentation |
| Codex | `PreToolUse` |

**The check fails closed.** It refuses if it can't parse the command, if the list is missing or unreadable, or if the hook's JSON is unreadable or names an unknown event. The hook's command is `/usr/local/bin/af agent check-command || exit 2`, with `onFailure: "block"`. A trial showed that a missing program, or an exit status of 1, then refuses the command in both harnesses. Without `onFailure`, a missing program let the command run. An image with an older `af` refuses every command.

**Time limit (proposed).** The hook gets 10 seconds in both harnesses, and the check ends itself with status 2 after 5. Claude Code's documentation says that `onFailure: "block"` covers a hook that takes too long. For Codex, [trial 1](steps.md#trials) has to show it.

## The refusal line

For each refusal, `af` writes one line to the harness's standard error, through `/proc/1/fd/2`:

```text
af: refused: bazel test //docs:all
```

The line has the refused command, with line breaks as `\n`. If the check can't write it, the refusal still counts. The result of the launch has only the first 16 KiB of standard error, so later lines can be missing. The agent can write such lines itself, so they're a hint and no proof.

## Gaps in the list

- What an allowed program starts itself, such as the `e` command of `sed`, or `git grep -O`.
- Redirections, which can write files.
- Git's own configuration in the workspace. The agent can edit it, and Git runs programs that it finds there.
- Variables set before a command, such as `PATH=…`.
- Shortened long options, such as `--outp=x`.
- With Codex, the shell that the model picks for a command, and input typed into a command that's already running.
- Other tools, such as editing or web access. A review with a list can still change its copy of the files.

With a list, the harness also doesn't load the repository's settings, hooks, `CLAUDE.md`, or `AGENTS.md`, unless a skill brings such text. A prompt that needs those has to tell the agent to read them. [Rendering](rendering.md#repository-settings) says what's unknown about skills.
