---
type: RFC
title: Shared knowledge base index
description: Proposes how worktrees reuse the index afakt builds from the default branch.
x-afakt-id: 01mb9qac87em5tvd7q2wyhpkw7
x-afakt-label: RFC-0040
x-afakt-rfc-status: draft
generated: {by: codex/gpt-6.2-sol, at: "2027-01-01T22:52:00Z"}
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Shared knowledge base index

## Problem

An agent needs to see its uncommitted edits in the next knowledge base lookup. Today the knowledge commands in `af` read from the repository. A shared server index would save work across checkouts that contain the same files.

## Proposal

**Decided.** afakt's database stores the central index by repository, and its REST API serves index fragments. On Linux, `afakt-kb` in `internal/modules/knowledge` indexes pushes to `main` from NATS. The operator has already decided that afakt's own service makes embeddings and `afakt-kb` serves them, so this RFC covers their storage and how the service handles uncommitted text.

**Proposed.** Fetch only fragments that match worktree files, including retained fragments from older commits, and parse misses locally. Search covers files on disk, including uncommitted edits. Each answer marks results whose pages the last known `main` changed or removed since the branch split. It gives the count of pages `main` added and names `af kb index status` to list them. If the comparison is unavailable, the answer says so. Index status keeps the full list with paths and titles. An agent can use the indexed commit in that status to read new or updated pages from Git.

This recommendation still changes the operator's direction. Originally, both commands would have fetched the newest central index as their base and applied the worktree overlay. Under this proposal, the worktree determines what `af` fetches and what appears in search, with differences from `main` visible in search answers and index status.

| Example | Newest central base with worktree changes overlaid | Matching entries only | Matching entries with search notices and index status (recommended) |
| --- | --- | --- | --- |
| The branch leaves Setup untouched. `main` adds a prerequisite. | Search returns Setup with the new prerequisite. | Search returns the branch's Setup. | Search returns the branch's Setup marked as changed on `main`. Index status points to the newer revision. |
| `main` adds Troubleshooting after the branch splits. | Search can return Troubleshooting. | The new page is absent. | The search answer reports one added page and names `af kb index status`. Status lists Troubleshooting. |

RFC 0025 builds the local text index and `af kb grep`. This RFC adds the central index, `af kb index` and `af kb watch` with fragment reuse, and vectors. Linux, macOS, and Windows use the same read protocol. [Fragments and worktrees](fragments.md) · [Publishing and embeddings](publishing.md)

The scope is knowledge base pages and records. The fragment key leaves room for source files, and code search would need its own proposal. Ranking and answer presentation have their own proposal.

## Decisions to make

The rollout adds central text reuse first, then vectors once text publication works during a model outage.

| Choice | Recommendation | Alternative | Strongest reason against |
| --- | --- | --- | --- |
| Which entries enter the worktree index? | Match the worktree, mark changed or removed results and count additions in search answers, and list all differences from `main` in index status. | Use matched entries alone, or use the newest central index with branch and disk changes overlaid. | An agent must make a separate Git read to see the text of newer guidance. |
| What makes a fragment reusable? | Keep paths in a manifest. The fragment contains data derived from file bytes and parser kind. | Store a path with each fragment. | Each reader must resolve links after joining the path, and their targets can change on a move. |
| Which text goes into one embedding? | Embed sections so a local edit can reuse unchanged vectors. | Embed whole files. | Splitting can lose context that spans sections and adds storage bookkeeping. |
| How do deletes and renames take effect? | Mark removed paths in each local update and attach renamed paths in the same transaction. | Rebuild the whole local index each time. | Missed file events can leave stale paths until a full scan. |
| When does an update appear? | Publish text and links together, then add vectors as they arrive. | Publish text and vectors together. | The semantic index can be incomplete while the text is current. |
| What does the server keep from uncommitted edits? | Hold the input, any derived hashes, and vectors in request memory and discard them when the request ends. | Keep derived vectors and section IDs in the repository index. | Work on the same edit across checkouts can require repeated inference. |
| How does a client download the index? | Batch fragments so later runs fetch only what they need. | Download one compressed index per commit. | A cold checkout that needs everything makes more requests. |
