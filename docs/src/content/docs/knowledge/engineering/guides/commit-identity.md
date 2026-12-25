---
type: Guide
title: Commit identity
description: Allowed commit identities and required agent identity trailers.
x-afakt-id: 01mamewh8cef096gs9s7bbge8t
x-afakt-guide-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T17:18:00Z"
---

# Commit identity

The [rule on commit identity](../../../../../rules/engineering/commit-identity.yaml) limits who can appear as the author and the committer. This page describes the program that checks it, and the trailers that have to be in an agent's commit. CI doesn't run that program for afakt.

## Check a range of commits

Run `bazel run @afakt_rules//lint:commit_identity -- BASE HEAD [HEAD_BRANCH]` from a consumer workspace. It skips merge commits and checks the rest of `BASE..HEAD` against `ALLOWED_PAIRS` in `lint/private/commit_identity.bzl`. The author and committer together must match an allowed pair.

## Agent messages

A commit with `agent@tonyburns.net` as author or committer requires agent trailers. If the caller supplies a head branch, the same commit also requires the branch to start with `agent/` or `renovate/`.

| Trailer | Agent's contribution |
| --- | --- |
| `Generated-by` | Wrote the content. |
| `Assisted-by` | Took part without writing the content. |
| `Merged-by` | Performed the merge. |

An agent message must contain at least one `Generated-by` or `Assisted-by` line. All three keys are case sensitive and start at the beginning of a line. Every `Generated-by` line must precede every `Assisted-by` line. `Merged-by` is valid only on merge commits and must follow every `Generated-by` and `Assisted-by` line. The checker accepts repeated lines with the same key. Agent commits also forbid `Signed-off-by` and `Co-authored-by` lines, regardless of case. Their keys can have spaces or tabs before the colon.

Other identities receive only the allowed-pair check.

An agent merge message can end with these trailers.

```text
Generated-by: LLM effort=high;harness=codex;model=openai:m;session=sha-256-64:0123456789abcdef;surface=cli
Assisted-by: LLM harness=claude-code:2.1;model=anthropic:m
Merged-by: LLM harness=codex;model=openai:m
```

A tool line reports a commit that a command wrote, such as one made by `afakt`.

```text
Generated-by: afakt command=launch;version=1.2.3
```

## Value grammar

The same value grammar applies to `Generated-by`, `Assisted-by`, and `Merged-by`. A value starts with the literal token `LLM` or, on `Generated-by` and `Assisted-by` only, the literal token `afakt`. `Merged-by` refuses an `afakt` value. A value contains one whitespace-delimited attribute blob containing `=`. Other tokens may contain prose. Semicolons separate attributes within the blob, with no whitespace. An attribute splits at its first `=`. Its value must be nonempty and contain no whitespace, semicolon, or comma. Values can contain more equals signs.

The `LLM` value requires `harness` and `model`. The `afakt` value requires `command` and `version`. Attributes appear once each, in the order below. Unknown attributes print a warning and don't fail. Model and surface have no constraints beyond the attribute syntax.

| Attribute | Constraint |
| --- | --- |
| `class` | Optional. Tools can supply any syntactically valid value. |
| `command` | Required for `afakt`. Names the command that wrote the commit. |
| `effort` | Optional. One of `none`, `minimal`, `low`, `medium`, `high`, `xhigh`, or `max`. |
| `harness` | Required. Before its first colon, the value must be `claude-code`, `codex`, or `antigravity`. A version suffix is optional. |
| `model` | Required. Identifies the model. |
| `run` | Optional. Hash of the run identifier, in the `session` hash format. |
| `session` | Optional. `sha-256-64:` followed by 16 lowercase hexadecimal digits. |
| `started_at` | Optional. Run start timestamp. |
| `subagent` | Optional. The same hash format as `session`. |
| `surface` | Optional. Identifies the interface. |
| `variant` | Optional. No constraint beyond the attribute syntax. |
| `version` | Required for `afakt`. Names the version of the command. |

Attribute names must match `[a-z_]+`. `run` must use the `session` hash format. `started_at` must be a real Coordinated Universal Time (UTC) instant in the format `YYYY-MM-DDTHH:MM:SSZ`, with uppercase `T` and `Z` and whole seconds. It must be at most 300 seconds after the committer date. Earlier times have no age limit. Without a committer date, the checker validates only the timestamp format and instant.

The committer date comes from `git log --format=%ct`, which the committing agent can set with `GIT_COMMITTER_DATE`. The bound checks consistency between self-reported timestamps and doesn't prove when the agent made the commit.

## Output

Each problem prints `commit_identity: FAIL: <full sha> <problem>`. The summary counts failing commits, even when a commit has more than one problem. The target exits with status 1 if any commit fails, or prints the number checked and exits with status 0 when all pass.

Both revisions must name commits available in the clone. The command accepts two or three arguments and exits with status 2 for other argument counts.
