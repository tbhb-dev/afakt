---
type: CLI Reference
title: af-kb-query(1)
sidebar:
  label: af kb query
description: Find knowledge base pages and records by their fields.
tags: [af, cli, docs]
status: stable
updated: "2026-12-25"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-kb-query(1)

## Name

af-kb-query - find knowledge base pages and records by their fields

## Synopsis

```text
af kb query [--root DIR] [--all]
            [--json | --plain | --format FORMAT] [NAME:VALUE...]
```

## Description

List the pages and records that match every filter, in any folder. Without a filter, the command lists every page and record. It reads the files on disk and compares their fields, not their text.

The command also reads the schemas of the knowledge base, like [`af kb check`](af-kb-check.1.md), and fails if they're missing, if it can't compile them, or if they declare a relation with the name of another filter.

With `bazelisk run //cmd/af-next -- kb query`, the command searches the checkout where you typed it. A relative `--root` or path in a filter starts at that folder.

A result starts with the title. Below it are the type, status, and permanent ID, then the path, and any description. Results are in the order of their paths.

The files of requirements, constraints, and needs hold the parts of a sentence. The command builds the same sentence as the docs site:

- A requirement or a constraint has no title, so its sentence is the title.
- A need has a title, so its sentence is the description.

Any other file without a title shows its path as the title.

The words between the parts come from `docs/src/records/texts.json`. Without that file, requirements and constraints show their path as the title, and needs have no description. If the file isn't valid JSON, the command fails and names it.

A result that `id` found by a rule has one more line, with the rule. For an active rule, it has the ID, `active`, the level, and the text. For a retired rule, which has no text any more, it has only the ID and `retired`. The path above that line is the file that lists it.

If nothing matches, the command still succeeds. It then prints a line for each filter that matches no file even alone, which often points to a typing mistake. The exception is `without`, because every file having a value for a field is fine. When each filter matches some files, but they have none in common, the output has only the number of results.

The output lists unreadable files apart from the results, because filters skip them. Run [`af kb check`](af-kb-check.1.md) to see what's wrong with them.

Output stops at 8,000 bytes, ends after a whole result, and gives the total number of results. Add a filter to narrow them, or use `--all` to see them all. Error diagnostics go to standard error.

To collect the records and related pages for a plan at a fixed commit, use [`af kb assemble`](af-kb-assemble.1.md). To write matching files whole, with their text, use [`af kb export`](af-kb-export.1.md).

## Filters

The first colon ends the name, so a value can contain colons. A value has to be the same as in the file, including uppercase and lowercase letters.

`type:VALUE`
: Files of this type, such as `Policy` or `Requirement`. Use it once.

`status:VALUE`
: Files with this status, such as `draft` or `approved`. Use it once.

`id:VALUE`
: Files with this permanent ID (`x-afakt-id`), and the file of a topic with a rule of this ID, such as `go-layout-003`. The rule is one under `x-afakt-rules` or `x-afakt-retired-rules`, and a file whose status is `retired` has only retired ones. Use it once.

`tag:VALUE`
: Files with this tag. With more than one `tag` filter, a file needs all the tags.

`folder:PATH`
: Files in this folder, at any depth. With more than one `folder` filter, a file has to be in each one. A folder that doesn't exist is an error.

`code:PATH`
: Pages and records that name this file or folder of code. An entry of `x-afakt-paths` is a file, or a folder with everything below it. An entry of `x-afakt-code` is a file. A folder also finds the pages that name code below it. The path needn't exist, so a file that you plan to add finds the pages of its folder. With more than one `code` filter, a file needs each one.

`RELATION:TARGET`
: Files that name this target in a relation, such as `part-of` or `explained-by`. Every relation that the schemas declare is a filter, even if no file uses it yet. Any other relation that a file uses is one too, unless it has the name of another filter here. With more than one, a file needs each one.

`field.KEY:VALUE`
: Files with this value in the front matter field `KEY`. `KEY` has a dot before each nested name, such as `field.x-afakt-ears.system:supervisor`. In a list, the rest of `KEY` applies to each element, so `field.x-afakt-code.file:PATH` looks at the file of every entry. A string has to be equal, and the filter compares a path or a link as written. A number compares as JSON writes it, such as `6.15`, `1000000` for `1000000.0`, and `1e-7`, and a boolean is `true` or `false`. With more than one `field` filter, a file needs each one. A field in which no file has a value to compare is an error, because it's often a typing mistake. A mapping, an empty list, and `null` have no such value. A field that has only empty strings or `.nan` never matches, but that isn't an error.

`without:KEY`
: Files where this top-level field is missing or empty. With more than one `without` filter, all the fields have to be. A field that no file has is an error, because it's often a typing mistake.

A `PATH` is absolute or relative to the current folder, and has to be inside the repository or the `--root` folder. A `TARGET` is one of these, and the first that fits counts:

1. An address that starts with `https://`, written as in the file.
2. A permanent ID. If two files share it, the filter finds the files that name either one.
3. The path of a page or record.
4. The path of a folder, which means the `index.md` in it.

A `TARGET` that's neither an address nor a readable page or record is an error.

A type can keep its status in a field of its own, such as `x-afakt-procedure-status` for a procedure. The schema of the type says which field, and the `status` filter always looks at that one. A file has no status if its schema has no field for it, or if the field is empty.

`without` shows only that a field is missing. For example, `without:x-afakt-tests` finds files that don't list a test. It can't tell whether a test exists.

## Options

`--root DIR`
: Search an unpacked source tree without Git. This mode also reads files that Git ignores. In a Git checkout, omit this option.

`--all`
: Show every result, without the output limit.

`--json`
: Write JSON, the same as `--format json`.

`--plain`
: Write plain text.

`--format FORMAT`
: Write `human`, `plain`, or `json`. Without one of these options, `AFAKT_OUTPUT` sets the format. Without that, the format is `json` for an agent, which `AI_AGENT`, `CLAUDECODE`, or `CODEX_THREAD_ID` marks, and `plain` otherwise, even in a terminal.

## JSON output

One object with these fields:

`schema_version`
: `v1`.

`files_read`
: The number of files that the filters looked at, without the unreadable ones.

`results_total`, `results_shown`
: The number of matching files, and the number of them in `results`.

`hint`
: How to see the rest. Only an output that the limit cut has this field.

`unmatched_filters`
: The filters that match no file even alone, if there are no results. `without` is never one of them.

`unreadable_total`, `unreadable`
: The number of unreadable files, and their paths. The limit can cut these paths too.

`results`
: The matching files, each with `id`, `path`, `type`, `status`, `title`, and `description`. The title and description can be a sentence or a path, as in the text output. A field without a value is `""`.

A result that `id` found by a rule also has `rule`, with the rule's `id` and its `state`, which is `active` or `retired`. An active rule also has `level` and `text`. No other result has `rule`.

## Exit status

`0`
: The search worked, even if it found nothing.

`1`
: A filter or an option is wrong, or `af` couldn't load the files. The diagnostic for an unknown filter lists the names that exist, including every relation. Any front matter field also works, with `field.KEY`.

`2`
: Something interrupted the search, such as Ctrl+C.

## Examples

List every policy.

```console
$ af kb query type:Policy
1 result. Read 928 files.
Constitution of the factory
  Policy, draft, no ID
  docs/src/content/docs/knowledge/policies/factory-constitution.md
  The full text of the factory constitution, from the Laws to the rules for reading it.
```

Read one rule.

```sh
af kb query id:go-layout-003
```

Search for a type that no file has.

```console
$ af kb query type:Polcy
0 results. Read 928 files.
No file has type:Polcy.
```

Look for approved procedures.

```sh
af kb query type:Procedure status:approved
```

Find what belongs to the process for faults.

```sh
af kb query part-of:docs/src/content/docs/knowledge/processes/fault-management
```

Find the threats with a high risk.

```sh
af kb query type:Threat field.x-afakt-threat-risk:high
```

See which faults don't list a test.

```sh
af kb query type:Fault without:x-afakt-tests
```

List the reference pages about `af` as JSON.

```sh
af kb query --json 'type:CLI Reference' tag:af
```
