---
type: CLI Reference
title: af-kb-generate-id(1)
sidebar:
  label: af kb generate-id
description: Print a new ID for a knowledge base record.
tags: [af, cli, docs]
status: stable
updated: "2026-12-25"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-kb-generate-id(1)

## Name

af-kb-generate-id - print a new ID for a knowledge base record

## Synopsis

```text
af kb generate-id [--json | --plain | --format FORMAT]
```

## Description

Print one new permanent ID, for the `x-afakt-id` field of a record or page. The ID is a UUIDv7 in the 26 characters of a [TypeID](https://github.com/jetify-com/typeid), without a prefix. It starts with the time of its creation, so IDs from different milliseconds sort in the order of their creation.

The command doesn't read or write any file, so it works in any folder.

## Options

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

`id`
: The new ID.

## Exit status

`0`
: The command printed an ID.

`1`
: An argument or an option is wrong, or the command couldn't write the ID.

## Examples

Print an ID.

```sh
af kb generate-id
```

Print it as plain text for a script, also when an agent runs the command.

```sh
af kb generate-id --plain
```
