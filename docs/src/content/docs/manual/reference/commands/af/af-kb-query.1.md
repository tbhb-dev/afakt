---
type: CLI Reference
title: af-kb-query(1)
sidebar:
  label: af kb query
description: Find knowledge base pages and records by their fields.
tags: [af, cli, docs]
status: stable
updated: "2026-12-24"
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

The command also reads the schemas of the knowledge base, like [`af kb check`](af-kb-check.1.md), and fails if they're missing or it can't compile them.

With `bazelisk run //cmd/af -- kb query`, the command searches the checkout where you typed it. A relative `--root` or path in a filter starts at that folder.

A result starts with the title. Below it are the type and permanent ID, the path, and any description. Results are in the order of their paths.

The files of requirements, constraints, and needs hold the parts of a sentence. The command builds the same sentence as the docs site:

- A requirement or a constraint has no title, so its sentence is the title.
- A need has a title, so its sentence is the description.

Any other file without a title shows its path as the title.

If nothing matches, the command still succeeds. It then prints a line for each filter that matches no file even alone, which often points to a typing mistake.

The output lists unreadable files apart from the results, because filters skip them. Run [`af kb check`](af-kb-check.1.md) to see what's wrong with them.

Output stops at 8,000 bytes, ends after a whole result, and gives the total number of results. Add a filter to narrow them, or use `--all` to see them all. Error diagnostics go to standard error.

## Filters

The first colon ends the name, so a value can contain colons. A value has to be the same as in the file, including uppercase and lowercase letters.

`type:VALUE`
: Files of this type, such as `Policy` or `Requirement`. Use it once.

`id:VALUE`
: Files with this permanent ID (`x-afakt-id`). Use it once.

`tag:VALUE`
: Files with this tag. With more than one `tag` filter, a file needs all the tags.

`folder:PATH`
: Files in this folder, at any depth. With more than one `folder` filter, a file has to be in each one.

`RELATION:TARGET`
: Files that name this target in a relation, such as `part-of` or `explained-by`. Every relation that a file uses is a filter, unless it has the name of another filter here. With more than one, a file needs each one.

`without:KEY`
: Files where this top-level field is missing or empty. With more than one `without` filter, all the fields have to be. A field that no file has is an error, because it's often a typing mistake. If every file has a value for it, the output says only that there are no results.

A `PATH` is absolute or relative to the current folder, and has to be inside the repository or the `--root` folder. A `TARGET` is one of these, and the first that fits counts:

1. An address that starts with `https://`, written as in the file.
2. A permanent ID. If two files share it, the filter finds the files that name either one.
3. The path of a page or record.
4. The path of a folder, which means the `index.md` in it.

A `TARGET` that's neither an address nor an existing page or record is an error.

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
: The filters that match no file even alone, if there are no results.

`unreadable_total`, `unreadable`
: The number of unreadable files, and their paths. The limit can cut these paths too.

`results`
: The matching files, each with `id`, `path`, `type`, `title`, and `description`. The title and description can be a sentence or a path, as in the text output. A field without a value is `""`.

## Exit status

`0`
: The search worked, even if it found nothing.

`1`
: A filter or an option is wrong, or `af` couldn't load the files. The diagnostic for an unknown filter lists the names that exist, including the relations that files use.

`2`
: Something interrupted the search, such as Ctrl+C.

## Examples

List every policy.

```console
$ af kb query type:Policy
1 result. Read 921 files.
Constitution of the factory
  Policy, no ID
  docs/src/content/docs/knowledge/policies/factory-constitution.md
  The full text of the factory constitution, from the Laws to the rules for reading it.
```

Search for a type that no file has.

```console
$ af kb query type:Polcy
0 results. Read 921 files.
No file has type:Polcy.
```

List what belongs to the process for faults.

```sh
af kb query part-of:docs/src/content/docs/knowledge/processes/fault-management
```

List the faults that don't list a test.

```sh
af kb query type:Fault without:x-afakt-tests
```

List the reference pages about `af` as JSON.

```sh
af kb query --json 'type:CLI Reference' tag:af
```
