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

**Decided.** The database scopes every entry to one repository, and the server serves fragments through REST.

**Proposed.** Each fragment represents an eligible knowledge document or source file. The same bytes and parser produce the same fragment throughout a repository.

| Part | Identity or contents |
| --- | --- |
| Fragment key | Repository ID, Git blob ID, parser kind, and indexer revision. Parser kind comes from the repository path's file type. The revision identifies the parser, section splitter, and stored format. |
| File facts | Knowledge metadata and permanent page ID where present. For source code, include symbols, comments, imports, and test references where the parser supports them. |
| Sections | Ordered heading or symbol blocks with text, byte spans, line ranges, and an ID derived from the heading or symbol and the exact embedding input. |
| Links | Declared relations and link targets as written. Resolve relative targets when a manifest or worktree gives the fragment a path. |
| Section vectors | References by repository, section ID, and embedding recipe. The recipe identifies the model revision, dimensions, query and document instructions, and section splitting. A client accepts vectors only for its active recipe. |
| Commit manifest | A separate mapping from repository paths to fragment keys at one indexed commit. A rename can reuse a fragment when its bytes and parser stay the same. |

Git blob IDs identify the repository's object format and canonical bytes. For an unchanged file, use the Git index's ID. For edited or new files, use repository-relative paths with forward slashes when applying Git's attributes. Use the same clean conversion as Git, including text attributes and `core.autocrlf`. For text taken from Git, line ending conversion makes a Windows checkout with CRLF match the blob stored with LF. Binary files keep their bytes. Use Git's tracked spelling on case-insensitive filesystems. Use canonical text for parsing and offsets, and line numbers to refer to the checkout. If the command can't reproduce a file's clean conversion, parse it locally and skip central reuse for that file.

On a format or recipe change, rebuild from source and remove retired rows and local derived data. Keep one active format in the code, tests, docs, and stand-ins. If a client can't use the server's current format, it can still parse its worktree from source.

## REST API

**Proposed.** Before touching any index or vector storage, the server authenticates each caller on its API listener and checks repository read access with Cedar. An unknown repository and a denied read receive the same refusal. The status, manifest, fragment, and vector queries all use the authorized repository ID. Only the daemon can publish central entries. A fragment's blob ID confers no access by itself.

| Route | Purpose | Access check |
| --- | --- | --- |
| `GET /api/v1/knowledge/repositories/{repositoryID}/index-status` | Get the newest published text commit, active format and embedding recipe, and vector lag. | Repository read before reading status. |
| `GET /api/v1/knowledge/repositories/{repositoryID}/files` | Read the path and blob map in pages pinned to the commit selected at the start. Success is HTTP 200 with a required, non-null JSON `files` array, including `[]` for an empty result. | Repository read before opening the manifest. |
| `POST /api/v1/knowledge/repositories/{repositoryID}/fragments/fetch` | Fetch bounded batches of text fragments and matching vectors. A final record identifies missing entries and confirms the batch completed. | Repository read before looking up any key in the batch. |
| `POST /api/v1/embeddings` | Embed a query or sections for local indexing through the model API for the knowledge base. | Repository read and permission to call this model API before cache lookup or inference. |

Keep the index routes in `api/knowledge/v1`. Bound batch size, decompressed bytes, and request time in the API contract. Clients retry incomplete batches within their time budget and parse remaining files locally. Check the returned keys and recipes before reuse. If central entries fail verification, rebuild affected entries from Git and keep CI's knowledge checks independent of shared fragments.

## Local worktree updates

**Proposed.** On startup, both commands get index status and the newest published manifest. Use Git's index and current files to list tracked files with their on-disk contents, plus untracked files that Git includes. This covers staged changes, unstaged edits, and branch commits. Skip ignored untracked files.

Reuse matching fragments from the local cache, then ask the server for remaining keys and parse misses. Attach paths and resolve links before publishing the new local view. For an existing page, compare the central blob with the worktree and their merge base to tell whether `main` changed it since the split. If the base is unavailable, the index records only the known difference.

| Command | Update |
| --- | --- |
| `af kb index` | Reconcile all paths in one pass and exit. |
| `af kb watch` | Use the same startup pass, then coalesce file changes and reconcile the affected paths. Follow both the per-worktree Git directory and the common Git directory. Refresh central status on ref changes and on a timer. Scan all paths again after missed notifications. |

Both commands remove path rows and their links and section references when files leave the worktree. A rename removes the old path and attaches the new one in the same transaction. Each worktree gets a separate SQLite index with one writer at a time and consistent snapshots for readers. Each user can share immutable committed fragments in a SQLite cache. The cache key includes the server and repository. Keep uncommitted fragments and vectors in their own worktree. Clean up local cache entries unused for 14 days and remove indexes for missing worktrees after checking for a live writer.

The local index uses SQLite FTS5 through Go and stores vectors for exact scans in Go. The existing context assembler still reads its recorded Git snapshot. Any future assembly that uses the index must identify the input view and keep the inputs needed for replay. Refreshing a view changes its identity. A live central manifest never supplies data during replay.

## Why fragments

**Proposed.** A whole-index snapshot needs one transfer on a cold start, but transfers unchanged content on later syncs unless the service also maintains deltas. Batched fragments reuse parsed files after path moves and across branches. afakt can publish changes without rebuilding the whole archive. Measure cold and incremental sync before choosing batch limits.

Blackbird groups index data by Git blob ID, and Continue uses file hashes and SQLite FTS5 to reuse work after branch switches. Cursor illustrates incremental content-based sync across clones. A positional index speeds up regular-expression scans at the cost of a larger index. This proposal leaves regular-expression scans to the worktree. [Blackbird](https://github.blog/engineering/architecture-optimization/the-technology-behind-githubs-new-code-search/) · [Continue](https://github.com/continuedev/continue/blob/5522c6f44ca0ac3528b37244818fbfa39b5af470/core/indexing/README.md) · [Cursor](https://cursor.com/blog/secure-codebase-indexing) · [Positional index design](https://github.com/sourcegraph/zoekt/blob/5405482efa8700113962a0ea3a9522956478c5c6/doc/design.md)
