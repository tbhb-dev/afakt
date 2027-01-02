---
type: Architecture
title: Allowed commands
description: The list of shell commands that an agent may run, how the check matches a command against it, and what the check doesn't cover.
x-afakt-id: 01mb05qv6sekkaspck6rar59kt
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:52:00Z"
tags: [afakt, architecture, agents, sessions]
sidebar: {label: Allowed commands, order: 3}
x-afakt-paths:
  - internal/adapter/outbound/shellguard/
  - internal/cmd/af/agent/check-command/
  - internal/domain/agent/commands.go
  - internal/modules/agents/command.go
  - internal/modules/agents/internal/domain/command.go
x-afakt-relations:
  derived-from:
    - ../../../../rfcs/archived/0006-agent-spec/index.md
  describes:
    - ../../../../../../../systems/server.yaml
    - ../../../../../../../systems/workload.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Allowed commands

`harnessSettings.allowedCommands` gives the harness a list to check before it starts a shell command, including those of subagents and in the background. A [hook](../../../../terms/hook.md) calls `af agent check-command` before each. `ValidateExecutionSettings` checks the list and refuses any list for `agy`. [Rendering](rendering.md#allowed-commands) has what each harness gets.

A cooperating agent can use the list as a suggestion to avoid mistakes. afakt treats the entire VM as hostile. An agent can do only what the credentials allow that afakt uses for it outside the VM. Gateways, the supervisor, and the server enforce access from outside the VM.

## The list

```json
[{"command": "git diff", "refusedOptions": ["--output", "--ext-diff", "--textconv"]}, {"command": "cat"}]
```

| Part | Meaning |
| --- | --- |
| `command` | The program, and the words that must follow it. `git` alone allows every Git command. One space stands between two words |
| `refusedOptions` | Options that the command may not have. Each starts with a dash and has a name after it. An empty list is the same as none |

- Without a list, afakt doesn't add the hook, and the harness runs every command. With `[]`, the hook refuses every call of a program.
- Each string isn't empty, is valid UTF-8, and has no NUL or control characters. The encoded list is at most 8 KiB.
- Each `command` stands in the list once. The server refuses a second entry with the same words.
- Shell commands such as `echo`, `cd`, and `[` need entries too.

## Matching

`af` parses the text as Bash and looks for every call of a program in it, also in loops, functions, pipelines, substitutions, and here-documents that expand. A quoted here-document is data. **One refused call refuses the whole text,** before any of it starts.

A *fixed word* has its whole value in the text. Quotes are fine, and the check compares what's left without them. A word with a variable, `$(...)`, backticks, `$((...))`, `<(...)`, `>(...)`, or braces such as `{a,b}` isn't fixed.

### Which entry decides

| Rule | Detail |
| --- | --- |
| What needs an entry | Each call of a program, a shell command, or a function. Assignments alone, also with `export`, `local`, `declare`, `readonly`, or `typeset`, `[[ ... ]]`, `(( ... ))`, redirections, `!`, `time`, and `coproc` need none, but calls inside them do |
| Program and words | They match only as fixed words, and the entry's words follow the program directly. `gh -R x/y pr view` doesn't match `gh pr view` |
| Paths | `/usr/bin/git` doesn't match `git`. It needs an entry of its own |
| Before a Git subcommand | Only `-C DIR` with a fixed `DIR`, `--no-pager`, `-P`, `-p`, `--paginate`, `--no-optional-locks`, and `--literal-pathspecs` may stand there. The check refuses any other option, such as `-c`, `--config-env`, or `--git-dir`, and a subcommand that isn't a fixed word. That holds also if the entry is only `git` |
| More than one entry matches | The one with the most words decides. |

### Refused options

These rules hold for a call whose entry has `refusedOptions`. **They look at every word after the entry's words, also after `--`.** A `--` can end the options, but it can also be the value of the option before it. For a file with such a name, the agent writes `./-O`.

| Rule | Detail |
| --- | --- |
| Long options | `--output` matches `--output` and `--output=x`. An option in the list can't have a `=` |
| Short options | An option of one letter, such as `-i`, matches every word that starts with one dash, not two, and has that letter anywhere: `-ni`, `-i.bak`, and also `-eprint` |
| Longer options with one dash | `-exec` matches only the whole word |
| Words that aren't fixed | The check refuses the call, because such a word could be one of the options |
| Calls through `xargs` | The check refuses them, because the input could have one of the options |

### Programs that run a program

The check looks through these to the call inside, which needs an entry. They need none themselves. If one of them has an entry that matches, such as `command -v`, that entry decides.

| Program | What may stand before the call |
| --- | --- |
| `env` | `-i`, `-u NAME`, and `NAME=value` |
| `command` | Nothing |
| `sh`, `bash` | The options `-e`, `-u`, `-x`, `-l`, and `-o pipefail`, alone or in one group, and then `-c`, also in the group. The text after it has to be a fixed word, and the check parses it the same way. Words after the text are its arguments |
| `xargs` | `-0`, `--null`, `-r`, `--no-run-if-empty`, `-t`, and with a value `-n`, `-I`, `-P`, `-L`, `-d`. The value can also follow directly, as in `-n1`. Options without a value can share a group, such as `-0r`. A word that contains the placeholder of `-I` isn't fixed |

- **The check refuses everything else in them,** such as another option, or none of the calls that it could look at. For example, `bash file.sh`, `env`, and `xargs` alone need entries of their own.
- **After `xargs`, the text has to name the program,** and with `git` also the subcommand. `xargs sh -c` needs the text.

### Text in another language

The check refuses text that isn't valid Bash, and calls of every tool except `Bash`, such as PowerShell.

## Examples

| Command | List | Answer | Why |
| --- | --- | --- | --- |
| `git --no-pager diff` | `git diff` | allowed | That option may stand there |
| `git -c a.b=c diff` | `git diff` | refused | `-c` may not |
| `git log -c -1` | `git log` | allowed | This `-c` follows the subcommand |
| `git diff --output=f` | `git diff`, refusing `--output` | refused | A value doesn't hide the option |
| `sed -ni p f`, `sed -i.bak p f` | `sed`, refusing `-i` | refused | The letter is in the word |
| `cat a \| bazel test` | `cat` | refused | Each command of a pipeline counts |
| `x=$(bazel version)` | `cat` | refused | Substitutions count |
| `cat <<'E'`, with `$(bazel version)` inside | `cat` | allowed | A quoted here-document is data |
| `cat <<E`, with `$(bazel version)` inside | `cat` | refused | This one expands |
| `bash -lc 'git diff'`, `bash -euo pipefail -c 'git diff'` | `git diff` | allowed | Looked through |
| `bash -c "git diff $X"` | `git diff` | refused | The text isn't fixed, and `$X` could have a second command |
| `bash file.sh` | `cat` | refused | A shell without `-c` |
| `/usr/bin/git diff` | `git diff` | refused | A path isn't the name |
| `git grep -e '--' -O x` | `git grep`, refusing `-O` | refused | The `--` belongs to `-e` here |
| `git grep x -- "$f"` | `git grep`, refusing `-O` | refused | The word isn't fixed |
| `git grep x -- src` | `git grep`, refusing `-O` | allowed | No word is the option |
| `git grep x -- ./-O` | `git grep`, refusing `-O` | allowed | The word starts with `./` |
| `git diff $X` | `git diff`, refusing `--output` | refused | The variable could be the option |
| `git diff $X` | `git diff` | allowed | The entry refuses no option |
| `git diff $(cat args)` | `cat`, and `git diff`, refusing `--output` | refused | The substitution could be the option |
| `xargs git diff` | `git diff`, refusing `--output` | refused | The input could have the option |
| `xargs git` | `git` | refused | The input would have the subcommand |
| `git grep -lz x \| xargs -0 grep y` | `git grep` and `grep` | allowed | Looked through |
| `$CMD x` | `cat` | refused | The program is a variable |
| `git $X` | `git` | refused | The subcommand is a variable |
| `git diff > f`, `> f` | `git diff` | allowed | Redirections aren't checked |
| `[[ -f f ]]`, `x=1` | `cat` | allowed | Neither runs a program |

## The hook's call

`af agent check-command` reads the hook's JSON from its input, and the list from the variable `AFAKT_ALLOWED_COMMANDS`. From the JSON, it needs `hook_event_name`, `tool_name`, and `tool_input.command`.

| Answer | Output | Exit status |
| --- | --- | --- |
| Allowed | Nothing | 0 |
| Refused, also for text that isn't Bash and for another tool | The JSON below | 0 |
| The check itself failed: the list or the hook's JSON is missing, unreadable, or has an unknown event | The reason on standard error | 2 |

```json
{"hookSpecificOutput": {"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": "af: refused: bazel test //docs:all"}}
```

`hookEventName` repeats the `hook_event_name` of the input. The model gets the reason, and the run goes on. The documentation of Claude Code and the schema of Codex have the same fields for this answer.

| Harness | Events of the hook |
| --- | --- |
| Claude Code | `PreToolUse`, and `PreSkillShellCommand` for commands inside skills. Both have the same three fields, according to its documentation |
| Codex | `PreToolUse` |

**The check fails closed.** Both the JSON with `deny` and an exit status of 2 refuse the command. The hook's command is `/usr/local/bin/af agent check-command || exit 2`, with `onFailure: "block"`. A trial showed that a missing program, or an exit status of 1, then refuses the command in both harnesses. Without `onFailure`, a missing program let the command run. An image with an older `af` refuses every command.

**Time limit.** After 5 seconds, `af` ends the check with status 2. Both harnesses give the hook 10 seconds. In a [headless trial](steps.md#trials), Claude Code 2.1.352 and Codex 0.180.0 refused the command when the hook took longer, or when someone killed it.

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
- A file whose name is an option, when a pattern such as `*` finds it.
- With Codex, the shell that the model picks for a command, and input typed into a command that's already running.
- Other tools, such as editing or web access. A review with a list can still change its copy of the files.

With a list, the harness also doesn't load the repository's settings, hooks, `CLAUDE.md`, or `AGENTS.md`, unless a skill brings such text. A prompt that needs those has to tell the agent to read them. [Rendering](rendering.md#repository-settings) says what's unknown about skills.
