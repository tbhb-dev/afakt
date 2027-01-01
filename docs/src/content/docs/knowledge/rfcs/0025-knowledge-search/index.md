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

Some results drew no citations. At ten results, following more links alongside search found 43 pages. Search alone found 40. The estimated gain ranged from 4 fewer to 11 more, and the effect on finished work remains open.

## Proposal

**Proposed.** `af kb assemble` switches its default from the committed files at `HEAD` to the worktree, including uncommitted edits. It puts binding items and linked pages first, then adds up to five new pages with citations. The caller can raise that limit. The default answer limit is 16,384 bytes of UTF-8 text.

**Proposed.** Search the task text supplied by the caller. The program that writes the brief passes the issue text. Without task text, search uses the titles of the starting pages and the names of changed files. The replay didn't test that fallback.

**Proposed.** Add ranked text search to `af kb query` and introduce `af kb grep` for exact terms or patterns. Each ranked search brings its local text index up to date before answering. If the refresh fails, use grep and say why. Local text search works offline. Save the answer with its sources and omissions.

**Decided.** The first release includes full search and a grep fallback. Later embeddings come from afakt's own service. A program assembles context before a brief or plan.

## Decisions to make

| Choice | Recommendation | Alternative | Strongest reason against the recommendation |
| --- | --- | --- | --- |
| Results | Keep following today's links and add up to five pages. | Add up to ten. | At ten, the replay found 11 more missed pages. |
| Freshness | Refresh the local text index on each search. | Require a prepared index. | The command takes on the cost of refreshing the index. |
| Saved answer | Keep the answer and its sources. | Keep the inputs too. | The saved answer alone can't reproduce a search of earlier uncommitted files. |

**Proposed.** Adopt the [search behavior](retrieval.md). The replay cases also served to choose five, so the comparison in RFC 0039, *Knowledge base evaluations*, can change that limit.

Local text search and `af kb grep` can go out before either follow-up. Search becomes the default in briefs once RFC 0039's check is on `main`. RFC 0040, *Shared knowledge base index*, adds the central index, `af kb index`, and `af kb watch`.
