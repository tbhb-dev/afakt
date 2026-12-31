---
type: RFC Page
title: Index, layers, and protocol
description: Defines per-file index fragments, cross-OS Git blob parity, REST API routes under api/knowledge/v1, authorization, offline behavior, retention, and worktree layering.
x-afakt-id: 01mb75esxvfn1tr7hqd36s0m0x
generated:
  by: antigravity/gemini-4-neon
  at: "2026-12-31T23:15:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity
      model: gcp.gemini:gemini-4-neon
      at: "2026-12-31T23:15:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [knowledge-base, search, api]
sidebar: {label: Index and protocol, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Index, layers, and protocol

## Fragment model

The central index stores one **fragment** per indexed file for both knowledge base documents and source code.

**Key (decided and proposed).** Each fragment key combines three fields:

1. `repository_id`, because every entry belongs to one repository (decided).
2. `blob_id`, the lowercase hexadecimal Git blob object ID (40 characters for SHA-1 repositories, 64 for SHA-256).
3. `indexer_version`, an integer that increments whenever parsing, chunking, symbol extraction, or fragment encoding changes.

**Contents (awaiting approval).** A fragment holds everything derivable from that file's bytes, with **no path** stored inside:

- Document or code kind (page, YAML record, or source language).
- Extracted front matter fields, title, description, permanent `x-afakt-id`, status, and tags (for knowledge base files).
- Ordered text sections, each identified by its `section_hash` (SHA-256 over normalized heading path and section text), byte span, heading trail, and tokenized text for BM25 indexing.
- Unresolved outgoing references: raw `x-afakt-relations` targets, Markdown links, `x-afakt-paths`, `x-afakt-code`, or (for source files) symbols, doc comments, and unresolved imports and call targets.
- References to cached section embeddings keyed by `(repository_id, section_hash, embedding_model_key)`, where `embedding_model_key` hashes `(model, revision, dimensions, query_prefix, passage_prefix, chunking_version)`.

Leaving the path out means moving or renaming a file never invalidates its fragment. Keying embeddings by `section_hash` (awaiting approval) means editing one paragraph re-embeds only the changed section, while untouched sections reuse existing vectors.

### Cross-platform blob parity (Linux, macOS, and Windows)

`af` runs natively on Linux, macOS, and Windows. For a Windows worktree to hit the same central fragments as a Linux `afakt-kb` daemon, `af` computes Git blob IDs identically across all three systems:

- **Tracked, unmodified files.** `af` reads blob IDs directly from Git (`git ls-files -s` or the Git index file), which already stores the repository's canonical object ID.
- **Uncommitted or untracked files on disk.** `af` converts local paths to forward-slash repository-relative paths (`/` separators, cleaned without leading `./`). Before hashing file bytes as `blob <len>\0<bytes>`, `af` applies the repository's Git line-ending normalization rules (`.gitattributes` text attributes and `core.autocrlf`), normalizing CRLF to LF for text files the same way `git hash-object` does, while leaving binary files untouched.
- **Path case sensitivity.** On case-insensitive filesystems (macOS and Windows), `af` resolves on-disk paths against Git's tracked casing so a file doesn't create phantom duplicates between the central and worktree layers.

### Indexer version and no backwards compatibility

Following afakt's rule against backwards compatibility, a change that bumps `indexer_version` removes the old version everywhere in the same change.

- The server keeps and serves only fragments matching its current `indexer_version`.
- If a client requests a retired or unknown `indexer_version`, the server refuses the request with HTTP 409 and error code `UnsupportedIndexerVersion` (stating the active version).
- During daemon startup and periodic cleanup, `afakt-kb` deletes fragments belonging to any older `indexer_version`. `af` clears its local fragment cache when its compiled `indexer_version` changes and rebuilds cleanly.

## REST API protocol

`af` talks only to `afakt-server` over the public REST API under `api/knowledge/v1/`, matching the OpenAPI 3.2 layout of `api/<group>/v1` on `main`. Only `afakt-kb` writes fragments to afakt's database. The public API is read-only for fragments.

All responses inherit `internal/platform/httpserver`'s defaults: `Cache-Control: no-store`, RFC 9457 `application/problem+json` error bodies (`code` and `traceID`) via `../../../common/v1/responses/Problem.yaml`, and connection close on HTTP 403.

### Routes

| Method and path | Operation ID | Purpose |
| --- | --- | --- |
| `GET /api/v1/knowledge/repositories/{repositoryID}/index-status` | `getKnowledgeIndexStatus` | Returns the newest indexed `main` commit, active `indexer_version`, active embedding model metadata, and embedding lag count |
| `POST /api/v1/knowledge/repositories/{repositoryID}/fragments/fetch` | `fetchKnowledgeFragments` | Streams stored fragments (and optional section vectors) for a batch of Git blob IDs |

Embeddings for search queries and local uncommitted sections go through `afakt-server`'s existing model APIs (covered in [Daemon and deployment](deployment.md#model-api-boundary)), not a duplicate endpoint here.

### `GET /api/v1/knowledge/repositories/{repositoryID}/index-status`

**Response (`200 OK`, `application/json`):**

```json
{
  "repositoryID": "repo_01mb75...",
  "defaultBranch": "main",
  "indexedCommit": "af7ee4190a04a8e14648619d35c8fc9c55e88f3d",
  "indexedAt": "2026-12-31T22:55:00Z",
  "indexerVersion": 1,
  "embedding": {
    "status": "complete",
    "model": "embedding-model-v1",
    "revision": "sha256:...",
    "dimensions": 1024,
    "queryPrefix": "Instruct: Retrieve relevant documentation or code.\nQuery: ",
    "passagePrefix": "",
    "chunkingVersion": 1,
    "pendingSections": 0
  }
}
```

If the repository has no indexed commits yet, `indexedCommit` is empty and `af` indexes locally. If the GPU host is unavailable, `embedding.status` reports `lagging` or `unavailable` with the current `pendingSections` count.

### `POST /api/v1/knowledge/repositories/{repositoryID}/fragments/fetch`

**Request (`application/json`, max 128 KiB):**

```json
{
  "indexerVersion": 1,
  "includeEmbeddings": true,
  "embeddingModelKey": "sha256:...",
  "blobIDs": [
    "8a4f2c...",
    "3b91d0..."
  ]
}
```

**Response (`200 OK`, `application/jsonl` with `itemSchema`):**

The server streams one JSON object per line. Each line has a `kind` discriminator:

- `{"kind": "fragment", "blobID": "...", "fragment": { ... }}` delivers one found fragment with its sections, metadata, unresolved links, and (when requested and matching `embeddingModelKey`) quantized section vectors.
- `{"kind": "summary", "found": 812, "missing": ["3b91d0..."], "embeddingLagging": ["9c01ef..."]}` always ends the stream. A stream that ends without a `summary` line is incomplete, and `af` retries or falls back to local parsing for unreceived IDs.

**Error and edge-case responses:**

| Condition | HTTP status | Error `code` | Client action |
| --- | --- | --- | --- |
| Unknown or not yet indexed `blobID` (valid hex length, not stored for this repository) | `200` | None (omitted from `fragment` lines and listed in `summary.missing`) | `af` parses and indexes those blobs locally |
| Malformed `blobID` (wrong length or non-hex characters) or duplicate or empty list | `400` | `InvalidRequest` | Fail fast and fix the caller bug |
| More than 1,000 `blobIDs` in one request | `400` | `BatchTooLarge` | Split into batches of 1,000 |
| Request body over 128 KiB | `413` | `RequestTooLarge` | Split the request |
| `indexerVersion` differs from server's active version | `409` | `UnsupportedIndexerVersion` | Upgrade `af` or rebuild locally |
| Caller lacks read access to `repositoryID`, or repository doesn't exist | `403` | `NotAllowed` | Stop the fetch and fall back to local indexing |
| Request cancelled or deadline reached | `408` or `504` | `Cancelled` or `Timeout` | Keep received fragments and parse remaining blobs locally |

### Limits and compression

- **Batch limit.** A fetch request holds at most 1,000 `blobIDs`. Clients with larger cold starts send sequential or bounded parallel batches (at most 4 concurrent fetches per client).
- **Payload limits.** The server limits each request body to 128 KiB and each JSON line to 8 MiB. Each streamed batch caps uncompressed output at 64 MiB with a 30-second deadline.
- **Compression.** Clients send `Accept-Encoding: zstd, gzip`. The server prefers zstd streaming compression (matching how fragments compress in the database) and falls back to gzip or uncompressed streams for diagnostics. Stored fragment payloads in PostgreSQL and SQLite use zstd compression.
- **Audit metadata.** `x-afakt-audit` doesn't write an audit entry for successful reads (matching other read-only listing routes), while authorization refusals follow standard server refusal logging.

### Authorization and preventing cross-repository probing

A Git blob ID is a hash of file content. If the server stored fragments in a global table keyed only by `blob_id`, an attacker with access to repository A could guess a secret file from repository B and hash it. By querying that `blob_id`, the attacker could confirm whether repository B holds that secret file (a content-existence oracle).

This protocol closes that oracle by construction:

1. **Authenticate first.** Each request presents a valid REST API credential: either a person's token (`afakt_at_...`) or a workload's SPIFFE JSON Web Token (JWT) SVID with audience `.../service/api` (injected by the workload proxy at `api.afakt.internal`).
2. **Check repository access before any lookup.** The server evaluates Cedar policy for read access to `repositoryID`. If denied or unknown, it returns `403 NotAllowed` and closes the connection without touching fragment storage.
3. **Partition every query by `repository_id`.** Database tables include `repository_id` in the primary key `(repository_id, indexer_version, blob_id)`. Every lookup executes with `WHERE repository_id = $1 AND indexer_version = $2 AND blob_id = ANY($3)`. A blob indexed for repository B never appears as found when queried under repository A, even if the bytes are identical.
4. **Never leak cross-repository existence through timing or errors.** Requests for an unauthorized repository never query the global blob table, and missing blobs in an authorized repository return the same `summary.missing` entry regardless of whether another repository contains the same blob.

### Offline behavior and fragment retention

**Offline mode.** Local search works offline. When `af` can't reach `afakt-server` (airplane mode, local-only checkout, server down, or `403` without credentials), `af kb index` skips the remote fetch after a 2-second connection timeout. It loads cached blobs from the local fragment cache and parses remaining files locally for full-text search and relations, marking embeddings as `unavailable` (`offline`) in query answers. If no local index exists and parsing can't run, `af kb grep` still searches the tree with `ripgrep`.

**Retention and garbage collection.** Stale fragments must expire. Deleting a fragment the moment `main` moves would hurt branches based on yesterday's commit, yet keeping everything forever bloats storage. `afakt-kb` tracks `last_referenced_at` on each fragment and updates it whenever `main` still points to that blob or a client fetches it. A daily sweep deletes any fragment not referenced by current `main` whose `last_referenced_at` is older than 14 days, plus orphaned section embeddings and any rows from retired `indexer_version` values.

### Alternative compared: whole-index snapshot per commit

An alternative design builds one compressed snapshot file of the entire index on every `main` commit and lets `af` download the newest snapshot.

| Dimension | Per-file fragments (proposed) | Whole-index snapshot per commit |
| --- | --- | --- |
| Cold clone download | Two to five streamed batches for a repository of 2,000 to 5,000 files | One download (simpler cold start) |
| Daily incremental sync (10 changed files) | Fetches only 10 fragments (tens of KiB) | Re-downloads full snapshot (tens of MiB) unless layered with deltas |
| Branch switches and renames | Reuses every unchanged blob and every renamed file automatically | Misses snapshot whenever branch diverges from `main`, and renames still rewrite index paths |
| Server build cost per push | Parses and embeds only changed blobs and sections | Rebuilds and re-serializes the whole index archive on every push |
| Server storage over time | Deduplicated by `(repo, blob_id)`, with modest growth under 14-day GC | Multiplies full archive size by retained commits |

**Verdict.** Per-file fragments win on incremental bandwidth, server build cost, branch reuse, and rename stability. Streaming batches of up to 1,000 zstd-compressed fragments keep cold-start latency close to one snapshot without maintaining a second snapshot pipeline.

![Flow of one indexing run from Git through the local cache and REST fragment fetch to the local queryable index and fallback path.](./index-flow.d2)

## Index layers and worktree operation

Every query in a worktree reads a unified view over these conceptual layers:

1. **Central `main` layer.** Fragments fetched from `afakt-server` for the newest indexed `main` commit, mapped to the paths present at that commit.
2. **Branch commit layer.** Fragments for blobs introduced or modified by commits on the current branch (`main..HEAD`), either fetched from cache or computed locally.
3. **Uncommitted worktree layer.** Fragments computed locally from staged, unstaged, and untracked non-ignored files on disk plus tombstones for deleted and renamed paths.

![Index layers from main through branch commits to uncommitted worktree edits, with tombstones masking deleted and renamed paths before unified search and relation assembly.](./layers.d2)

### How queries read layers and mask deletions

Locally, `af` separates **content storage** from **worktree path state**:

- **Shared content cache (per repository on the machine).** Stores fetched and locally computed fragments and section vectors keyed by `(repository_id, indexer_version, blob_id)`. Because fragments contain no paths, every worktree of the same repository on one computer shares this cache without conflict.
- **Per-worktree materialized index (SQLite with FTS5).** Maps each active repository-relative path in that worktree to its effective `blob_id` (resolved in precedence order: uncommitted edit > branch commit > central `main`).
- **Tombstones (awaiting approval).** When a user or agent deletes or moves a file in the branch or worktree, the worktree layer writes a tombstone for the old path. During overlay resolution and link joining, any path with a tombstone masks the lower layer's entry. Its FTS5 document, vector rows, and relation edges drop from results so the central index can never resurrect a deleted or renamed file. A rename removes the old path via tombstone and attaches the existing `blob_id` fragment to the new path without re-parsing or re-embedding.

Because `af` joins unresolved links inside the per-worktree materialized index after resolving active paths, cross-file links (`x-afakt-relations`, incoming links, and code references) always reflect the worktree's exact edits, renames, and deletions.

### `af kb index` against `af kb watch`

| Capability | `af kb index` | `af kb watch` |
| --- | --- | --- |
| Lifecycle | One-shot command that updates the local index and exits | Long-lived background helper for active worktrees |
| Central sync | Queries `/index-status`, fetches missing fragments from `afakt-server` | Syncs on start and whenever `.git/HEAD` or fetched remote refs change |
| Change detection | Scans Git index (`git ls-files -s`) and working tree status once | Subscribes to OS filesystem notifications (kernel notifications on Linux, `FSEvents` on macOS, `ReadDirectoryChangesW` on Windows) plus `.git` ref changes |
| Update scope | Reconciles all changed paths in one batch | Debounces rapid edits (for example a 100 ms burst window), re-parses only modified files, and updates only the dirty link set |
| Query latency | Refreshes disk index on demand between invocations | Updates SQLite FTS5 and in-memory link state continuously for sub-second interactive queries and hook checks |

### Concurrent worktrees on one computer

Agents routinely run in separate Git worktrees on the same host in parallel. To prevent lock contention or corruption:

- **Shared fragment cache concurrency.** Stored under the user cache directory per repository key using SQLite in Write-Ahead Logging (WAL) mode with a busy timeout (5 seconds) and immutable `INSERT OR IGNORE` writes keyed by `(indexer_version, blob_id)`. Because fragments are content-addressed and immutable, concurrent worktrees indexing the same blob produce identical rows with no lost updates.
- **Per-worktree index isolation.** Each worktree stores its materialized SQLite index under a directory keyed by a hash of its physical root path. Separate worktrees never write to the same path or tombstone tables.
- **Locking and cleanup.** Each worktree index uses an advisory lock file for single-writer coordination (`index` and `watch` don't fight over the same worktree), while readers query concurrently under WAL snapshot isolation. Removing a worktree leaves its per-worktree index orphaned. `af kb index` prunes worktree indexes whose root directories no longer exist.
