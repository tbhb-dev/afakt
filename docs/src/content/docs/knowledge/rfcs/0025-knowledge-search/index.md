---
type: RFC
title: Knowledge and code search
description: Proposes text search, semantic search, and an indexed code graph for the knowledge base, with per-file index fragments, worktree layers, and a standing evaluation harness.
x-afakt-id: 01mb75ergdfversmt9bhk7p3ex
x-afakt-label: RFC-0025
x-afakt-rfc-status: draft
generated:
  by: antigravity/gemini-4-neon
  at: "2026-12-31T23:15:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity
      model: gcp.gemini:gemini-4-neon
      at: "2026-12-31T23:15:00Z"
tags: [knowledge-base, search, agents]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Knowledge and source search

## Summary

An agent on Linux, macOS, or Windows works in its own worktree with uncommitted edits. It asks `af kb` which pages and code matter for its task and gets an answer that reflects its local changes. That answer still arrives when afakt's server or the embedding model can't respond.

Today, `af kb assemble` walks front matter relations from changed files and never searches page text. This RFC proposes full-text search, optional semantic search through afakt's model APIs, and a fragment index shared between a central daemon and local worktrees. It also proposes an afakt-owned code graph behind an evaluation gate and a standing evaluation harness. Trials are still running. Each page marks points as **decided**, **awaiting approval**, **proposed**, or **open**.

## Problem

Agents plan, build, and review from the pages that [`af kb assemble`](../../../manual/reference/commands/af/af-kb-assemble.1.md) lists. On `main`, `af kb assemble` reads one Git commit and matches starting paths or permanent IDs against front matter fields. It then follows `describes` and `superseded-by` forward and adds direct one-hop neighbors in either direction. It never reads body text or source structure.

In a trial over 71 merged pull requests, reviewers had cited 189 knowledge base pages that `af kb assemble` omitted:

| Why `af kb assemble` missed the page | Missed pages |
| --- | --- |
| No page listed the changed code | 52 |
| A front matter relation was absent | 48 |
| A link appeared only inside body text | 44 |
| Listing a folder didn't include pages below it | 12 |
| Connected to the change only by meaning | 33 |
| **Total missed pages** | **189** |

Of those 189 missed pages, 156 lacked a usable link in metadata and 33 had no structural link at all. Plain text search alone found 39 of the 189 missed pages in its top 10 results. Fixing missing metadata closes part of the gap, yet metadata alone can't predict every page a task touches by meaning.

## Proposal in short

1. **Preserve relation assembly and append search hits (proposed).** [`af kb assemble`](retrieval.md) retains the binding records and neighbors from front matter relations, then adds about 10 ranked search results. Each item records how assembly found it. A separate link checker reports broken relations and suggests missing ones for a person to decide. It also alerts reviewers to stale links without failing checks.
2. **Serve per-file index fragments over the REST API (proposed).** One [fragment](protocol.md) represents one file, keyed by repository, Git blob ID, and indexer version, without the path inside. `af kb index` and `af kb watch` pull missing fragments from `afakt-server` and index local differences themselves. Queries read three layers together: `main`, branch commits, and uncommitted edits. Deleted and renamed files write tombstones so the central layer can't bring them back.
3. **Run `afakt-kb` in the `knowledge` module behind `afakt-server` (decided and proposed).** In hosted mode, [`afakt-kb`](deployment.md) runs on an always-on Linux host with PostgreSQL and NATS JetStream, while only the embedding model runs in a virtual machine on a graphics host within 8 GB of RAM. In embedded mode, the `knowledge` module runs inside `afakt-server` with SQLite and built-in NATS. `afakt-kb` and `af` get embeddings and re-ranking only through `afakt-server`'s model APIs, which call the inference server over gRPC.
4. **Gate the code graph on agent results (decided and proposed).** [Code indexing](code.md) uses afakt's own parser layer over tree-sitter or a similar parser, never a third-party dependency for code graphs. One fragment stores symbols, doc comments, and unresolved references per file, and linking runs locally. Building the code graph waits until the evaluation harness proves a real gain for agents.
5. **Measure every change with a two-tier evaluation harness (decided and proposed).** A fast model-free Go test in Bazel blocks retrieval regressions on every change. A scheduled [agent suite](evals.md) compares five setups, starting from a control with built-in search only and no `af`, across code, design and planning, and review without averaging those groups together.

## Decided already

The operator settled these points:

1. **Database storage.** afakt stores the central index in its database. No Bazel cache and no wire format of a Bazel cache take part.
2. **Repository scope.** Every index entry belongs to one repository for both pages and code.
3. **Fragment endpoint.** afakt's REST API exposes an endpoint that serves pieces of the index called fragments.
4. **Central first, worktree on top.** `af kb index` and `af kb watch` first fetch the newest central index, then layer the worktree's own changes on top.
5. **Dedicated daemon in `knowledge`.** A daemon named `afakt-kb`, built in `internal/modules/knowledge`, listens on NATS for pushes to `main` and indexes them. It also serves embeddings for queries and local indexing, and a re-ranking model runs behind the same daemon.
6. **Memory cap on the embedding virtual machine.** The virtual machine running the embedding model stays within 8 GB of RAM. Its GPU use has no cap.
7. **Owned code parser.** The code index belongs to afakt on top of tree-sitter or a similar parser. No third-party code graph becomes a dependency.
8. **Design and review gains count.** Improvements in design and planning, or in review with validation and verification, count as a win even when finished code only breaks even.
9. **Standing evaluation harness with a plain control.** The knowledge base gets a standing evaluation harness and process, and every agent comparison includes a control with built-in search only and no `af`.

## Direction awaiting approval

The operator favored four choices that this RFC puts up for approval:

1. **Pathless fragments.** A fragment holds content and unresolved links without the path. `af` attaches paths locally from Git and disk, so moving or renaming a file reuses its stored fragment without parsing it again.
2. **Section-level embedding reuse.** Embeddings cache by section content. Editing one heading avoids re-embedding untouched sections in the same document.
3. **Tombstones for worktrees.** The worktree layer marks deleted and renamed paths. Entries from the central index can't reappear.
4. **Immediate text, eventual embeddings.** Text search and relation links update right away. Embeddings may lag briefly behind a push, and every query answer reports when vectors are incomplete or absent.

## Earlier rulings and designs adopted

This RFC incorporates earlier settled rulings without departing from them:

- **Workspace, not permanent documentation.** When completed, the lasting content of this RFC moves into draft architecture pages and draft requirements, and the folder retires to `archived/`. [What changes on `main`](#what-changes-on-main-if-approved) lists the target pages.
- **Full search plus `ripgrep` fallback.** afakt provides full search from the start, and `af kb grep` (backed by `ripgrep`) remains the fallback whenever the index is missing or stale.
- **One path to models.** Inference servers run local models behind `afakt-server`'s model APIs over gRPC. `afakt-kb` and `af` reach embeddings and re-ranking only through `afakt-server`, never through a second client path to the inference server.
- **Deterministic mechanical context assembly.** Context assembly runs as a program before each brief and plan. It starts from named records and follows relations. It then appends search hits and records a manifest. [Retrieval](retrieval.md#replay-and-manifest) specifies how deterministic replay holds when embeddings lag or drop out.
- **Model metadata and mismatch handling.** Each vector set records the model name, revision, vector dimensions, query and passage prefixes, and chunking version. When a query encounters vectors from another model, it ignores those vectors and warns in the answer. It then continues with text search.
- **No backwards compatibility.** Changing the indexer version or schema removes the old format everywhere in the same change, with no transition flags or dual-version readers.
- **Evaluation discipline and separation of duties.** Every evaluation report states the case count, confidence interval, and smallest detectable difference, and refuses to rank smaller gaps. Review tasks score confirmed faults caught and false blocks on clean changes. The role that builds or tunes search never alters the evaluation cases or limits that judge it.

## What's open

| Choice | Recommendation | Decided by |
| --- | --- | --- |
| Running a parser in pure-Go `af` without cgo: WebAssembly inside `af` or a separate helper binary | WebAssembly inside `af` (pure-Go runtime) to keep one static binary across Linux, macOS, and Windows | Cold-start and throughput benchmark |
| Parsing Go files: `go/parser` plus `go/types` (slower, needs the whole module) or syntax-only per file like other languages | Per-file syntax parsing with Go's standard `go/parser` first, deferring `go/types` unless evaluations prove interface-implementer accuracy matters | Results from code graph evaluations |
| Searching two or more repositories in one query | One repository in the first build, with a repository filter list reserved in the query format for later cross-repo workspaces | Operator ruling with this RFC |
| Which embedding model fits 8 GB of RAM and what it adds over text search | Defer choice until the 8 GB virtual machine trial finishes. Stored metadata leaves the model swappable | Ongoing embedding trial |
| Whether a re-ranking model justifies its latency and cost | Defer until a trial measures lift on the review and design suites, requiring operator approval before any metered API spend | Re-ranker trial and operator approval |
| How agents with built-in search only compare against `af kb` search | Wait for the two running control trials before tuning ranking weights or building the code graph | Ongoing agent control trials |
| How to merge BM25 text scores and semantic vector scores | Keep the merge rule pluggable and pick between reciprocal rank fusion, linear score blending, and dense-first ordering after pooled grading | Evaluation harness comparison |

## Out of scope

- **No backwards compatibility or rolling index migrations.** A new indexer version deletes old-version fragments and forces a clean rebuild.
- **No third-party code graph or external vector database.** Exact scans over stored vectors and afakt's own parser layer suffice at the expected scale.
- **No automatic edits to `x-afakt-relations`.** The link checker suggests missing links for a person or review to decide, never rewriting front matter on its own.
- **No cross-repository blob probing.** Authorization binds every fragment lookup to one repository before checking blob IDs.
- **No web UI screens or decision-tracing cascades.** This RFC covers search, indexing, code symbols, and evaluations only.

## Pages

| Page | Covers |
| --- | --- |
| [Retrieval and context assembly](retrieval.md) | Current `af kb assemble` and `af kb query`, search integration, deterministic manifests, and link maintenance |
| [Index, layers, and protocol](protocol.md) | Per-file fragments, cross-OS blob parity, REST API routes, limits, authorization, offline mode, snapshot comparison, and worktree layers |
| [Daemon and deployment](deployment.md) | `afakt-kb` in hosted and embedded modes, model API routing, event sync, and vector memory estimates |
| [Code indexing and graph](code.md) | Tree-sitter fragments, requirement-to-test linking, trial precision findings, and open parser choices |
| [Evaluation harness](evals.md) | Model-free Bazel gate, five-setup agent runs, task groups, blind grading, sample-size math, and governance |
| [Research](research.md) | External papers, vendor evaluations, and codebase index designs that inform this proposal |

## What changes on `main` if approved

This draft changes only files inside this RFC folder. On approval and completion, the lasting content of this RFC moves into new draft pages under `docs/src/content/docs/knowledge/engineering/architecture/knowledge/` and new draft requirement records under `docs/src/requirements/`, and these existing files on `main` change:

| Existing file on `main` | What changes |
| --- | --- |
| [Building block view](../../engineering/architecture/05-building-block-view.md) | Adds the `afakt-kb` container and the `knowledge` server component to the container and component tables |
| [Runtime view](../../engineering/architecture/06-runtime-view.md) | Adds index sync from GitHub push events, fragment fetch, and local worktree search flows |
| [Deployment view](../../engineering/architecture/07-deployment-view.md) | Places `afakt-kb` in hosted mode, in-process `knowledge` in embedded mode, and the 8 GB embedding virtual machine behind inference servers |
| [GitHub webhooks architecture](../../engineering/architecture/github-webhooks/index.md) | Lists `afakt-kb` as a consumer of push events from `AFAKT_EXTERNAL_EVENTS` alongside periodic reconciliation |
| [Knowledge management](../../processes/knowledge-management/index.md) | Adds the link-suggestion check, search-backed context assembly, and the standing evaluation process |
| [Knowledge API README](../../../../../../../api/knowledge/v1/README.md) | Gains the OpenAPI 3.2 fragment fetch and index-status specifications under `api/knowledge/v1/` |
| [`af-kb-assemble(1)`](../../../manual/reference/commands/af/af-kb-assemble.1.md) | Documents appended search results, discovery provenance, embedding freshness flags, and worktree inclusion |
| [`af-kb-query(1)`](../../../manual/reference/commands/af/af-kb-query.1.md) | Documents free-text search, hybrid ranking options, and index fallback behavior alongside field filters |
| New manual pages under `docs/src/content/docs/manual/reference/commands/af/` | Adds reference pages for `af kb index`, `af kb watch`, `af kb grep`, and the link checker command |
| New draft architecture and requirements | Moves approved protocol, daemon, code graph, and evaluation specs into `knowledge/engineering/architecture/knowledge/` and `docs/src/requirements/` before archiving RFC-0025 |
