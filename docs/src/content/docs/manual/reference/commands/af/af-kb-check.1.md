---
type: CLI Reference
title: af-kb-check(1)
sidebar:
  label: af kb check
description: Find mistakes in knowledge base pages.
tags: [af, cli, docs]
status: stable
updated: "2026-12-23"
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
```

## Description

Run `bazel test //docs:kb_check_test` to check the knowledge base. Findings appear in the test log.

Use the direct command to check the repository's knowledge base pages and records. It reports mistakes with their location, severity, rule name, and guidance for fixing them. By default it reads the files on disk.

Each `PAGE` is an absolute path or a path relative to the current folder. The command still checks every page, then reports only the findings that concern those pages. A path without a page in the current or base view is an error. With no paths, it reports findings on every page.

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

## Exit status

`0`
: No error findings. There may be advice.

`1`
: The report contains errors, or the check failed. Read the findings or the diagnostic to see what to fix.

`2`
: Something interrupted the check, such as Ctrl+C.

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

Check what's staged for the next commit.

```sh
af kb check --staged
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
