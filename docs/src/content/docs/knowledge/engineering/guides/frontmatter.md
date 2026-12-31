---
type: Guide
title: Frontmatter reference
description: The frontmatter fields of a Markdown file, their values, and how they map to commit trailers.
x-afakt-id: 01mamewh9af748yxgvawqbt84j
x-afakt-guide-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:01:00Z"
---

# Frontmatter reference

According to the [rule on frontmatter](../../../../../rules/engineering/frontmatter.yaml), metadata has to fit the schema. There are two:

- **The docs site** uses the CUE schemas in [`docs/cue/`](../../../../../../cue/), and `//docs:kb_check_test` applies them. A type from the JSON Schema that has no schema there needs only `type`, `title`, `description`, and `status` for that test.
- **Consuming repositories** use the JSON Schema, which this page describes. The build of the docs site, `//docs:dist`, also applies it to types such as `Reference`, `CLI Reference`, and `Decision Record`, which the build has no schema of its own for. Such a page has to pass both.

A guide, a fault page, or an `Architecture` page of the docs site has `x-afakt-id`, a status key of its own such as `x-afakt-guide-status`, and `generated` as a mapping with `by` and `at`. It doesn't need `tags` or `status`.

In an OKF bundle, each Markdown file in the repository starts with a YAML frontmatter block, except the files at the repository root, and agent instruction files (`AGENTS.md`) anywhere, which have none. [frontmatter.schema.json](../../../../../../../rules/docs/schemas/frontmatter.schema.json) is the JSON Schema (draft 2020-12) that defines it in a consuming repository, and it rejects any field not listed below. `okf_docs_test` validates the files against it.

## Document fields

These are the fields of the JSON Schema.

| Field | Required | Value |
| --- | --- | --- |
| `type` | yes | One of the types below. |
| `title` | yes | A non-empty string. |
| `description` | yes | A non-empty string, reused as the index entry description. |
| `tags` | yes | A non-empty list of unique lowercase kebab-case strings. |
| `status` | yes | A lifecycle state from the type's allowed set below. |
| `owner` | for Design Draft | The responsible role as a non-empty string. Optional on other types. |
| `updated` | for Design Draft | The date when someone wrote the document, as `YYYY-MM-DD`. An edit leaves it alone. Quote it. A page of the docs site needs none, because the site takes the date from Git. |
| `decisions_open` | no | An integer of zero or more, allowed only on Design Draft. |
| `reviewers` | no | A positive integer for the number of independent reviewers required. Defaults to one and applies only to Design Draft. |
| `parent` | for Design Appendix | A path to a `.md` file relative to the appendix's directory. Exclusive to this type. |
| `id` | by type | A string matching `^[a-z0-9-]+/[SR]-[0-9]{6}$`, such as `docs/S-000001` or `docs/R-000001`. Allowed only on Spike and Research Report. |
| `platform` | no | A non-empty string, allowed only on Spike. |
| `decided` | for Decision Records | The decision date as `YYYY-MM-DD`. Quote it. Other types reject this field. |
| `superseded_by` | no | An integer replacement record number, allowed only on a `Decision Record` with `status: deprecated`. |
| `generated` | no | A non-empty list of contributor entries. |
| `verified` | no | A human sign-off. Only a human adds it. |

### Types

Allowed `type` values are `API Reference`, `Agent Instructions`, `Analysis`, `Architecture Overview`, `Backlog`, `Brief`, `Build Reference`, `CLI Reference`, `Changelog`, `Checklist`, `Component Design`, `Component Reference`, `Content Template`, `Data Model`, `Decision Record`, `Design Appendix`, `Design Brainstorm`, `Design Draft`, `Design Inventory`, `Design Note`, `Design Review Template`, `Domain Model`, `Evidence`, `Experience`, `Glossary`, `Host Notes`, `How-to`, `Incident Report`, `Index`, `Note`, `Overview`, `Plan`, `Policy`, `Readme`, `Reference`, `Report`, `Research Report`, `Review Checklist`, `Review Packet`, `Runbook`, `Security Design`, `Specification`, `Spike`, `Spike Candidates`, `Threat Model`, `Validation Report`, and `Writing Checklist`.

The docs site also has types that only `docs/cue/` defines, such as `Guide`, `Fault`, and `Architecture`.

For typed links, the [guide on relations](relations.md) defines `x-afakt-relations`.

Pages in `knowledge/terms/` use two more types, `Term` and `Term Alias`. Their fields are in `docs/cue/term.cue`, and `//docs:kb_check_test` checks them. A `Term` that's also ordinary English takes `x-afakt-everyday-word: true`, so that the docs give its title and synonyms a card only where an author links the term's page. Set it when more than about one use in ten means something else.

A design's main document uses `Design Draft`. Supporting documents use `Design Appendix` and reference the main document in `parent`.

### Status

Choose a value for the required `status` field from the document's type:

| Type | Allowed `status` values |
| --- | --- |
| Design Draft, Design Appendix | `draft`, `decided`, `superseded` |
| Incident Report | `open`, `mitigated`, `resolved` |
| Spike | `not-started`, `started`, `blocked`, `partial`, `complete`, `invalid` |
| Component Reference | `draft`, `experimental`, `preview`, `stable`, `deprecated` |
| Every other type | `draft`, `stable`, `deprecated` |

## Contributor entries

The `generated` list names the agents that wrote the page, so it may name more than one. An edit leaves the list alone, because otherwise two edits of one page conflict. Git has the agents behind each later change, in the trailers of the commits. The fields mirror the attributes of the `Generated-by` and `Assisted-by` commit trailers (`<Key>: LLM attr=value;...`), so a commit and a doc name an agent the same way. As in a trailer, you omit a field you can't determine and never guess it.

In the JSON Schema, only the list form is valid, and mappings such as `{by: ..., at: ...}` are invalid. On the docs site, a type that builds on `#Common` in `docs/cue/`, such as `Guide` or `Fault`, has the mapping instead, and can list these entries in it under `x-afakt-contributors`.

| Field | Required | Value |
| --- | --- | --- |
| `role` | yes | `generated` for `Generated-by`, or `assisted` for `Assisted-by`. |
| `harness` | yes | `claude-code`, `codex`, or `antigravity`, with an optional `:<version>`, such as `claude-code:2.1.316`. |
| `model` | yes | `<provider>:<model-id>`, such as `anthropic:claude-sonnet-5-5`. The providers are `anthropic`, `openai`, and `gcp.gemini`. |
| `at` | yes | A date-time in Coordinated Universal Time with whole seconds and a `Z` suffix, such as `2026-11-02T09:30:00Z`. Quote it. |
| `effort` | no | The harness's reasoning effort in lowercase, such as `high`. |
| `surface` | no | Where the harness ran, as it reported it, such as `cli`. No whitespace, semicolons, or commas. |
| `session` | no | `sha-256-64:` and 16 lowercase hex digits, the hash of the root session ID. |
| `subagent` | no | The same hashed form, for the subagent that did the work. Omitted for the root agent. |

A hashed ID is the leftmost 64 bits of the Secure Hash Algorithm 256 hash of the raw ID, with no secret key. Never write a raw session or subagent ID.

## Verification

In the JSON Schema, `verified` is a mapping with `by` and `at`. The `by` value reads `human:<name>` with a lowercase name, and `at` has the same format as a contributor's. Agents never write it.

## Examples

### How-to

```yaml
---
description: How to run the checks.
generated:
  - role: generated
    harness: claude-code:2.1.316
    model: anthropic:claude-opus-5-5
    effort: high
    session: sha-256-64:3f9a2c8e1b7d4f06
    at: "2026-11-02T09:30:00Z"
status: stable
tags: [checks]
title: Running the checks
type: How-to
verified:
  by: human:tony
  at: "2026-11-02T10:15:00Z"
---
```

### Design draft

```yaml
---
description: Define the frontmatter used by documents.
owner: Documentation maintainer
updated: "2026-11-11"
decisions_open: 0
status: decided
tags: [docs, schema]
title: Document frontmatter design
type: Design Draft
---
```

### Design appendix

```yaml
---
description: List the validation cases for the frontmatter design.
parent: ../frontmatter-design.md
status: draft
tags: [docs, schema]
title: Frontmatter validation cases
type: Design Appendix
---
```

## Sidebar

The sidebar groups pages by their folders. Set `label`, `order`, `flatten: true` (promote the folder's entries into its parent), or `hidden: true` in a folder's `_sidebar.yaml`. For pages that the site makes from data, set `link: true` in the folder that matches their address. The folder then shows as one link. A page's frontmatter `sidebar` sets its own `label`, `order`, and `hidden`. Folders and pages sort on the same order scale. A decimal, such as `1.5`, puts an entry between two others. On a security page, the order is always the number in its label. Entries without an order follow by name, with an unordered index first. Use `Overview` as the label for section indexes. An architecture page's ring comes from its status and has no setting of its own.

## Site indexes

Pages live under `docs/src/content/docs/`. Each directory index, including `architecture/index.md`, uses the same frontmatter as a page. Use `type: Index` and include a title.

An `Architecture` page has `x-afakt-architecture-status` instead of `status`. `docs/cue/architecture.cue` defines its fields.

| Value | Meaning |
| --- | --- |
| `wip` | The design still has open decisions. |
| `draft` | The design has no open decisions, but the code may not match it yet. |
| `approved` | A review accepted the page, and it matches the code. |
| `retired` | The page no longer applies. |

A page with the type Architecture, Process, Procedure, Guide, RFC, Web UI RFC, RFC Page, or Fault has `generated`, which says who wrote it and when. An edit leaves it alone, because otherwise two edits of one page conflict.

## Date of the last change

The published site shows the day of a page's last change below its title. No field sets it: `docs/page-dates.mjs` reads it from Git before the build. Pure moves and the commits in `.git-blame-ignore-revs` don't count. To see the dates in a local build, run `node docs/page-dates.mjs` first.
