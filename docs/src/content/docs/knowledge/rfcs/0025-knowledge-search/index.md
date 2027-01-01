---
type: RFC
title: Code and knowledge search
description: Proposes search, tracing and a code graph for the knowledge base, with per-file index fragments, answers that match the worktree, and an evaluation harness that starts with small pilots.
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
    - role: generated
      harness: claude-code
      model: anthropic:claude-sonnet-5-6
      effort: high
      at: "2027-01-01T00:30:00Z"
tags: [knowledge-base, search, agents]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Code and knowledge search

## Summary

Picture an agent on Linux, macOS, or Windows with uncommitted edits in its worktree. When the agent asks `af kb` what binds its task, the answer lists the pages, code, and tests with the links between them, and shows which links are missing. That answer matches the worktree. It still arrives when afakt's server or the embedding model can't respond.

This RFC proposes text search, optional semantic search, tracing from requirements to tests, and a fragment index that a central daemon and local worktrees share. The agent trials have ended, and neither could rank its setups by the pages that agents found. Each page marks points as **decided**, **awaiting approval**, **proposed**, or **open**.

## Problem

Agents plan, build, and review from the pages that [`af kb assemble`](../../../manual/reference/commands/af/af-kb-assemble.1.md) lists. From one Git commit, it matches starting paths or IDs against front matter and follows relations. The command never searches body text or source code, and no test says which requirement it checks.

In a replay of 71 merged pull requests, reviewing agents had cited 189 knowledge base pages that `af kb assemble` left out:

| Why `af kb assemble` missed the page | Missed pages |
| --- | --- |
| No page listed the changed code | 52 |
| A front matter relation was absent | 48 |
| A link appeared only inside body text | 44 |
| Listing a folder didn't include pages below it | 12 |
| Connected to the change only by meaning | 33 |
| **Total** | **189** |

In all, 156 of the misses lacked a usable link in metadata, and 33 had no link at all. Text search alone found 39 of the 189 in its top 10 results. With 10 results added to today's list, it recovered 40.

The replay shows that search recovers pages that today's list leaves out. No trial has shown yet that this makes an agent's finished work better: the [agent trials](evals.md#agent-trials) counted only the pages that agents found.

## Proposal in short

1. **Add search to what links give (proposed).** [`af kb assemble`](retrieval.md) keeps today's answer. Then it appends about 10 results from text search, or from text and semantic search together where embeddings exist, and each item says how assembly found it.
2. **Share per-file index fragments (proposed).** A [fragment](protocol.md) describes one file, keyed by repository, Git blob ID, parse kind, and indexer version. Each answer follows the worktree's own files, and `afakt-server` only supplies fragments.
3. **Run `afakt-kb` in the `knowledge` module (decided in part).** The [daemon](deployment.md) indexes pushes to `main`. Its embedding model runs in a virtual machine within 8 GB of RAM.
4. **Trace requirements (proposed).** [Tracing](tracing.md) answers with a chain that shows each gap, and a tagged test says which requirement it checks.
5. **Build the code graph only after agent runs show a gain (proposed).** [Code indexing](code.md) uses afakt's own parser layer.
6. **Measure each change (decided in part).** A [harness](evals.md) with a model-free test and agent runs, which start as [small pilots](evals.md#pilots-first), which always include a control with built-in search only, is there to tell a change that helps an agent finish its work from one that only returns more pages for it to read.

No system and no requirement stand for the knowledge base today. For that reason [the requirements page](requirements.md) proposes a system for it and a draft of each thing that it has to do. These drafts are text in this RFC until somebody writes the records.

## Decided already

Settled by the operator:

1. afakt stores the central index in its database. No Bazel cache takes part, nor a cache's wire format.
2. Every index entry belongs to one repository, whether it's a page or a file of code.
3. afakt's REST API serves pieces of the index called fragments.
4. `af kb index` and `af kb watch` first fetch the newest central index, then put the worktree's own changes on top. The [proposal differs from these words](protocol.md#which-files-a-worktrees-answer-covers) (**proposed**) in taking from the central index only fragments for the files in the worktree, and the result still meets the decision's aim of reusing central work under the worktree's changes, without text that only `main` has.
5. A daemon `afakt-kb` in `internal/modules/knowledge` listens on NATS for pushes to `main` and indexes them. It serves embeddings for queries and local indexing, and any re-ranking model runs behind it.
6. The virtual machine with the embedding model stays within 8 GB of RAM. Its GPU use has no cap.
7. The code index belongs to afakt, on tree-sitter or a similar parser, without a third-party code graph.
8. Gains in design and planning, or in review, count as a win even when finished code only breaks even.
9. The knowledge base gets a standing evaluation harness, and each agent comparison includes a control with built-in search only and no `af`.
10. This RFC proposes test tags now. Only stored results wait for the server.
11. The real evaluation uses the models that do afakt's work, through their coding harnesses and not a provider's raw API, because a measurement has to include each harness's system prompt and tools.
12. For now, only small [pilots](evals.md#pilots-first) run, to get the method right. Anything broader waits for the operator.
13. [Checks of the links between pages and code](retrieval.md#maintaining-relations), and suggestions for links from pages that a reviewer used and the brief didn't have.

## Awaiting approval

The operator favored these, and this RFC puts them up:

- **Pathless fragments.** A fragment holds content and unresolved links without a path, so a move or rename that keeps the parse kind reuses it.
- **Embeddings by section.** An edit of one heading leaves the other sections' embeddings in place.
- **Marks for deleted and renamed files.** Central entries can't come back, because the worktree's file list decides. That leaves the marks one job, removing rows from the worktree's own index.
- **Text now, embeddings later.** Text search and links update at once, and each answer says when vectors are missing or behind.

## Proposed order of building

1. **Better links in the pages.** This step has begun, because the operator asked for it. Pages and rules point to their code, and each link in the text that has a meaning becomes a relation, where [one fits](retrieval.md#links-that-no-relation-can-say). The [link checker](retrieval.md#maintaining-relations) finds candidates.
2. **The harness with its control**, which starts with the [pilots](evals.md#pilots-first).
3. **Text search beside today's list**, the first change that the harness judges.
4. **Semantic search**, when the harness shows that it finds what better links and text search don't. The first agent trial's report put it last, because only 16 of its 77 misses had no link leading to them. That reasoning is an untested inference.
5. **The code graph**, as [code indexing](code.md) says.

The [agent trials](evals.md#agent-trials) don't show that better finding helps an agent, and text search inside `af` has only the replay behind it. For that reason the harness comes before text search, which is the first thing that it judges.

Test tags and their check don't depend on search or the code graph, which lets them come with the first step. The order changes none of the operator's decisions.

## Open, with recommendations

| Choice | Recommendation | Settled by |
| --- | --- | --- |
| Order of building | Links, then the harness, text search, semantic search, and the code graph | Operator, with this RFC |
| How a [link between two architecture pages](retrieval.md#links-that-no-relation-can-say) gets into an answer | A `depends-on` relation between them | Operator, with this RFC |
| Which [use of the graph](retrieval.md#3-the-graph-can-help-rank-those-places) to rank search results | None at first. Try the boost first | Harness |
| Which [form of the graph](retrieval.md#showing-the-graph-to-the-agent) agents see | Keep today's form until a tree proves better on finished work | Harness |
| How [tags get into existing tests](tracing.md#tests-that-exist-already) | With the changes that edit them | Operator, with this RFC |
| Whether a tag has a [digest of the text](tracing.md#one-form-for-each-language) | Yes, to show which checks a changed requirement leaves unconfirmed | Operator, with this RFC |
| Where the [rule on comparisons](requirements.md#a-rule-not-a-requirement) lives | An engineering rule | Operator, with this RFC |
| Searching two or more repositories in one query | One repository first, with a list in the query format | Operator, with this RFC |
| Merging text and semantic scores | Keep the rule pluggable until pooled grading | Harness |
| Parser in pure-Go `af` without cgo | WebAssembly inside `af` | Benchmark |
| Parsing Go files | `go/parser` per file, without types | Code graph evaluations |
| Embedding model within 8 GB | Wait for the trial | Embedding trial |
| Re-ranking model | Wait for a measured gain, and ask before any metered API | Re-ranker trial and operator |

## Relation to an earlier direction

Earlier, the operator set a direction: one graph over a set of document repositories and the `docs/` folder of every project. Because every key of the index has the repository, more repositories fit in later without a change of form. The first build searches one repository. This RFC is a first step in that direction and doesn't replace it.

## Earlier rulings adopted

- This RFC is a workspace. Its lasting content moves into draft architecture pages and requirements, and the folder retires to `archived/`.
- Search is full from the start, with `af kb grep` as the fallback.
- `afakt-kb` and `af` reach models only through `afakt-server`.
- Context assembly stays a program that records a [manifest](retrieval.md#replay-and-manifest).
- Each set of vectors records its model. As everywhere in afakt, there's no backwards compatibility.
- Reports state the case count, the confidence interval, and the smallest detectable difference. Whoever builds search never changes the cases that judge it.

## Out of scope

- Rolling index migrations: a new indexer version deletes old fragments and rebuilds.
- A third-party code graph or an external vector database.
- Automatic edits to `x-afakt-relations`.
- Lookups across repositories by blob ID.
- Web UI screens.

## Pages

| Page | Covers |
| --- | --- |
| [Retrieval](retrieval.md) | Assembly today, merging graph and search results, showing the graph, manifests, and links |
| [Index, worktrees, and protocol](protocol.md) | Fragments, REST routes, authorization, offline use, and which files an answer covers |
| [Daemon and deployment](deployment.md) | `afakt-kb`, model calls, event intake, and memory |
| [Code indexing](code.md) | Code fragments, trial accuracy, and parser choices |
| [Tracing](tracing.md) | From a requirement to its tests, and test tags |
| [Requirements](requirements.md) | Proposed system and draft requirements |
| [Evaluation harness](evals.md) | Agent trials, agent runs, grading, sample sizes, and cost |
| [Research](research.md) | Outside studies and designs |

## What changes on `main` if approved

This draft changes only files inside this RFC folder. On approval, its content moves into draft pages under `docs/src/content/docs/knowledge/engineering/architecture/knowledge/` and draft requirement records under `docs/src/requirements/`, with these changes:

| On `main` | What changes |
| --- | --- |
| [Building block view](../../engineering/architecture/05-building-block-view.md) | Adds the `afakt-kb` container and the `knowledge` server component |
| [Runtime view](../../engineering/architecture/06-runtime-view.md) | Adds index updates after a push, fragment fetch, and local search |
| [Deployment view](../../engineering/architecture/07-deployment-view.md) | Places `afakt-kb` in both modes, and the embedding virtual machine |
| [GitHub webhooks](../../engineering/architecture/github-webhooks/index.md) | Adds push events, which the receiver doesn't publish today, with `afakt-kb` as their reader |
| [Knowledge management](../../processes/knowledge-management/index.md) | Adds the link checks, search in assembly, and the evaluation process |
| `docs/cue/relations.cue` | Lets `depends-on` go between `Architecture` pages, if the operator agrees |
| [Manage requirements](../../processes/requirements-management/manage-requirements.md) | Adds the tag in tests |
| `docs/src/systems/` and `docs/src/requirements/` | Adds the knowledge base system and its draft requirements |
| `docs/src/rules/engineering/` | Adds the rule on comparing changes |
| [Knowledge API](../../../../../../../api/knowledge/v1/README.md) | Gains the OpenAPI 3.2 routes for status, file list, and fragments |
| `api/models/` | Gains embeddings and re-ranking, which `main` doesn't serve yet |
| [`af-kb-assemble(1)`](../../../manual/reference/commands/af/af-kb-assemble.1.md) | Documents search results, their origin, freshness, the worktree, and repeated runs |
| [`af-kb-query(1)`](../../../manual/reference/commands/af/af-kb-query.1.md) | Documents text search, and what happens without an index, beside field filters |
| New manual pages | Adds `af kb index`, `watch`, `grep`, `trace`, and the link checker |
