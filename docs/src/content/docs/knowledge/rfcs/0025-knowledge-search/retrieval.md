---
type: RFC Page
title: Retrieval and context assembly
description: Describes how context assembly and field queries work today, how search results join relation traversal, how manifests preserve replay with embeddings, and how missing links appear.
x-afakt-id: 01mb75esf4fs5ss2ah923mrs67
generated:
  by: antigravity/gemini-4-neon
  at: "2026-12-31T23:15:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity
      model: gcp.gemini:gemini-4-neon
      at: "2026-12-31T23:15:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [knowledge-base, search, agents]
sidebar: {label: Retrieval, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Retrieval and context assembly

## How `af kb` works today

Reading the code in `internal/app/kb/`, `internal/domain/`, and `internal/modules/knowledge/` shows two read paths on `main`:

- **`af kb assemble`** takes `--file` paths, `--id` permanent identifiers, and `--at COMMIT` (default `HEAD`). It loads the knowledge base strictly from that Git commit, never from uncommitted edits on disk. For each starting point, it matches `x-afakt-paths`, `x-afakt-code`, `x-afakt-id`, or exact page path. From those seeds, it walks `describes` and `superseded-by` forward until no new pages appear. Any non-retired, non-deprecated `Requirement`, `Constraint`, `Security Control`, or `Rules` record reached along that path enters `binding` as `K1`, `K2`, and so on, with quoted fields. Every starting match and binding item then adds its direct neighbors (one relation hop in either direction) into `index`. Each item records `step` (`from`, `by`, `back`), and missing coverage or broken relation targets enter `gaps`.
- **`af kb query`** reads files directly from disk (or `--root` without Git) and matches `NAME:VALUE` filters over front matter fields, tags, folders, `x-afakt-paths`, `x-afakt-code`, relations, nested `field.KEY` values, and `without:KEY`. It sorts matching files by path and never searches document body text.

Both commands skip prose, headings, and source symbols, and both reload and parse the repository on every invocation.

## Proposed retrieval pipeline

Context assembly remains a mechanical program that runs before briefs and plans, usable both from `af` on a developer or agent worktree and from the server's `AssembleContext` activity.

### 1. Preserve relation traversal whole

Every item that today's relation walk finds remains in the answer unchanged. Relation matches remain the source of `binding` records (`K1..Kn`) and direct structural neighbors in `index`. Search never removes or downgrades a relation-derived binding item.

In a replay of the 71 merged pull requests where `af kb assemble` missed 189 reviewer-cited pages, walking further along relations didn't reliably improve recall without flooding the context. Earlier graph traversal measurements on hub nodes confirm the same trade-off: bounding a graph walk loses most hub results, while expanding it pulls in hundreds of unrelated neighbors. Adding ranked search hits beside the existing one-hop walk avoids that explosion.

### 2. Append ranked search results

After relation traversal finishes, assembly queries the local index using terms drawn from the task inputs (changed paths, symbol names, seed titles, and optional query text passed to `af kb assemble`). It appends up to 10 deduplicated search results (default limit 10, configurable by flag) to a dedicated search section of the answer.

In the 71-pull-request replay, adding 10 plain-text search results recovered 40 of the 189 missed pages at a cost of 710 added pages across the 71 changes, of which 629 weren't cited by reviewers. That signal-to-noise ratio explains why the proposal caps appended search results near 10 and why the [evaluation harness](evals.md) gives extra weight to precision.

### 3. Record discovery provenance on every item

Every returned page or record states how assembly found it:

| Source | Provenance fields recorded |
| --- | --- |
| Relation walk | `from`, `by` (field or relation name), and `back` (same `step` structure as today) |
| Full-text search | `method: "bm25"`, rank, normalized score, and matched section headings |
| Semantic search | `method: "vector"`, rank, cosine score, model name, and matched section headings |
| Merged search | `method: "hybrid"`, final rank, per-signal ranks, and merge rule name |

In-body Markdown links remain weak ranking signals (for example, a small score tie-breaker or candidate boost) and never replace `x-afakt-relations` as formal graph edges.

### 4. Text search, semantic search, and merging (open)

Full-text search runs locally over SQLite FTS5 using Best Matching 25 (BM25) ranking with field weights (title and description above section headings above body text). Everything works with text search alone when embeddings aren't available.

When embeddings exist for the active model, semantic search runs an exact cosine scan over section vectors and collapses section hits to their parent page by highest section score.

**How to merge text and semantic results remains open.** An earlier embedding-service trial found that semantic search with a larger 4-billion-parameter model alone scored higher than a reciprocal rank fusion merge with text search by 0.063 normalized discounted cumulative gain at 10 (nDCG@10, 95% confidence interval 0.021 to 0.109). That trial's relevance judgments came from pooling only embedding models' outputs, so pages found solely by text search could register as wrong. With a smaller embedding model, merging helped slightly on one of two query sets. Until the [evaluation harness](evals.md) compares merge strategies over pooled judgments from every method, retrieval puts the merge step behind a versioned strategy interface and compares:

- Reciprocal rank fusion with tunable constant `k` and signal weights.
- Normalized linear score blending after scaling scores per query.
- Semantic-primary ordering with BM25 rescue for exact identifiers, error codes, and paths.

### 5. Fallback with `af kb grep`

As an earlier ruling requires, `af kb grep` (backed by `ripgrep` over the repository tree) remains available whenever the local index is missing, corrupt, or turned off. An earlier text-search trial measured `af kb grep` at 0.95 nDCG on exact rare terms and 0.97 nDCG on facet lines in front matter, though only 0.20 to 0.29 on natural-language questions because it lacks inverse document frequency and stemming. Keeping `af kb grep` preserves literal lookup with high precision even without an index.

## Replay and manifest

An earlier context-assembly design requires assembly to act as a pure function of its inputs and emit a recorded manifest so verdicts can replay deterministically. Adding embeddings introduces two sources of drift: embeddings can lag behind the newest commit, or the embedding service can be unreachable on a laptop.

This RFC preserves replay through explicit freshness metadata and two replay modes:

1. **Manifest fields.** Every `af kb assemble` run emits a manifest containing:
   - `schema_version`, assembly plan version, and query parameters (including the result limit and merge rule version).
   - The commit hash (plus a worktree dirty digest when run against uncommitted edits, or clean commit when pinned with `--at`).
   - Index metadata holding the indexer version, the database engine and version, and the full embedding configuration (`model`, `revision`, `dimensions`, `query_prefix`, `passage_prefix`, `chunking_version`).
   - Embedding coverage state: `complete` (every indexed section at that commit had a matching vector), `lagging` (lists the count and blob IDs of sections without vectors), or `unavailable` (lexical-only fallback, with reason such as `offline`, `model_mismatch`, or `service_unreachable`).
   - The exact ordered `binding`, `index`, `search`, and `gaps` lists with per-item provenance.
2. **Exact replay.** A judge or audit reads the saved manifest directly without re-indexing or calling a model.
3. **Re-derived replay.** Re-running `af kb assemble` with the same commit, seeds, plan version, indexer version, and embedding snapshot reproduces the manifest byte for byte. Ties break deterministically by permanent `x-afakt-id`, then path. When a run occurred in `unavailable` mode, re-derived replay passes `--lexical-only` and matches the exact lexical result. When a run occurred in `lagging` mode, exact replay remains authoritative because background embedding later fills those missing vectors. Re-derived replay then reproduces the lexical component and checks that any differences come solely from newly embedded sections.
4. **Model mismatch behavior.** If the local store holds vectors from a different model, revision, dimension count, prefix set, or chunking version than the configured query model, retrieval ignores those vectors and marks coverage `unavailable` (`model_mismatch`). It warns in the answer and continues with BM25 text search.

## Maintaining relations

Search covers semantic and missing-link gaps, but clean front matter relations remain the foundation for binding rules and requirements. This RFC proposes a dedicated maintenance check (for example `af kb links` or an advisory pass in `af kb check`):

- **Broken relations** stay an error in `af kb check`, so unresolved targets continue to fail existing checks.
- **Suggested missing relations (advisory report).** Compares Markdown body links, co-edited files in recent pull requests, and high-similarity search pairs against `x-afakt-relations` and `x-afakt-paths`, emitting concrete suggestions for a person or agent to review. It never edits files automatically.
- **Outdated relations (reviewer hint, non-blocking).** Flags pages whose linked code paths changed heavily since the page's last edit or whose `describes` targets moved, reporting them to reviewers without failing CI checks.

## Draft requirements (prose)

If approved, these become draft requirement records in `docs/src/requirements/`:

- When an agent runs `af kb assemble` against a worktree with uncommitted edits, the command reflects added, modified, renamed, and deleted pages and code in both relations and search results, unless `--at COMMIT` pins an immutable Git commit.
- When `af kb assemble` appends search results, every binding item from front matter relations remains present and distinct from search results, and every returned item records the relation or search method that selected it.
- When the embedding service is unreachable or stored vectors belong to a different model configuration, `af kb` search and assembly succeed using text search and state the missing or lagging embedding status in the output.
- When two invocations of `af kb assemble` receive the same commit, seeds, plan version, indexer version, and vector availability state, they produce byte-identical manifests.
