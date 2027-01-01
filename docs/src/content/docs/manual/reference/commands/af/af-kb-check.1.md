---
type: CLI Reference
title: af-kb-check(1)
sidebar:
  label: af kb check
description: Find mistakes in knowledge base pages.
tags: [af, cli, docs]
status: stable
updated: "2026-12-25"
generated:
  - role: generated
    harness: claude-code:2.1.346
    model: anthropic:claude-opus-5-6
    effort: high
    surface: sdk-cli
    session: sha-256-64:209d5a61924cb24f
    at: "2026-12-25T02:01:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-kb-check(1)

## Name

af-kb-check - find mistakes in knowledge base pages

## Synopsis

```text
af kb check [--all] [--root DIR]
            [--json | --plain | --format FORMAT] [PAGE...]
af kb check --format hook <INPUT
```

## Description

Run `bazel test //docs:kb_check_test` to check the knowledge base. Findings appear in the test log.

Use the direct command to check the repository's knowledge base pages and records. It reports mistakes with their location, severity, rule name, and guidance for fixing them. It reads the files on disk. In `.mdx` pages, it skips comments.

Each `PAGE` is an absolute path or a path relative to the current folder. With `bazelisk run //cmd/af-next -- kb check`, a relative `PAGE` or `--root` starts at the folder where you typed the command. The command still reads every page, but compares only those pages with their schemas, and reports only the findings that concern them. A path that matches no page is an error. With no paths, it reports findings on every page, and those include links and relations to a deleted page.

The command also reads the schemas of the knowledge base: the `.cue` files directly in `docs/cue`, and `docs.cue` and `frontmatter.schema.json` in `rules/docs/schemas`. They define the fields and sections of pages and records, and which field holds the status. The check fails if one of the two shared files is missing or if `af` can't compile the schemas. For a mistake in a schema, the diagnostic has the file, line, and column before the reason, unless CUE doesn't say where the mistake is.

The report goes to standard output, with the number of errors, advice, and checked pages. In text, the findings are in groups by page. Output stops at 8,000 bytes, ends after a whole finding, and gives the total number of findings. Use `--all` to see them all. Error diagnostics go to standard error.

## Options

`--root DIR`
: Check an unpacked source tree without Git. This mode also reads files that Git ignores. In a Git checkout, omit this option.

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

All rules give errors, with two exceptions. On a page whose status is `wip`, `page.incomplete` and `section.missing` are only advice, because somebody is still writing it. `path.missing`, `name.missing`, and `test.missing` are advice on such a page too, and on one whose status is `retired` or `deprecated`, because nobody relies on it. On `draft`, approved, and every other page they're errors, so the change that moves code corrects the page. A wrong value or an unknown field on such a page is an error like anywhere else, and so is a missing title or ID. Change the status to `draft` when the page is complete, and the check then insists on every field and section that the type needs.

`fault.wrong-criticality`
: The criticality of a fault isn't its severity times its probability. Correct it, or one of the other two. [Fault pages](../../../../knowledge/processes/fault-management/fault-pages.md#scores) explains the scores.

`id.duplicate`
: More than one page declares the same permanent ID (`x-afakt-id`). The finding shows the path of the other page. Assign a distinct ID to the newer page.

`link.broken`
: A link points to a missing page. Point it to an existing page. The rule checks local page and record links and site routes without a file extension. It ignores headings after `#`. It also ignores links to other sites and to files that aren't pages.

`name.missing`
: A name under `x-afakt-code` isn't in its file as a whole word. For a name with dots, such as `Server.Close`, a search of the file's text for the last part is enough, so a name that only a comment has counts too. Change the entry to the file that has the name now, or remove the name.

`page.bad-outline`
: A heading or block is in the wrong place, or pages with this `type` don't have that section. The finding shows the right order. If more than one section is in the wrong order, only the first gets a finding.

`page.bad-value`
: The value of a field doesn't fit the schema. The finding shows the values that fit, or the pattern or limit in the notation of CUE.

`page.incomplete`
: A field that this type needs isn't there, such as the severity of a fault. Add it.

`page.missing-key`
: The page lacks a field that every page or record needs, such as `type` or `title`, or the status of its type. Add the field.

`page.unknown-key`
: The schema has no such field. Correct its spelling, move it to where it belongs, or remove it.

`page.unknown-type`
: No schema covers the `type` of the page, or the folder of the record. Use one of the types in the finding.

`relation.broken`
: A relation in `x-afakt-relations` references a missing document. Update the relation to point to an existing document.

`path.missing`
: A page or record names code that isn't there, in `x-afakt-paths` or `x-afakt-code`. A folder in `x-afakt-paths` ends in a slash, and has to have a file. Correct the path, or remove the entry.

`relation.undeclared`
: The text of an `Architecture` page links a requirement that no relation in `x-afakt-relations` names, so [`af kb assemble`](af-kb-assemble.1.md) leaves it out. Add the requirement to `describes`. The rule is an error on a `wip` page too, and gives one finding for each requirement.

`relation.loop`
: Following `superseded-by` from a page leads back to it. Point the relation to the page that's current.

`rule.invalid-citation`
: A citation refers to a retired rule or an ID that no readable Rules record declares. Cite a current rule or remove the reference. A retirement finding also gives the location in the retirement list.

  The check reads rule IDs in inline code and in fragments of local links to Rules YAML files or rule topic pages, including their Markdown copies. In Rules text it also reads links to rule IDs in the same topic. It checks Markdown and `.mdx` bodies, titles and descriptions, and prose in Rules records. It doesn't check requirements, needs, constraints, or systems for citations. For inline code, if no rule file has the topic of an ID, it counts the ID as a citation only when its number starts with `0`. It skips ordinary text, path names in inline code, code blocks, raw HTML, hidden markup, declarations, retirement lists, and source comments. A syntax error in a rule file makes link citations of its rules fail, and inline code citations whose number starts with `0` or whose topic another readable rule file defines. Correct the rule file first.

`page.unreadable`
: `af` can't read the file, or the page has no frontmatter or invalid frontmatter, or a record isn't a YAML mapping. Make the file readable, or add or correct the frontmatter.

`section.missing`
: The page lacks a section that its type needs. The finding says where the section belongs. Add it there.

`test.missing`
: A `test` of the form `FILE#NAME`, such as in `x-afakt-tests` or the evidence of a security control, names a file that's gone, or a file that doesn't have the name as a whole word. For `TestA/part`, a part of `TestA`, the command looks for `TestA`. Correct the file and the name, or remove the entry.

`threat.wrong-risk`
: The risk of a threat doesn't follow from its severity and likelihood. Correct it, or one of the other two.

`validation.wrong`
: The validation of a page doesn't fit its status or author. An approved page of the process documentation needs one by an agent that didn't write the page. A page that nobody has approved can't have one.

## JSON output

One object with `schema_version` (`v1`), `pages_checked`, `errors`, `advice`, `findings_shown`, `findings_total`, and `findings`. When the output is cut short, the object also contains a `hint`. The error and advice counts include findings omitted by the output limit. Each finding has a `page`, a `rule`, a `level` (`error` or `advice`), a `key` for a frontmatter field if applicable, a `message`, a `fix`, a `value`, `allowed_values`, and `related` locations. When available, `line`, `column`, and `end` locate the problem, counting from 1. The end position is exclusive. A field that's missing at the top level has line 1 and column 1. An unreadable page without a source position has the same place, with no end position.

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

Output is one JSON object. To check links, relations, IDs, the code and tests that pages name, and rule citations, the hook reads every page on disk in the checkout. Retiring a rule can surface a citation on an unchanged page. Schema checks cover the changed pages.

- The first line has the number of errors that it found on all pages.
- Findings that concern a changed page follow in full, errors before advice.
- After them come the number of errors on other pages, up to 10 of those pages, and the command that shows them. The answer leaves out advice on other pages.
- `no mistakes` means that the changed pages have no errors and no advice, and that the checks across the knowledge base have no errors.
- If the check fails, the text says so and gives the reason. For example, an older `af` may be unable to compile the schemas of a newer checkout.

The text has at most 4,000 bytes. It stops after a whole finding, counts the findings that it leaves out, and also leaves out long paths of pages or of the checkout if they don't fit. The counts include older mistakes, because the command doesn't know which change caused a finding.

### No answer

The answer is `{}` if nothing under `docs/src` in a Git checkout changed. For Antigravity, it's also `{}` if `result` is missing or `error` has text, because `overwriteResult` replaces the tool's output.

The hook ignores an edited schema too. Run `af kb check` then, because a new constraint in `docs/cue` can turn up mistakes on any page.

The command can't see these changes, so no answer comes for them:

- In Codex and Antigravity, a command changes a page and then runs for more than 5 seconds.
- In Claude Code, a shell command fails. Its `PostToolUse` hook doesn't run then.
- A command goes on in the background, or a file keeps an old modification time.
- Code or a test moves or goes away. Run `af kb check` to find the pages that still name it.

The next answer in that checkout counts broken links, broken relations, duplicate IDs, and invalid rule citations from such a change. A command that only reads, within 5 seconds of a change, gets the same answer again.

### Setup

The hook needs `af` on the `PATH` of the harness. Install it from a checkout of `main`:

```sh
mkdir -p ~/.local/bin
bazelisk run --run_under='install -m 0755' //cmd/af -- ~/.local/bin/af
```

Repeat this for each new rule, and when the answer says that `af` can't compile the schemas. An older `af` can say `no mistakes` where CI finds one.

In this repository, `.claude/settings.json`, `.agents/hooks.json`, and `.codex/hooks.json` call the command after each edit and shell command. An edit goes through even if `af` is missing, fails, or takes longer than 15 seconds.

In Codex, status `2` from a hook replaces the result of the edit. A crashed `af` ends with it. The command in `.codex/hooks.json` ends with `|| exit 1`, which turns any failure into status `1`. Don't make this hook asynchronous. Codex can then give the agent the answer after its reply, or not at all.

Codex skips the hook until you trust the project and the hook. Review it with `/hooks`. Do that on each host, and again after the hook changes. In a linked worktree, Codex can read the hook from the main checkout.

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

A page can lack a section that its type needs.

```console
$ af kb check --plain docs/src/content/docs/knowledge/engineering/faults/server-crash.md
1 error and 0 advice on 1 page. Checked 917 pages.
docs/src/content/docs/knowledge/engineering/faults/server-crash.md
  46:1 error section.missing: The section "Prevention" is missing. Put it before "Detection". Add the section.
error: findings: the check found errors
```

Show the findings that concern one page.

```sh
af kb check docs/src/content/docs/manual/explanation/workloads/index.md
```

Build `af` and check one page from `docs/src`.

```sh
bazelisk run //cmd/af-next -- kb check content/docs/manual/explanation/workloads/index.md
```

Answer the hook of an edit that broke a link.

```console
$ echo '{"hook_event_name":"PostToolUse","tool_input":{"file_path":"docs/src/content/docs/a.md"}}' |
    af kb check --format hook
{"hookSpecificOutput":{"additionalContext":"af kb check: 1 error and 0 advice on 1 page. Checked 847 pages.\ndocs/src/content/docs/a.md\n  5:3 error link.broken: Missing document docs/src/content/docs/nope.md. Point the link to an existing page.\nOn pages that didn't change, this covers links, relations, IDs, and rule citations, but not fields and sections.\n","hookEventName":"PostToolUse"}}
```

Answer Antigravity after a command that removed a page. The command's own output, `removed`, stays in front.

```console
$ echo '{"hookEventName":"PostToolUse","cwd":".","toolCall":{"name":"run_command"},"result":"removed"}' |
    af kb check --format hook
{"overwriteResult":"removed\n\naf kb check: no mistakes. Checked the links, relations, IDs, and rule citations of 846 pages, and the fields and sections of the changed ones.\n"}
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
