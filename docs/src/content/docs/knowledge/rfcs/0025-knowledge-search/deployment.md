---
type: RFC Page
title: Daemon and deployment
description: Covers the afakt-kb daemon in internal/modules/knowledge, hosted and embedded deployment modes, routing through afakt-server model APIs, event intake with reconciliation, and vector scan sizing.
x-afakt-id: 01mb75etaqfybsbqxbg19kc3cr
generated:
  by: antigravity/gemini-4-neon
  at: "2026-12-31T23:15:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity
      model: gcp.gemini:gemini-4-neon
      at: "2026-12-31T23:15:00Z"
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      effort: high
      at: "2027-01-01T00:30:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [knowledge-base, search, deployment]
sidebar: {label: Daemon and deployment, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Daemon and deployment

## The `afakt-kb` daemon and `knowledge` module

Following [RFC-0018](../0018-module-layout/index.md), all knowledge indexing, fragment storage, search, and retrieval code sits inside `internal/modules/knowledge/`. Both deployment modes run that same module code:

| Deployment mode | How `knowledge` runs | Backing services |
| --- | --- | --- |
| [Hosted mode](../../terms/hosted-mode.md) (larger installation) | Standalone `afakt-kb` daemon on an always-on Linux host, beside `afakt-server` | PostgreSQL and NATS JetStream |
| [Embedded mode](../../terms/embedded-mode.md) (single server for one person) | Inside `afakt-server`'s own process via the module's server package | Built-in SQLite and built-in NATS |

![A push to main reaches afakt-server as a webhook, which the receiver publishes to NATS. afakt-kb writes the changed files' index rows to the database. It asks the server for embeddings, which the server gets from the inference server over gRPC. For a local worktree, the server reads the database after an access check.](./index-server.d2)

In both modes, one store package serves SQLite and PostgreSQL, keeping fragment tables private to the `knowledge` module with migrations under `internal/modules/knowledge/internal/store/migrate/{sqlite,postgresql}/`.

### Operating system support

| System | `af` worktree indexing and search | `afakt-kb` daemon |
| --- | --- | --- |
| Linux | Supported | Supported (always-on host) |
| macOS | Supported | Not planned |
| Windows | Supported (with path and line-ending blob parity) | Not planned |

## Where models run and the 8 GB cap

**Decided.** The virtual machine hosting the embedding model stays within **8 GB of RAM**, while its GPU use has no cap. Separating the indexing daemon from the GPU host keeps search available around the clock:

- **`afakt-kb` runs on an always-on Linux host** (no GPU required). It handles push events and parses changed files into text and link fragments, then updates index status and coordinates embedding requests.
- **Only the inference server and model run in the virtual machine on a host with a GPU.** If the GPU host sleeps, restarts, or goes offline, `afakt-kb` keeps indexing text and links on every push, and `af` keeps serving full-text search and links. Semantic search also needs a vector for the query, which only the model makes, so without the model it works only for a query with a vector in the local cache (**proposed**). Answers report that embeddings lag or are unavailable until the GPU host returns and drains the queue.

## Model API boundary

An earlier ruling fixes the boundary for local models. Inference servers answer only `afakt-server` over gRPC behind `afakt-server`'s model APIs for embeddings and re-ranking. The operator also decided that `afakt-kb` serves embeddings for queries and local indexing and fronts any re-ranking model.

This RFC reconciles both rules with one path to models and no second gRPC client:

1. **`af` talks only to `afakt-server`'s REST API.** Neither a developer laptop nor a workload calling `api.afakt.internal` dials `afakt-kb` or an inference server directly.
2. **`afakt-server` fronts fragment reads and model calls.** On fragment fetches, `afakt-server` checks repository access and reads from the `knowledge` module store. When a caller asks for query embeddings, local section embeddings, or re-ranking, `afakt-server` checks authorization and looks up the `knowledge` module's section-embedding cache first (managed by `afakt-kb` in hosted mode or in-process in embedded mode).
3. **Cache misses call `afakt-server`'s model APIs.** Whenever `afakt-kb` needs new section embeddings from `main`, a query vector, a local worktree section vector, or a re-rank score, it calls `afakt-server`'s model API. `afakt-server` enforces policy, rate limits, and routing, then sends the gRPC request to the inference server (or, if later approved for re-ranking, a configured remote model endpoint).
4. **Section-level caching reduces GPU load.** `afakt-kb` caches section vectors in afakt's database by `(repository_id, section_hash, embedding_model_key)`. Identical sections across branches or worktrees hit that database cache instead of calling the inference server again.

This keeps one credential and network boundary around the inference server while letting `afakt-kb` own indexing, batching, caching, and lag tracking.

**Uncommitted text (proposed).** `af` sends sections of uncommitted text to `afakt-server` for vectors. Before this call, and before each read of a stored vector, the server runs the same [check for read access](protocol.md#authorization-and-preventing-cross-repository-probing) to the repository as before a fetch of fragments. It keeps the vector and the section's hash, not the text. A vector that current `main` doesn't use goes 14 days after its last read, as [retention](protocol.md#offline-behavior-and-fragment-retention) says. Until then, whoever may read the repository and has the section's hash can get that vector, although it came from uncommitted text (**proposed**).

## Event intake and reconciliation

`afakt-kb` tracks `main` through two paths:

1. **Event-driven indexing.** `afakt-server`'s [GitHub webhook receiver](../../engineering/architecture/github-webhooks/index.md) checks signatures and publishes to `AFAKT_EXTERNAL_EVENTS` in NATS JetStream. On `main` it publishes only pull request webhooks. Push events have to join them. `afakt-kb` then subscribes to push events for each tracked repository's default branch and fetches new Git objects from the repository mirror (or GitHub via the configured GitHub App). It then computes fragments for changed blobs and commits them to afakt's database.
2. **Periodic reconciliation.** Webhooks can drop during network outages or restarts, and single-server embedded installations may run without a public webhook address. On a regular schedule (for example every 10 minutes), `afakt-kb` compares each tracked repository's indexed commit against the current remote `main` head and indexes any missed commits.

**Two-phase commit per push (awaiting approval).** `afakt-kb` writes parsed text, metadata, symbols, and unresolved links first, advancing `indexed_commit` right away so text search and relations update within seconds of a push. It enqueues new `section_hash` values for asynchronous embedding through the model API. Once vectors arrive, it writes them to the section-embedding table and decrements `pending_sections`. If the inference server is unreachable, the queue backs off and retries automatically without blocking text indexing.

## Vector storage and exact scan sizing

At afakt's expected repository scale, an **exact brute-force cosine scan** over stored vectors is fast enough and avoids the operational weight of an external vector database or approximate nearest-neighbor index (such as Hierarchical Navigable Small World graphs or cgo-bound Facebook AI Similarity Search):

- **Estimated footprint: about 80 MB (estimate, not measured on the final corpus).** For a repository with 20,000 to 40,000 indexed sections (combining knowledge base headings and code symbol blocks) embedded at 1,024 dimensions in 16-bit floating point (`float16`, 2 bytes per dimension), raw vectors occupy 40 MB to 80 MB (or about 80 MB at 40,000 sections × 1,024 dimensions × 2 bytes, about 160 MB at 2,048 dimensions).
- **Query latency.** In an earlier embedding-service trial on a smaller corpus, an exact scan in pure Go completed in under 1 millisecond. Scanning 80 MB sequentially in memory takes tens of milliseconds on modern CPU caches, keeping `af` a pure-Go static binary without cgo.
- **Growth trigger.** If a repository's vector footprint grows past 250 MB or exact scan p95 latency exceeds 100 ms, a follow-up RFC can introduce binary quantization or an inverted file partition while keeping the fragment protocol unchanged.

## Failure modes and graceful degradation

| Failure | Effect on `afakt-kb` | Effect on `af` queries |
| --- | --- | --- |
| GPU virtual machine off or inference server unreachable | Text and link indexing continues while new sections queue for embedding | Full-text search and links still work, semantic search works only for a query with a cached vector, and the answer marks `embedding.status: lagging` or `unavailable` |
| `afakt-server` unreachable | Daemon continues indexing `main` if database and Git mirror are up | `af` uses cached local fragments and parses local edits for BM25 text search, with semantic search only for a cached query vector, marking `offline` |
| NATS webhook event lost | Periodic reconciliation catches up on the next check | Central fragments lag briefly while local `af` still indexes local Git blobs directly |
| Corrupt local SQLite index | No central effect | `af kb index` rebuilds the worktree index, and `af kb grep` answers right away |
