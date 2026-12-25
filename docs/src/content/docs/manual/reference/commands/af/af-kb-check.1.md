---
type: CLI Reference
title: af-kb-check(1)
sidebar:
  label: af kb check
description: Find mistakes in knowledge base pages.
tags: [af, cli, docs]
status: stable
updated: "2026-12-24"
generated:
  - role: generated
    harness: codex:0.177.1
    model: openai:gpt-6.2-sol
    effort: medium
    surface: exec
    session: sha-256-64:0433827744f245b7
    at: "2026-12-23T11:47:04Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-kb-check(1)

## Name

af-kb-check - find mistakes in knowledge base pages

## Synopsis

```text
af kb check [--base COMMIT] [--staged] [--all]
            [--root DIR]
            [--json | --plain | --format FORMAT] [PAGE...]
af kb check --format hook <INPUT
```

## Description

Run `bazel test //docs:kb_check_test` to check the knowledge base. Findings appear in the test log.

Use the direct command to check the repository's knowledge base pages and records. It reports mistakes with their location, severity, rule name, and guidance for fixing them. By default it reads the files on disk.

Each `PAGE` is an absolute path or a path relative to the current folder. With `bazelisk run //cmd/af -- kb check`, a relative `PAGE` or `--root` starts at the folder where you typed the command. The command still checks every page, then reports only the findings that concern those pages. A path without a page in the current or base view is an error. With no paths, it reports findings on every page.

The command also reads the schemas of the knowledge base: the `.cue` files directly in `docs/cue`, and `docs.cue` and `frontmatter.schema.json` in `rules/docs/schemas`. They define which field holds the status of a page. If one of the two shared files is missing, or `af` can't compile the schemas, the check fails. The base commit is an exception, because nobody can repair it: without usable schemas, its pages have no status.

The report goes to standard output, with the number of errors, advice, and checked pages. In text, the findings are in groups by page. Output stops at 8,000 bytes, ends after a whole finding, and gives the total number of findings. Use `--all` to see them all. Error diagnostics go to standard error.

## Options

`--base COMMIT`
: Compare against the commit where the branch diverged from `COMMIT`. The default is `origin/main`. Use `--base ""` to skip base checks. If the clone lacks the commit needed for the comparison, the command fails with a diagnostic.

`--staged`
: Check the files staged for the next commit instead of the files on disk.

`--root DIR`
: Check an unpacked source tree without Git or base checks. This mode also reads files that Git ignores. In a Git checkout, omit this option. Don't combine it with `--base` or `--staged`.

`--all`
: Show every finding, without the output limit.

`--json`
: Write JSON, the same as `--format json`.

`--plain`
: Write plain text.

`--format FORMAT`
: Write `human`, `plain`, or `json`. Without one of these options, `AFAKT_OUTPUT` sets the format. Without that, the format is `json` for an agent, which `AI_AGENT`, `CLAUDECODE`, or `CODEX_THREAD_ID` marks, and `plain` otherwise, even in a terminal.

`--format hook`
: Answer the post-edit hook of a harness. See [Hook answers](#hook-answers). Don't combine it with another option or a `PAGE`, or set it in `AFAKT_OUTPUT`.

## Rules

`id.duplicate`
: More than one page declares the same permanent ID (`x-afakt-id`). The finding shows the path of the other page. Assign a distinct ID to the newer page.

`link.broken`
: A link points to a missing page. Point it to an existing page. The rule checks local page and record links and site routes without a file extension. It ignores headings after `#`. It also ignores links to other sites and to files that aren't pages.

`relation.broken`
: A relation in `x-afakt-relations` references a missing document. Update the relation to point to an existing document.

`page.unreadable`
: `af` can't read the page, or the page has no frontmatter or invalid frontmatter, or the file is empty or exceeds 1 MiB. Make the page readable, add or correct the frontmatter, or split the page into smaller pages.

## JSON output

One object with `schema_version` (`v1`), `pages_checked`, `errors`, `advice`, `findings_shown`, `findings_total`, `skipped_scopes`, and `findings`. When the output is cut short, the object also contains a `hint`. The error and advice counts include findings omitted by the output limit. Each finding has a `page`, a `rule`, a `level` (`error` or `advice`), a `key` for a frontmatter field if applicable, a `message`, a `fix`, a `value`, `allowed_values`, and `related` locations. When available, `line`, `column`, and `end` locate the problem, counting from 1. The end position is exclusive. Unreadable pages without a source position have line 1 and column 1, with no end position.

## Hook answers

`--format hook` is for a `PostToolUse` hook, which runs after a tool of Claude Code, Codex, or Antigravity. Standard input has the hook's JSON object. The command refuses a terminal as standard input, and ignores fields that this page doesn't name.

| | Claude Code and Codex | Antigravity |
| --- | --- | --- |
| Input | `hook_event_name`, `cwd`, `tool_input.file_path`, `duration_ms` | `hookEventName`, `cwd`, `toolCall.args.Path`, `result`, `error` |
| Text for the agent | `additionalContext` | `overwriteResult`, after the tool's own `result` |

Only Claude Code sends `duration_ms`. An object in `toolCall` marks a call from Antigravity.

### What counts as changed

With a file in the call, that file is the change. A relative path starts at `cwd`. The command checks the Git checkout that contains the file, which can be another worktree than the current one.

Shell commands and patches don't say which files they changed. The command then takes the checkout that contains `cwd`, and looks for files and folders under `docs/src` with a modification time in the last 5 seconds. With `duration_ms`, it also goes back over the time that the tool ran. Removed pages count too.

### Text

The command checks every page on disk in that checkout. It skips base checks. One JSON object goes to standard output, and the text in it tells the agent about all pages, not only about the changed ones:

- The first line has the number of errors on all pages.
- Findings that concern a changed page follow in full, errors before advice.
- After them come the number of errors on other pages, up to 10 of those pages, and the command that shows them. The answer leaves out advice on other pages.
- `no mistakes` means that no page has an error, and that the changed pages have no advice.
- If the check fails, the text says so and gives the reason. For example, an older `af` may be unable to compile the schemas of a newer checkout.

The text has at most 4,000 bytes. It stops after a whole finding, counts the findings that it leaves out, and also leaves out long paths of pages or of the checkout if they don't fit. The counts include older mistakes, because the command doesn't know which change caused a finding.

An answer covers only the rules on this page. For example, `bazel test //docs:cue_test` checks the names and values of frontmatter fields.

### No answer

The answer is `{}` if nothing under `docs/src` in a Git checkout changed. For Antigravity, it's also `{}` if `result` is missing or `error` has text, because `overwriteResult` replaces the tool's output.

The command can't see these changes, so no answer comes for them:

- In Codex and Antigravity, a command changes a page and then runs for more than 5 seconds.
- In Claude Code, a shell command fails. Its `PostToolUse` hook doesn't run then.
- A command goes on in the background, or a file keeps an old modification time.

The next answer in that checkout counts the errors of such a change. A command that only reads, within 5 seconds of a change, gets the same answer again.

### Setup

The hook needs `af` on the `PATH` of the harness. Install it from a checkout of `main`:

```sh
mkdir -p ~/.local/bin
bazelisk run --run_under='install -m 0755' //cmd/af -- ~/.local/bin/af
```

Repeat this for each new rule, and when the answer says that `af` can't compile the schemas. An older `af` can say `no mistakes` where CI finds one.

In this repository, `.claude/settings.json` and `.agents/hooks.json` call the command after each edit and shell command. An edit goes through even if `af` is missing, fails, or takes longer than 15 seconds. No file does this for Codex, because Codex replaces the result of an edit if its hook ends with status `2`, as a crashed `af` does.

Codex skips a hook until you trust it. In a linked worktree, Codex can read the hook from the main checkout.

## Exit status

`0`
: No error findings. There may be advice.

`1`
: The report contains errors, or the check failed. Read the findings or the diagnostic to see what to fix.

`2`
: Something interrupted the check, such as Ctrl+C.

With `--format hook`, the status is `0` after every valid call, also when there are errors or the check fails, because Claude Code and Codex give status `2` a meaning of its own. Input that isn't the JSON of a `PostToolUse` hook, another option, or a `PAGE` gives `1`.

## Examples

Check the knowledge base before a commit.

```sh
bazel test //docs:kb_check_test
```

Run the checker directly for a report.

```console
$ af kb check --plain
1 error and 0 advice on 1 page. Checked 564 pages.
docs/src/content/docs/manual/explanation/workloads/index.md
  18:9 error link.broken: Missing document docs/src/content/docs/manual/explanation/workloads/guide.md. Point the link to an existing page.
error: findings: the check found errors
```

Show the findings that concern one page.

```sh
af kb check docs/src/content/docs/manual/explanation/workloads/index.md
```

Build `af` and check one page from `docs/src`.

```sh
bazelisk run //cmd/af -- kb check content/docs/manual/explanation/workloads/index.md
```

Check what's staged for the next commit.

```sh
af kb check --staged
```

Answer the hook of an edit that broke a link.

```console
$ echo '{"hook_event_name":"PostToolUse","tool_input":{"file_path":"docs/src/content/docs/a.md"}}' |
    af kb check --format hook
{"hookSpecificOutput":{"additionalContext":"af kb check: 1 error and 0 advice on 1 page. Checked 847 pages.\ndocs/src/content/docs/a.md\n  5:3 error link.broken: Missing document docs/src/content/docs/nope.md. Point the link to an existing page.\n","hookEventName":"PostToolUse"}}
```

Answer Antigravity after a command that removed a page. The command's own output, `removed`, stays in front.

```console
$ echo '{"hookEventName":"PostToolUse","cwd":".","toolCall":{"name":"run_command"},"result":"removed"}' |
    af kb check --format hook
{"overwriteResult":"removed\n\naf kb check: no mistakes on any of 846 pages.\n"}
```

The same broken-link finding in the `findings` array of a JSON report looks like this.

```json
{
  "line": 18,
  "column": 9,
  "page": "docs/src/content/docs/manual/explanation/workloads/index.md",
  "end": { "line": 18, "column": 17 },
  "rule": "link.broken",
  "level": "error",
  "key": "",
  "message": "Missing document docs/src/content/docs/manual/explanation/workloads/guide.md.",
  "fix": "Point the link to an existing page.",
  "value": "guide.md",
  "allowed_values": [],
  "related": [
    {
      "page": "docs/src/content/docs/manual/explanation/workloads/guide.md",
      "note": "Target path"
    }
  ]
}
```
