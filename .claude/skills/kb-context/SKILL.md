---
name: kb-context
description: Use before you plan or change anything in afakt, to find the rules, requirements, and pages in the knowledge base that bind the work.
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Find what binds a change

Use this before you plan, brief, or change something. Let the command build the reading list instead of picking it from memory. To change a term or a requirement, or to edit an architecture page, use the [kb-write](../kb-write/SKILL.md) skill instead, which sends you back here first.

Where a command starts with `af`, run `bazelisk run //cmd/af-next --` in place of that word.

## Assemble the context

1. Pass each file or folder that you expect to change with its own `--file`, as in `af kb assemble --plain --file internal/modules/knowledge`. With `--plain`, it prints the headings that the next steps name.
2. To start from a page or a record, give its permanent ID with `--id`, but not the ID of one rule, which you can only look up with `af kb query id:go-layout-003`.
3. Read each item under `Binding`. Open each page under `Index` that bears on your work, because the command doesn't quote those.
4. Read `Not covered`, which has the starting points that have no page, or rules alone.

## Find pages and records

`af kb query` lists what matches every filter, such as `af kb query type:Requirement status:approved` or `af kb query code:internal/modules/knowledge`. It cuts a long answer short unless you add `--all`.

## Gaps today

- `af kb assemble` follows front matter alone: relations, and the code and paths that pages name. It leaves out a requirement that a page links in its text and nowhere else, so follow the links in the pages that you open.
- `af kb assemble` reads a commit, `HEAD` unless you pass `--at`, so it doesn't see uncommitted pages.
- To search the text, use `grep -rni "some words" docs/src`, because these commands match fields.
- They can't start from an issue, and they read the knowledge base alone.

The [relations guide](../../../docs/src/content/docs/knowledge/engineering/guides/relations.md) says what each relation means.
