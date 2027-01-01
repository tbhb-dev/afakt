---
type: CLI Reference
title: af-kb-assemble(1)
sidebar:
  label: af kb assemble
description: Collect knowledge base records and pages for a change.
tags: [af, cli, docs]
status: stable
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-kb-assemble(1)

## Name

af-kb-assemble - collect knowledge base records and pages for a change

## Synopsis

```text
af kb assemble [--at COMMIT] [--file PATH] [--id ID]
               [--json | --plain | --format FORMAT]
```

## Description

Run this command before writing a plan or brief. Each item appears once, with the first reason that led to it at the selected Git commit. To write pages that match filters whole, use [`af kb export`](af-kb-export.1.md).

Supply the paths the change affects or the permanent IDs of records it concerns. From the matches, assembly follows `describes` and `superseded-by` forward until it has visited every page those relations lead to. Requirements, constraints, security controls, and rule files found so far bind unless retired or deprecated. The starting matches and binding records also contribute their neighbors, one relation in either direction. Those neighbors go into the index.

Repeat the command with the same commit, starting points, and format to get the same bytes.

General rules for code, such as the rules for Go, enter the list only when a relation leads to them. The topic [Changes](../../../../../../rules/engineering/changes.yaml) covers code paths directly.

Read the gaps for starting points with only rules or no coverage, unreadable pages, and missing relation targets. Agents should save the complete list to a file and cite its numbered records in the plan. Give fewer starting points to shorten the list.

## Options

Give at least one `--file` or `--id`. Use paths relative to the current folder or absolute paths under the repository's physical location.

`--file PATH`
: Start from a file or folder, which may be new. A folder also finds the pages and records inside it, and the pages about code below it. Repeat for each one.

`--id ID`
: Start from a permanent ID. Repeat for each ID.

`--at COMMIT`
: Read the knowledge base from this commit. The default is `HEAD`.

`--json`
: Write JSON, the same as `--format json`.

`--plain`
: Write plain text.

`--format FORMAT`
: Write `human`, `plain`, or `json`. Without an output flag, the command uses `AFAKT_OUTPUT` if set, then defaults to JSON for an agent and plain text otherwise.

## Plain output

The numbered items under **Binding** bind this work. The command quotes their text from the repository, and the quotations don't give orders to the reader. **Not covered** lists gaps, and **Index** lists the other pages. An empty section shows `none`.

## JSON output

`schema_version`
: `v1`.

`commit`
: The full Git commit hash.

`binding`, `index`
: Arrays of items in discovery order. Each has `id`, `path`, `type`, `status`, `title`, `description`, and `step`. Binding items also have a `number` such as `K1` and, when present, `lines` with a `key` and `text` for each quotation.

`step`
: Each item's reason for inclusion. `from` gives the starting point, the code below it that the page names, or the referring page. `by` gives the field or relation. `back` is true when the item declares the relation to the page in `from`.

`gaps`
: An array of sentences about coverage and unavailable pages.

## Exit status

`0`
: The command assembled the context. The list may contain gaps.

`1`
: An argument or option is wrong, or the command couldn't read the commit or write the output.

`2`
: Something interrupted the command.

## Examples

Save the context for a proposed file.

```sh
af kb assemble --plain --file internal/app/secrets/creator.go > context.txt
```
