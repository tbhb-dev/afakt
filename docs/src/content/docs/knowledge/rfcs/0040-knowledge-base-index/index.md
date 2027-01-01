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

An agent needs to see its uncommitted edits in the next knowledge base lookup. Today the knowledge commands in `af` read from the repository and have no shared server index. Each worktree repeats work on files it shares with other checkouts. A shared index can save that work, but its choice of files also determines whether an agent sees the text on its branch or text from elsewhere.

## Proposal

**Decided.** afakt's database stores the central index. Every entry belongs to a repository. The REST API serves index fragments. Bazel caching and its protocol are outside this design. On Linux, `afakt-kb` in `internal/modules/knowledge` indexes pushes to `main` from NATS and serves embeddings for queries and local indexing through afakt's server. Only that server calls the inference server through its model APIs. The embedding VM has an 8 GB RAM limit and no GPU use limit. The operator directed `af kb index` and `af kb watch` to fetch the newest central index first and overlay the worktree.

**Proposed.** Use the newest central manifest to check freshness. Fetch only fragments whose Git blob ID and parser match a file in the worktree, including retained fragments from older commits. Parse misses locally. The worktree supplies paths and resolves links after the join. This recommendation changes the operator's direction about what to fetch and what enters the index. Both commands still contact the server before applying local changes.

**Proposed.** These examples compare that recommendation with fetching the latest central index as the base and applying branch changes since the merge base plus edits on disk.

| Example | Recommended worktree view | Alternative with the newest central base |
| --- | --- | --- |
| A week-old branch leaves a setup page untouched. On `main`, that page gained a prerequisite. | The agent sees the older setup page with a note that `main` changed it. | The agent sees the new prerequisite, even though the branch's setup instructions lack it. |
| `main` adds a troubleshooting page after the branch splits. | The page stays outside the index. | The agent sees the new page and can follow advice available only on `main`. |

**Proposed.** Use one service for the index and the daemon that publishes it. That daemon publishes the contents of `main` for the worktree to reuse. The read protocol works the same on Linux, macOS, and Windows. [Fragments and worktrees](fragments.md) · [Publishing and embeddings](publishing.md)

Ranking and answer presentation have their own proposal.

## Decisions to make

**Proposed.** Approve the shared index with the choices below. The rollout starts with local text, adds central reuse, then adds embeddings after text publication works during a model outage.

| Choice | Recommendation | Alternative | Strongest reason against |
| --- | --- | --- | --- |
| Which entries enter the worktree index? | Match the worktree by blob ID and flag newer versions on `main`. The agent can verify each page in its checkout. | Overlay branch and disk changes on the newest central index. | New guidance or an entirely new page on `main` may matter before the branch updates. |
| What makes a fragment reusable? | Keep paths in a manifest. The fragment contains data derived from file bytes and parser kind. | Store a path with each fragment. | Each reader must resolve links after joining the path, and their targets can change on a move. |
| Which text goes into one embedding? | Embed sections so a local edit can reuse unchanged vectors. | Embed whole files. | Splitting can lose context that spans sections and adds storage bookkeeping. |
| How do deletes and renames take effect? | Mark removed paths in each local update and attach renamed paths in the same transaction. | Rebuild the whole local index each time. | Missed file events can leave stale paths until a full scan. |
| When does an update appear? | Publish text and links together, then add vectors as they arrive. | Publish text and vectors together. | The semantic index can be incomplete while the text is current. |
| What does the server keep from uncommitted edits? | Keep input and vectors in request memory until completion or a 30-second deadline. Return vectors to the caller and persist only operational metadata for 14 days. Only authorized request handlers and inference handle the text. | Keep derived vectors and section IDs in the repository index for 14 days. | Work on the same private edit across checkouts can require repeated inference. |
| How does a client download the index? | Batch fragments so later runs fetch only what they need. | Download one compressed index per commit. | A cold checkout that needs everything makes more requests. |
