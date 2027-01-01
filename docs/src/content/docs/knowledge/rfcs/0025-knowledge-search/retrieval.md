---
type: RFC Page
title: Search results and replay
description: Describes search inputs, result origins, worktree coverage, fallback, and replay.
x-afakt-id: 01mb75esf4fs5ss2ah923mrs67
x-afakt-relations: {part-of: [index.md]}
generated:
  by: codex/gpt-6
  at: "2027-01-01T22:50:00Z"
tags: [knowledge-base, search, agents]
sidebar: {label: Results, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Search results and replay

## File snapshot

**Proposed.** Resolve one repository and one file snapshot per invocation. On Linux, macOS, and Windows, the worktree view uses the files on disk, including new knowledge pages, edits, renames, and deletions. Include tracked files and new files eligible under the repository's ignore rules. A staged version matters only if its contents are on disk. An explicit commit for assembly uses the tree at that commit. Show the base commit and mark results from local changes. Exclude deleted paths from index results.

**Proposed.** Use repository-relative paths with `/` in results and accept native path separators on input. Preserve Git's path spelling and case. Treat CRLF and LF alike when matching and quoting text, and report one-based line ranges in the selected file. File identities still record the selected version. An edit after the snapshot belongs to the next answer.

**Proposed.** `af kb query` with only field filters keeps path order. With a text clause, filter first and rank the remaining pages by text or, when available, by the merged search rank. A result gives its source, the matched heading or passage, and how it ranked. `af kb grep` scans the same eligible files without an index and gives the path, line, and match for an exact term or pattern. When assembly or query falls back to grep, scan for literal search terms and apply the same scope and filters.

## Assembly results

**Proposed.** Start from the files and IDs that the task names. Match their recorded paths and IDs, follow the existing `describes` and `superseded-by` walk, and show the direct neighbors it includes today. Keep gaps for missing coverage or targets. Body links stay in the cited passages. Formal relations come from `x-afakt-relations`.

**Proposed.** Use the task paths and symbols as search terms. Add seed titles and any query text from the caller. Include names as written and split paths and identifiers into words for matching prose. Search page titles and descriptions, headings, and body text, in that order of weight. Start with local BM25 ranking. After removing pages already found by the walk, append up to 10 distinct pages by permanent ID, or by path where an ID is absent. The caller can lower or raise the cap.

**Proposed.** Keep the answer in this order.

1. **What binds.** Give each item its binding number and quote the applicable fields.
2. **Linked.** List the other items from the walk. For both groups, give the starting point or prior item, the field or relation, and the direction that led to the result.
3. **Found.** Give the matched passage and rank. Mark each hit as text, semantic, or both. A merged result shows the contributing ranks and the merge version. If a later ranking rule uses a relation, give the related binding item.

**Proposed.** Cite a permanent ID when present, a path and a commit or worktree revision, and a heading or line range for each excerpt. Deduplicate before budgeting. Under a size limit, drop the lowest search hits before linked items. If binding excerpts still exceed the limit, keep their IDs and titles and mark the missing excerpts. When even that list exceeds the limit, report a budget failure with the binding references. Record the omitted items and reasons in the manifest and show the omission counts and reasons in the answer.

## Search availability

**Proposed.** Continue to use local text search regardless of embedding coverage. When semantic search runs with partial coverage, report the count of pending sections and use compatible vectors where available. Each vector applies only to the content it represents. If the embedding service or query vector is unavailable or the model revision is incompatible, use text alone and give the reason. When the local text index is missing or stale, use grep against the selected files and label the answer with the fallback and cause. The fallback answer uses those matches and, for assembly, the recorded links. Report server reachability separately from local text and embedding coverage.

## Ranking and presentation

**Proposed.** Begin with text alone and no changes to the relation walk or search ranks. Try reciprocal rank fusion once semantic search is available for comparison. It combines the order of the two lists without assuming their scores have the same scale. Compare with text alone, semantics alone, and a merge that protects exact matches. An embedding trial favored semantics over rank fusion on one model, but judged candidates from embedding retrieval, which could miss text-only matches. Use judgments pooled across methods before choosing a merge. Compare any graph boost, extra walk, or third ranked list with search alone. Try a boost first because it changes the order of existing hits without growing the candidate set.

**Proposed.** Start with a flat answer and one relation step. Use the presentation comparison in RFC 0039 to find out whether a list of items or a view of their connections helps agents finish work, independent of retrieval.

## Manifest and replay

**Proposed.** Store the ordered items, their origins, gaps, omissions, and freshness notes. Identify the request and limits, the exact file snapshot, the assembler and ranking versions, and the model revision and vector inputs when used. Also record missing vectors, any fallback, and the availability of services. Break ranking ties by permanent ID, then path.

**Proposed.** Reading a saved manifest shows the answer as issued. Recomputing requires the same versions and original inputs, including any uncommitted bytes and the query and section vectors used. Use the recorded inputs offline. Exclude vectors that arrived after that run. A run with the same inputs produces the same manifest byte for byte. Report any expired input or unavailable version. Treat the manifest and saved inputs as private when they contain worktree excerpts. Replace obsolete index data when the index format changes. After approval, put the full input list in the architecture page for search. Document the answer in the command reference and the process for knowledge management.
