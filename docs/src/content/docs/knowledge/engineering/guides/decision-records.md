---
type: Guide
title: Decision records
description: Where decision records live, their names and frontmatter, and what the check enforces.
x-afakt-id: 01mamewh8sfxk85my0cq9r8sbx
x-afakt-guide-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T17:18:00Z"
---

# Decision records

The [decision records rule](../../../../../rules/engineering/decision-records.yaml) gives each decision its own number. This page describes the folder and the content of the records, and what the checker looks at. afakt has no records yet.

Decision records describe a choice and its consequences in the repository's OKF docs bundle.

## Location and naming

Store records at `docs/src/content/docs/decisions/NNNN-<slug>.md`. Use four digits for the number, including `0000`. A slug uses lowercase letters and digits, with single hyphens between words. Filenames match `^\d{4}-[a-z0-9]+(-[a-z0-9]+)*\.md$`.

Keep each merged file's name. If main contains a duplicate number, renumber the later record in a new commit. Only this fix-forward renumber changes a merged filename.

Give the index frontmatter with `type: Index` and a title. Append each record's index entry at the end of `docs/src/content/docs/decisions/index.md`. This makes two pull requests that add a record conflict on the index. Before merging, the later pull request renumbers its record.

## Body

The title states the decision. Use these sections in order:

- `Context`: describe the problem and the constraints on the choice.
- `Decision`: state the choice in the present tense. Name nobody and quote nobody.
- `Options considered` (optional): describe the alternatives and why they don't fit.
- `Consequences`: describe the effects and tradeoffs of the choice.

## Checks

`decision_records_test` checks the filename pattern, unique numbers, and replacement references. It scans only the directory's immediate children and rejects subdirectories and non-Markdown files. It exempts `index.md` and `AGENTS.md` from the record checks. A missing directory passes.

For each file with a valid record name, `superseded_by`, when present, references an existing record number in the same directory. The check compares the integer to the four-digit filename number as an integer. A record can't name itself. These failures read `<path>: superseded_by <N> names no record` and `<path>: superseded_by names itself`.

The check skips frontmatter it can't read. `okf_docs_test` validates frontmatter against the schema, including field types. The schema allows `superseded_by` only on deprecated records.

In a consumer that declares both targets, run `bazel test //:decision_records_test //:okf_docs_test` to check records and frontmatter.

## Frontmatter

Use the [document fields](frontmatter.md) with `type: Decision Record`. The required `decided` field is the decision date in `YYYY-MM-DD` form. Quote it. Only Decision Records accept `decided` and `superseded_by`.

```yaml
---
type: Decision Record
title: Use numbered decision records
description: Record repository decisions in the docs bundle.
tags: [decisions, docs]
status: stable
decided: "2026-11-09"
# superseded_by: 2  # Optional; allowed only with status: deprecated.
generated:
  - role: generated
    harness: codex
    model: openai:gpt-6.1-sol
    at: "2026-11-10T03:30:00Z"
---
```

Set each `generated` entry from its contributor's identity and the time when it wrote the record. A later edit leaves the entries alone.

| Record | `status` | `superseded_by` |
| --- | --- | --- |
| In force | `stable` | Absent. |
| Superseded or withdrawn | `deprecated` | Superseded: the integer number of the replacement record. Withdrawn: absent. |

A repository without a docs bundle creates it (index and schemas) with its first record and copies the [frontmatter schema](../../../../../../../rules/docs/schemas/frontmatter.schema.json) then.
