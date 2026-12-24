---
type: Standard
id: naming
practice: software-development
title: Naming standard
description: Language-neutral rules for package, field, run, and ref names, including bans on catch-all and coined names.
status: active
owner: tools
updated: "2026-12-24"
generated:
  - role: generated
    harness: codex:0.177.4
    model: openai:gpt-6.3-astra
    effort: low
    surface: exec
    session: sha-256-64:1d3ff632d7f571b2
    at: "2026-12-17T16:16:03Z"
---

# Naming standard

## Purpose

Use this standard to give packages, fields, runs, and refs names that tell a reader what each one is for. Stable rule IDs (`naming-NNN`) let reviews, build briefs, and checks cite the same naming obligation as wording evolves.

## Scope

This standard applies to package, module, library, and Bazel target names, to field names in JSON, TOML, YAML, and frontmatter, to agent run names, and to Git refs in this repository, whatever the language. Language standards add their own spelling rules on top of these.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `naming-001` | `must` | Give a package the name of its subject: what it models or does. | A reader finds code by its subject. | Pull request review |
| `naming-002` | `must` | Don't call a package, module, library, or Bazel target `core`, `shell`, `common`, `util`, `utils`, `helpers`, `misc`, or `shared`. | A catch-all name collects unrelated code because it never says what doesn't belong. | Pull request review (the ban on `core` and `shell` is in `AGENTS.md`) |
| `naming-003` | `must` | Spell a package name in lowercase letters and digits, with the separator its language allows and no other punctuation. | The name works the same in import paths and Bazel labels. | Pull request review |
| `naming-004` | `must` | Name a field in lowercase `snake_case`, as in `schema_version` and `enforced_by`. | One case lets a reader guess a field name without looking it up. | Pull request review |
| `naming-005` | `should` | Keep one field name for one concept across formats, changing only the case convention, as in `run_id` for a field and `AFAKT_RUN_ID` for an environment variable. | A reader can follow a value from a file to a log record to the environment by its name. | Pull request review |
| `naming-006` | `must` | Write a run name in lowercase letters, digits, and hyphens, and give each run a unique name. | A run name is safe in a filename, a Git ref, a command line, and a log, and it identifies one run. | Pull request review |
| `naming-007` | `must` | Use `agent/<run name>` as the Git branch of an agent run, with the run name unchanged. | A reader maps a branch to its run and a run to its branch without a lookup. | Pull request review |
| `naming-008` | `must` | Use a term from the [Terms index](/knowledge/terms/) or ordinary English for a concept, and don't coin a new term for a concept that already has a name. Add each retired coined term to the swap list. | Readers and agents use one word for one concept. A search finds every use. | Pull request review |
| `naming-009` | `should` | Don't put a lifecycle word such as `new`, `old`, `temp`, `final`, or a version suffix in the name of a package, a field, a run, or a ref. | The name remains accurate after the thing it describes changes state. | Pull request review |

## How it's checked

The other rules have no automated check. A reviewer cites the rule ID in a finding.

## Exceptions

This standard has no exceptions.

## Related

- [Standard for writing standards](../../../../../rules/engineering/standards.yaml)
- [Go standard](../../../../../rules/engineering/go.yaml)
- [Human command-line experience](../../../../../rules/design/ux-cli-human.yaml)
- [Repository instructions](../../../../../../../AGENTS.md)
