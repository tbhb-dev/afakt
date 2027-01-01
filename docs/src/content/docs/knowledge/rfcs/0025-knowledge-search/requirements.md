---
type: RFC Page
title: Draft requirements for knowledge search
description: Proposes the knowledge base system and requirements for finding and freshness.
x-afakt-id: 01mb799kxse08v0nqjwxt6pnq3
x-afakt-relations: {part-of: [index.md]}
generated:
  by: codex/gpt-6
  at: "2027-01-01T22:50:00Z"
tags: [knowledge-base, search, requirements]
sidebar: {label: Draft requirements, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Draft requirements for knowledge search

**Proposed.** The system is **knowledge base**, a child of afakt. It keeps pages, records, and their links to code, and helps callers find the material that applies to a task. After approval, review the draft requirements as records.

## Finding

**Proposed.**

| Draft requirement | What shows it |
| --- | --- |
| Assembly must identify every binding item reached from the requested files or records by its relation walk. | A fixture with binding and linked items returns each binding ID, including under a tight size limit. |
| Assembly must append up to the requested number of distinct search hits after the linked items. | A fixture with duplicates across the walk and search returns unique items within the cap. |
| A search answer must cite the source and retrieval reason for each result. | Results identify their file version, relation or match, and the location of each excerpt. |
| Assembly must record the identity and reason for each item it omits to meet a limit. | A budget fixture drops search hits before linked material and reports the omissions. |
| Assembly must produce the same manifest from the same recorded inputs. | Recomputing from the retained snapshot and search inputs yields identical bytes. The error identifies any missing input. |

## Freshness

**Proposed.**

| Draft requirement | What shows it |
| --- | --- |
| Search must use the selected file snapshot, including uncommitted changes when the caller selects the worktree. | On Linux, macOS, and Windows, additions, edits, renames, and deletions show in a worktree answer. A pinned answer reflects the chosen commit. |
| Search must report reduced embedding coverage and answer using local text when the embedding service is unavailable. | With pending vectors, the answer reports the pending count. With the service or query vector unavailable, it gives the reason and returns local matches. |
| Search must use the grep fallback when the local text index lacks current data for the selected snapshot. | With an absent or stale text index, the answer reports the fallback and reflects the selected files. |
