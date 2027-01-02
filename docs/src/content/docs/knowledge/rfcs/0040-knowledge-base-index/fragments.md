---
type: RFC Page
title: Fragments and worktrees
description: Defines fragment identity, repository access, and how local indexes follow worktree changes.
x-afakt-id: 01mb9qac8cfsvsv7hmtqzf4ypk
x-afakt-relations: {part-of: [index.md]}
generated: {by: codex/gpt-6.2-sol, at: "2027-01-01T22:52:00Z"}
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Fragments and worktrees

## Fragment identity

**Proposed.** One fragment covers one page or record. Within a repository, a client can reuse a fragment across paths when both the Git blob and the parser match.

| Part | Identity or contents |
| --- | --- |
| Fragment key | Repository ID, Git blob ID, parser kind, and indexer revision. Parser kind comes from the repository path's file type. The revision identifies the parser, section splitter, and stored format. |
| File facts | Knowledge metadata, title, and permanent ID where present. |
| Sections | Ordered sections with text, byte spans, line ranges, and an ID derived from the section heading and the exact embedding input. |
| Links | Declared relations and link targets as written. Resolve relative targets when a manifest or worktree gives the fragment a path. |
| Section vectors | References by repository, section ID, and embedding recipe. The recipe identifies the model revision, dimensions, query and document instructions, and section splitting. A client accepts vectors only for its active recipe. |
| Commit manifest | A separate mapping from repository paths to fragment keys and titles at one indexed commit. A rename can reuse a fragment when its bytes and parser stay the same. |

Compute the on-disk file's blob ID with the repository's Git object format and clean conversion. The file is unchanged if the ID matches the staged blob ID. On Windows too, apply Git attributes using the tracked spelling and a repository-relative path with forward slashes, so CRLF in a normalized checkout file produces the same ID as LF in Git. Parse the canonical text and use it for offsets. Refer to the checkout by line number. If Git's clean conversion is unavailable for a file, parse it locally and skip central reuse for it.

On a format or recipe change, rebuild from source and remove retired rows and local derived data. Keep one active format in the code, tests, docs, and stand-ins. If a client can't use the server's current format, it can still parse its worktree from source.

## REST API

**Proposed.** Before touching any index or vector storage, the server authenticates each caller on its API listener and checks repository read access with Cedar. An unknown repository and a denied read receive the same refusal. The status, manifest, fragment, and vector queries all use the authorized repository ID. Only the daemon can publish central entries. A fragment's blob ID confers no access by itself.

`af` uses the Git remote configured for the worktree's `main`, or `origin` if none is set. It normalizes that remote's fetch URL and matches it to an authorized repository's forge address on the server to get its ID. If the match is missing or ambiguous, index locally.

| Route | Purpose | Access check |
| --- | --- | --- |
| `GET /api/v1/knowledge/repositories/{repositoryID}/index-status` | Get the newest published text commit, active format and embedding recipe, and vector lag. | Repository read before reading status. |
| `GET /api/v1/knowledge/repositories/{repositoryID}/files` | Read the manifest in path order for the commit named in the request. The response returns a cursor bound to that commit and the last path when more entries remain. Each later request sends the same commit and the cursor. Success is HTTP 200 with a required, non-null JSON `files` array, including `[]` for an empty result. | Repository read before opening the manifest. |
| `POST /api/v1/knowledge/repositories/{repositoryID}/fragments/fetch` | Fetch bounded batches of text fragments and matching vectors. A final record identifies missing entries and confirms the batch completed. | Repository read before looking up any key in the batch. |
| `POST /api/v1/embeddings` | Recommended route for embedding a query or sections on `afakt-server`. The JSON body requires `repositoryID`. | Check read access to `repositoryID` and permission to call the model API before inference. |

Keep the index routes in `api/knowledge/v1`. If a pinned manifest expires, restart from fresh status. Bound batch size, decompressed bytes, and request time. Check returned keys and recipes, and on a sample compare the canonical fragment data byte for byte with a fresh parse of the matching Git blob. On a mismatch, discard the batch and parse locally. Keep CI's knowledge checks independent of shared fragments.

## Local worktree updates

**Proposed.** Both commands start by fetching index status and the newest published manifest. Fetch the manifest's indexed commit by ID from the worktree's Git remote. Fetch Git objects without updating refs, branches, or worktree files. Keep that commit and its manifest for comparisons when offline.

Use Git's index to list tracked paths and read them from disk, along with untracked paths that Git includes. Parse files with uncommitted changes and untracked files locally. For clean tracked files, reuse matching fragments from this worktree's index or ask the server for eligible blobs as described in [Uncommitted text](publishing.md#uncommitted-text). Parse misses locally. Once all paths have fragments, resolve links and publish the view.

| Command | Update |
| --- | --- |
| `af kb index` | Reconcile all paths in one pass and exit. |
| `af kb watch` | Run the same startup pass, reconcile file and Git ref changes, and refresh central status and its comparison commit on a timer. Scan all paths after missed notifications. |

Both commands remove path rows and their links and section references when files leave the worktree. A rename removes the old path and attaches the new one in the same transaction. Each worktree has its own SQLite index with one writer at a time and consistent snapshots for readers. Remove indexes for missing worktrees after checking for a live writer.

Store vectors for exact scans in Go.

### Index status

Find the Git merge base of the branch head and the indexed `main` commit. Without a network, use the last indexed commit fetched. Compare the base with that commit. For a page the branch renamed, match by permanent ID where present, or by its old path from Git's rename comparison with the base. `af kb index status` lists every added and changed page with its path and title from the manifest, and every removed page with its path and title from the base.

Each search answer uses the same comparison. Mark each result whose page `main` changed or removed since the branch split. From the manifest, give the title and path of up to three added pages whose titles share a whole word with the query, ignoring case and taking matches in path order. Count the other added pages, even when zero, and name `af kb index status` to list them all. Identify the indexed `main` commit used. If the commits or merge base are unavailable, say that the comparison is unavailable in both the search answer and index status.

The comparison commit is for search and index status. Context assembly and its replay use the worktree inputs defined in RFC 0025.

## Why fragments

A whole snapshot needs one transfer on a cold start. Batched fragments reuse parsed files across branches and renames, as in Blackbird's use of Git blob IDs. Measure cold and incremental sync before choosing batch limits. [Blackbird](https://github.blog/engineering/architecture-optimization/the-technology-behind-githubs-new-code-search/)
