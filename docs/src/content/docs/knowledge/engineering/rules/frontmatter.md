---
type: Standard
id: frontmatter
practice: software-development
title: Frontmatter reference
description: The frontmatter fields of a Markdown file, their values, and how they map to commit trailers.
status: active
owner: tools
updated: "2026-12-24"
generated:
  - role: generated
    harness: claude-code:2.1.346
    model: anthropic:claude-opus-5-6
    effort: high
    surface: sdk-cli
    session: sha-256-64:4f8049e3233a3764
    at: "2026-12-24T05:39:25Z"
---

# Frontmatter reference

## Purpose

Tools can interpret fields consistently.

## Scope

Markdown in repositories using the OKF checker.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `frontmatter-001` | `must` | Check document metadata against the document schema. | Tools can interpret fields consistently. | Pull request review |

## How it's checked

In an OKF bundle, each Markdown file in the repository starts with a YAML frontmatter block, except the files at the repository root, and agent instruction files (`AGENTS.md`) anywhere, which have none. [frontmatter.schema.json](../../../../../../../rules/docs/schemas/frontmatter.schema.json) is the JSON Schema (draft 2020-12) that defines it, and it rejects any field not listed below. `okf_docs_test` validates the files against it.

### Document fields

| Field | Required | Value |
| --- | --- | --- |
| `type` | yes | One of the types below. |
| `title` | yes | A non-empty string. |
| `description` | yes | A non-empty string, reused as the index entry description. |
| `tags` | except on Standard | A non-empty list of unique lowercase kebab-case strings. |
| `status` | yes | A lifecycle state from the type's allowed set below. |
| `owner` | for Design Draft or Standard | The responsible role as a non-empty string. Optional on other types. |
| `updated` | for Design Draft, Standard, and most docs site pages | The latest update date as `YYYY-MM-DD`. Quote it. Optional on other types outside the docs site. |
| `decisions_open` | no | An integer of zero or more, allowed only on Design Draft. |
| `reviewers` | no | A positive integer for the number of independent reviewers required. Defaults to one and applies only to Design Draft. |
| `parent` | for Design Appendix | A path to a `.md` file relative to the appendix's directory. Exclusive to this type. |
| `practice` | for Standard | The practice that the standard belongs to. |
| `id` | by type | A string matching `^[a-z0-9-]+/[SR]-[0-9]{6}$`, such as `docs/S-000001` or `docs/R-000001`. Required on Spike and Research Report. A Standard instead requires its kebab-case ID. |
| `platform` | no | A non-empty string, allowed only on Spike. |
| `decided` | for Decision Records | The decision date as `YYYY-MM-DD`. Quote it. Other types reject this field. |
| `superseded_by` | no | An integer replacement record number, allowed only on a `Decision Record` with `status: deprecated`. |
| `generated` | no | A non-empty list of contributor entries. |
| `verified` | no | A human sign-off. Only a human adds it. |

The allowed `type` values are `API Reference`, `Agent Instructions`, `Analysis`, `Architecture Overview`, `Backlog`, `Brief`, `Build Reference`, `CLI Reference`, `Changelog`, `Checklist`, `Component Design`, `Component Reference`, `Content Template`, `Data Model`, `Decision Record`, `Design Appendix`, `Design Brainstorm`, `Design Draft`, `Design Inventory`, `Design Note`, `Design Review Template`, `Domain Model`, `Evidence`, `Glossary`, `Host Notes`, `How-to`, `Incident Report`, `Index`, `Note`, `Overview`, `Plan`, `Policy`, `Readme`, `Reference`, `Report`, `Research Report`, `Review Checklist`, `Review Packet`, `Runbook`, `Security Design`, `Specification`, `Spike`, `Spike Candidates`, `Standard`, `Threat Model`, `Validation Report`, and `Writing Checklist`.

The [page and record relations standard](relations.md) defines `x-afakt-relations` for typed links.

The pages in `knowledge/terms/` use two more types, `Term` and `Term Alias`. Their fields are in `docs/cue/term.cue`, and `//docs:cue_test` checks them.

A design's main document uses `Design Draft`. Supporting documents use `Design Appendix` and reference the main document in `parent`.

Choose a value for the required `status` field from the document's type:

| Type | Allowed `status` values |
| --- | --- |
| Design Draft, Design Appendix | `draft`, `decided`, `superseded` |
| Incident Report | `open`, `mitigated`, `resolved` |
| Spike | `not-started`, `started`, `blocked`, `partial`, `complete`, `invalid` |
| Standard | `draft`, `active`, `deprecated` |
| Component Reference | `draft`, `experimental`, `preview`, `stable`, `deprecated` |
| Every other type | `draft`, `stable`, `deprecated` |

### Contributor entries

The `generated` list names the agents behind the latest change to the file. Each commit an agent contributes to replaces the list with the contributors to that commit, so it may name more than one agent but doesn't grow from one commit to the next. The fields mirror the attributes of the `Generated-by` and `Assisted-by` commit trailers (`<Key>: LLM attr=value;...`), so a commit and a doc name an agent the same way. As in a trailer, you omit a field you can't determine and never guess it.

Only the list form is valid. Mappings such as `{by: ...}` and `{by: ..., at: ...}` are invalid.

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

### Verification

`verified` is a mapping with `by` and `at`. The `by` value reads `human:<name>` with a lowercase name, and `at` has the same format as a contributor's. Agents never write it.

### Examples

#### How-to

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

#### Design draft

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

#### Design appendix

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

### Sidebar

The sidebar groups pages by their folders. Set `label`, `order`, `flatten: true` (promote the folder's entries into its parent), or `hidden: true` in a folder's `_sidebar.yaml`. For pages that the site makes from data, set `link: true` in the folder that matches their address. The folder then shows as one link. A page's frontmatter `sidebar` sets its own `label`, `order`, and `hidden`. Folders and pages sort on the same order scale. A decimal, such as `1.5`, puts an entry between two others. On a security page, the order is always the number in its label. Entries without an order follow by name, with an unordered index first. Use `Overview` as the label for section indexes.

### Site indexes

Pages live under `docs/src/content/docs/`. Each directory index, including `architecture/index.md`, uses the same frontmatter as a page. Use `type: Index` and include a title. Standards use `type: Standard` and status `draft`, `active` or `deprecated`.

An `Architecture` page has `x-afakt-architecture-status` instead of `status`. `docs/cue/architecture.cue` defines its fields.

| Value | Meaning |
| --- | --- |
| `wip` | The design still has open decisions. |
| `draft` | The design is settled, but the code may not match it yet. |
| `approved` | A review accepted the page, and it matches the code. |
| `retired` | The page no longer applies. |

Pages with the types Architecture, Process, Procedure, Guide, RFC, RFC Page, and Fault have their date in `generated.at`. Every other page there sets `updated`. The docs build fails without a date. CI runs `//docs:updated_check`, which fails a pull request that changes a page's content unless its date moves past the base's date. A date that already equals the change's day in Coordinated Universal Time (UTC), or the day before, also passes, and no date may be later than the change. A merge group or a push dates the change by its merge commit, so a page that keeps a same-day date fails if the pull request merges two or more days later. A moved page keeps its date, as does a page whose relative or site links only follow files that moved in the same pull request. Site links in frontmatter keep their literal addresses.

## Exceptions

No other exceptions apply.

## Related

[Repository standards](../../../../../rules/engineering/standards.yaml)
