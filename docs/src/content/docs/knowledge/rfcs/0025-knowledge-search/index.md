---
type: RFC
title: Search in the knowledge base
description: Proposes worktree search, citations for results, and offline answers.
x-afakt-id: 01mb75ergdfversmt9bhk7p3ex
x-afakt-label: RFC-0025
x-afakt-rfc-status: draft
generated:
  by: codex/gpt-6
  at: "2027-01-01T22:50:00Z"
tags: [knowledge-base, search, agents]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Search in the knowledge base

## Problem

Today neither `af kb assemble` nor `af kb query` searches headings or prose.

Reviews cited 189 pages that assembly missed across a replay of 71 merged pull requests. For plain full-text ranking, the replay used issue text for 45 changes and pull request titles for the other 26. Paths and symbols stayed out of the search terms. The report is outside this repository.

| Added per change | Missed pages found | Total pages added |
| --- | --- | --- |
| 3 | 23 | 213 |
| 5 | 29 | 355 |
| 10 | 40 | 710 |
| 20 | 57 | 1,420 |

With five results per change, search added 355 pages and recovered 29 that assembly missed. At ten per change, reviews cited none of 629 of the 710 added pages. Following more links alongside ten search results recovered 43 missed pages, compared with 40 from search alone. The estimated gain ranged from 4 fewer to 11 more. The effect on finished work remains open.

## Proposal

**Proposed.** `af kb assemble` switches its default from `HEAD` to the worktree, including uncommitted edits. It keeps every binding and linked item and adds up to five pages. Each match shows its title, path, type, and heading or line range, with a passage of up to 500 bytes. If a caller limits the total answer size, assembly drops search passages first, then search results, then linked items. If binding items alone exceed the limit, assembly reports it and returns them all.

**Proposed.** Search the task text supplied by the caller. The brief writer passes the issue text. Without task text, search uses the titles of the starting pages and names of changed files. With neither source of words, assembly says it searched nothing. The replay used task text only.

**Proposed.** Add ranked text search to `af kb query` and introduce `af kb grep` for exact terms or patterns. Each ranked search brings its local text index up to date before answering. If the refresh fails, use grep and say why. Local text search works offline. Save the answer with its sources and omissions.

**Decided.** The first release includes full search and a grep fallback. Later embeddings come from afakt's own service. A program assembles context before a brief or plan.

## Decisions to make

| Choice | Recommendation | Alternative | Strongest reason against the recommendation |
| --- | --- | --- | --- |
| Results | Keep today's linked items and add up to five pages. | Omit search results or add up to ten. | Reviews cited none of 629 of the 710 pages added at ten per change. Adding ten results recovered 11 more missed pages than adding five. |
| Default files | Search the worktree. | Keep `HEAD` as the default. | The same command can give a different answer a minute later. `--at` still pins a commit. |
| Freshness | Refresh the worktree's private index on each search. | Require a prepared index. | The first search indexes every page. The cost at today's page count is unmeasured. The pull request that adds search reports the time to build the index. |
| Saved answer | Keep the answer and its manifest. | Also keep a copy of the files searched. | Repeating a search of earlier uncommitted files requires their original contents. |

**Proposed.** Adopt the [search behavior](retrieval.md). RFC 0039 (*Knowledge base evaluations*) compares rankings from the base and candidate revisions. The replay cases also served to choose five.

Local text search and `af kb grep` can go out first. Search becomes the default in briefs once the check from RFC 0039 has cases for text search on `main`. RFC 0040, *Shared knowledge base index*, adds notices about newer pages on `main` to the answer. How to combine results by meaning with text results needs a later proposal, once the vectors from RFC 0040 exist.
