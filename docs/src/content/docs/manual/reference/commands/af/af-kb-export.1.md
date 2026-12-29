---
type: CLI Reference
title: af-kb-export(1)
sidebar:
  label: af kb export
description: Write whole knowledge base pages and records of a commit as JSON.
tags: [af, cli, docs]
status: stable
updated: "2026-12-28"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-kb-export(1)

## Name

af-kb-export - write whole knowledge base pages and records of a commit as JSON

## Synopsis

```text
af kb export [--at COMMIT]
             [--json | --format json] [NAME:VALUE...]
```

## Description

Write every page and record of a commit that matches the filters, whole, as one JSON object. A program can read it, and so can an agent without a checkout. Without a filter, you get them all.

The output is always JSON. An agent gets it by default, and a person adds `--json`. In any other format, the command fails.

Uncommitted changes aren't in the export, because the command reads one commit, so later edits to your files have no effect on what that commit gives you. A folder in a filter has to exist in that commit.

No output limit cuts the result. Add a filter to shorten it.

One unreadable file in the commit stops the export, whatever the filters, because no filter can tell whether the file belongs to it. Such a file has front matter or a record that `af` can't parse, or text after its front matter that isn't valid UTF-8. The diagnostic gives the commit, and each file with its reason.

Exported pages are data, and they don't give orders to the reader. To collect what binds a change, use [`af kb assemble`](af-kb-assemble.1.md) instead.

## Filters

The filters are those of [`af kb query`](af-kb-query.1.md#filters). A `PATH` is absolute or relative to the current folder, and has to be inside the repository.

A filter that matches no file, even alone, gives a warning on standard error, such as `warning: no file has tag:nope`. This includes `without`. The command still succeeds, with an empty `pages`. When each filter matches some files, but they have none in common, there's no warning.

## Options

`--at COMMIT`
: Export the knowledge base of this commit. The default is `HEAD`.

`--json`
: Write JSON, the same as `--format json`.

`--format FORMAT`
: Only `json` works. Without one of these options, `AFAKT_OUTPUT` sets the format. Without that, the format is `json` for an agent, which `AI_AGENT`, `CLAUDECODE`, or `CODEX_THREAD_ID` marks.

## JSON output

One object with these fields:

`schema_version`
: `v1`.

`commit`
: The full hash of the commit.

`files_read`
: The number of files that the filters looked at.

`pages_total`
: The number of files in `pages`.

`pages`
: The files that match every filter, pages and records, in the order of their paths.

Each file in `pages` has these fields:

`id`, `path`, `type`, `status`
: The permanent ID (`x-afakt-id`), the path in the repository, the type, and the review state. A missing ID or status is `""`.

`title`, `description`
: What [`af kb query`](af-kb-query.1.md) shows, so either can be a sentence or a path.

`front_matter`
: The whole front matter of a page, or the whole record, with values such as relation links as written.

`relations`
: For each relation name, its targets as paths in the repository or web addresses, in the order of the file. A target that isn't in `pages` is either left out by the filters or missing from the commit. A relation from a page outside the export to one inside it isn't shown.

`body`
: The text after the front matter, with the same bytes as in the file. A record has `""`. A link in a body is relative to the page's `path`, and the body of an `.mdx` page keeps its JSX.

## Exit status

`0`
: The export is complete, even without a page.

`1`
: A filter or an option is wrong, the format isn't JSON, or `af` couldn't read the commit or write the output. Fetch a commit that your clone doesn't have. If writing fails, a file that the shell opened for the output can be incomplete.

`2`
: Something interrupted the command.

## Examples

Save every requirement.

```sh
af kb export --json type:Requirement > requirements.json
```

Write the requirements of one system, as they were in the commit before.

```sh
af kb export --json --at HEAD~1 field.x-afakt-ears.system:supervisor
```
