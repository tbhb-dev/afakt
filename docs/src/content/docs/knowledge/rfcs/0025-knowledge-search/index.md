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

Agents planning, building, or reviewing a change use `af kb assemble` to find what binds their work. Today it starts from paths or IDs in one commit and follows recorded relations. `af kb query` filters front matter. Both miss matches in headings and prose.

A replay of 71 merged pull requests counted 189 pages that reviews cited and assembly missed. The misses included 52 gaps in references to changed code and 48 in front matter relations. Another 44 had a link only in prose, 12 sat below a starting folder, and 33 shared only a topic with the change.

Adding up to 10 full-text results per change recovered 40 of the missed pages and added 710 results across the replay. The brief and review for each change together cited some of the results but left 629 without a citation. Search with a longer walk found 43 pages versus 40 for search alone, but the gain of 3 pages was unclear given the interval from 4 fewer to 11 more. The replay counts citations. It leaves the value of the other pages and the effect on finished work open.

## Proposal

An agent asking `af kb assemble` for context gets binding items and linked pages first, then up to 10 new pages with citations. Search includes the agent's uncommitted edits by default. Local text search works offline without a model.

**Decided.** The first release includes full search, with `af kb grep` as the fallback. Embeddings come from afakt's own service. A program assembles context from the task before a brief or plan.

**Decided.** Under the repository-wide `af kb check` work underway, whoever moves a file fixes references in the same change, missing code gives advice on a work in progress or retired page and an error elsewhere, and pages a reviewer used but the brief omitted prompt link suggestions.

**Proposed.** Keep today's relation walk and start with one repository. Cite the source and report the relation or match for each item. Search uses the paths and symbols the task names, seed titles, and any supplied query. Drop the lowest search hits first under a size limit, then linked items. Keep the identity of every binding item and report any omitted items or excerpts.

**Proposed.** Add ranked body-text search to `af kb query` alongside field filters. `af kb grep` scans the selected files for literal terms or a supplied pattern. The worktree view reflects deletions. An explicit commit selects its own files. Relations also work offline. If embeddings are missing or behind, say why or how much is pending. An unusable text index triggers a marked grep answer.

**Proposed.** Start with local full-text search and a flat list that shows each linked item's relation step. Try a versioned merge by rank when evaluating semantic search. Binding and linked items precede the merged hits. Compare rankings from text, meaning, and both, and measure whether graph proximity improves the order or candidate set. Give agents the same pages in different forms to learn whether showing connections helps them finish work.

**Proposed.** Save the ordered answer, origins, gaps, omissions, and the exact input identities in a manifest. Recomputing it requires the same file snapshot, search versions, and recorded model inputs and availability. Readers can inspect the saved answer after replay inputs expire. The manifest and its inputs may contain private worktree text.

## Decisions to make

**Proposed.** Adopt the [search behavior](retrieval.md) detailed in this RFC.

| Choice | Recommendation | Alternative | Strongest reason against the recommendation |
| --- | --- | --- | --- |
| Results to include | Keep the relation walk and append up to 10 unique hits. | Follow more links or raise the cap. | Another hop or more slots can reach useful pages outside that short list. |
| Rank and display | Use text first and keep the relation step. Try rank fusion when testing semantics. | Mix graph candidates in or show the connections as a tree. | The flat answer can hide useful connections, and rank fusion can rank an exact match lower. |
| Freshness | Read the worktree and label reduced coverage or grep fallback. | Require a complete index for a pinned commit. | A partly embedded or grep answer can rank the same task differently. |
| Repeatability | Keep the answer and pin the inputs for recomputation. | Save only the result. | Keeping input bytes costs space and can keep copies of private edits. |
| Build order | Build local text first and gate rollout with the harness. | Wait for the shared index and model. | Building locally first may require changes when shared data arrives. |

**Proposed.** Build local full-text search in parallel with RFC 0039 (Knowledge search evaluation harness). Use the replay baseline from that RFC before enabling text search by default, and its ranking and agent comparisons before enabling semantic search or changing graph behavior. Shared index reuse and semantic search await RFC 0040 (Shared knowledge index) and compatible embeddings.
