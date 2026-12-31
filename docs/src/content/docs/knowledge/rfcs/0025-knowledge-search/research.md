---
type: RFC Page
title: Research
description: Summarizes external benchmarks, vendor studies, and codebase index designs consulted for this RFC, noting vendor self-measurements and scope limits.
x-afakt-id: 01mb75evebevfbtjkvw0sbfsw7
generated:
  by: antigravity/gemini-4-neon
  at: "2026-12-31T23:15:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity
      model: gcp.gemini:gemini-4-neon
      at: "2026-12-31T23:15:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [knowledge-base, search, research]
sidebar: {label: Research, order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Research

Every external claim on this page comes from a source opened and verified directly. The academic papers below measure code localization, code repair, or question answering. None measures design, planning, or code review, so their results don't tell what knowledge search contributes to those tasks. Where a vendor measured its own product, the entry marks it explicitly.

## Benchmarks and empirical studies

### ContextBench

**Source.** [ContextBench](https://arxiv.org/abs/2602.05892) (`arXiv` 2602.05892, independent research on context retrieval in coding agents).

- Tests 1,136 issue-resolution tasks across 66 repositories and 8 programming languages, each paired with human-annotated gold code contexts across 4 frontier models and 5 coding agents.
- **Findings.** Sophisticated agent scaffolding yields only marginal gains in context retrieval. Models consistently favor recall over precision (pulling far more code than they use), and a large gap remains between context agents explore and context they actually use in final patches.
- **Takeaway.** Supports capping appended search results near 10 and weighting precision heavily in Tier 1 (`F0.5@10`). It also reinforces benchmarking against a plain built-in-search control.

### LocAgent

**Source.** [LocAgent](https://arxiv.org/abs/2503.09089) (`arXiv` 2503.09089, [HTML v2, Section 5.8, Table 8](https://arxiv.org/html/2503.09089v2), independent research on graph-guided code localization).

- Parses codebases into a directed heterogeneous graph of files, classes, and functions connected by imports, invocations, and inheritance edges.
- **Table 8 (downstream software-engineering benchmark repair with Claude-3.5 editing via `Agentless`):**

| Method | Localization model | Acc@5 | Pass@1 | Pass@10 |
| --- | --- | --- | --- | --- |
| `Agentless` (baseline) | Claude-3.5 | 58.39% | 26.31% | 33.58% |
| LocAgent | Fine-tuned open 32-billion model | 69.34% | 26.79% | 36.13% |
| LocAgent | Claude-3.5 | 73.36% | 27.92% | 37.59% |

- **Takeaway.** A large jump in file localization accuracy (+15 points Acc@5) produced a modest +1.6 point Pass@1 gain and a +4.0 point (+12% relative) Pass@10 gain on single-issue bug repair. That justifies keeping afakt's code graph lightweight and requiring measured agent gains before building it, in review and planning rather than assuming code repair alone pays for it.

### Evaluating `AGENTS.md`

**Source.** [Evaluating AGENTS.md](https://arxiv.org/abs/2602.11988) (`arXiv` 2602.11988, independent research on repository context files for coding agents).

- Tests software-engineering benchmark tasks with model-generated context files and real repository issues with developer-written context files across different coding agents and models.
- **Findings.** Providing repository context files doesn't generally improve task success rates and increases inference cost by over 20% on average. Agents follow explicit instructions in context files, yet broad repository overviews don't help. The authors recommend keeping context files minimal and focused on non-standard conventions, and testing any addition rigorously.
- **Takeaway.** Warns against dumping large summaries or wide graph walks into prompts and reinforces keeping context assembly compact and cited. It also motivates measuring token cost beside task outcome.

### Evidence-Ladder audit of multi-hop benchmarks

**Source.** [Evidence-Ladder Audit of Five Multi-Hop Question-Answering Benchmarks](https://arxiv.org/abs/2612.35738) (`arXiv` 2612.35738, independent research).

- Holds the reader model fixed and steps evidence from no retrieval, through dense retrieval and the strongest multi-hop pipeline, up to gold passages across five question-answering benchmarks.
- **Findings.** On three of five benchmarks, the strongest pipeline beats plain dense retrieval by at most 3.5 F1, and HippoRAG 2 is indistinguishable from its own dense retriever. Questions naming every required entity don't show a detectable gain from stronger retrieval. Real headroom concentrates in serial chains with two or more unnamed hops or implied relations, and most published gaps are too small for 1,000-question test sets to detect reliably.
- **Takeaway.** Directly motivates including both a plain Control (Setup 1) and an Oracle ceiling (Setup 5) in [Tier 2 evaluations](evals.md#tier-2-scheduled-agent-suite). It also supports checking smallest detectable effect sizes and focusing retrieval on missing-link and implied-relation tasks rather than already-named files.

## Vendor evaluations

### Cursor semantic search

**Source.** [Improving agent with semantic search](https://cursor.com/blog/semsearch) (**vendor self-measurement by Cursor**).

- Reports an average 12.5% accuracy lift (6.5% to 23.5% depending on model) on Cursor's internal offline Cursor Context Bench when adding semantic search alongside grep.
- In online A/B tests, reports +0.3% code retention (+2.6% on repositories with 1,000 or more files) and +2.2% dissatisfied follow-up user requests when the test turns off semantic search.
- **Caveat and takeaway.** Self-reported on proprietary benchmarks and custom-trained embeddings, with small online effect sizes on modest repositories. Reinforces testing semantic search directly on afakt's own corpus and tasks rather than importing vendor claims.

### Vercel `AGENTS.md` against skills

**Source.** [Vercel post on `AGENTS.md` against skills](https://vercel.com/blog/agents-md-outperforms-skills-in-our-agent-evals) (**vendor self-measurement by Vercel**).

- Tests Next.js 16 API tasks that post-date model training cutoffs, comparing on-demand skills against a compressed 8 KB documentation index embedded statically in `AGENTS.md`.
- Reports a 100% pass rate for the static 8 KB `AGENTS.md` index against a 79% pass rate at best for skills with explicit invocation instructions (and no gain over no docs without explicit instructions).
- **Caveat and takeaway.** Narrow framework-API benchmark run by the framework vendor, contrasting with the broader [Zurich `AGENTS.md` study](#evaluating-agentsmd). Because a small static index can beat on-demand tools when agents forget to call a tool, this RFC includes a small passive index in the prompt as Setup 2 in the [evaluation harness](evals.md#tier-2-scheduled-agent-suite).

## Codebase index designs

| System | Source | Key architecture choices | Adopted or diverged here |
| --- | --- | --- | --- |
| **Cursor** | [Securely indexing large codebases](https://cursor.com/blog/secure-codebase-indexing) (vendor post) | `Merkle` tree of file and folder hashes for incremental sync. Reuses indexes across clones inside an organization (reported 92% average similarity) to cut cold-start indexing from hours to seconds | **Adopted:** content-hashed reuse across clones and worktrees. **Diverged:** uses Git blob IDs directly with repository-scoped fragments in afakt's database instead of a separate cloud `Merkle` sync service |
| **Continue** | [Continue indexing README](https://github.com/continuedev/continue/blob/5522c6f44ca0ac3528b37244818fbfa39b5af470/core/indexing/README.md), [FullTextSearchCodebaseIndex.ts](https://github.com/continuedev/continue/blob/5522c6f44ca0ac3528b37244818fbfa39b5af470/core/indexing/FullTextSearchCodebaseIndex.ts), [LanceDbIndex.ts](https://github.com/continuedev/continue/blob/5522c6f44ca0ac3528b37244818fbfa39b5af470/core/indexing/LanceDbIndex.ts) | Local-first content-addressed cache (`cacheKey` = file hash) with branch tags so branch switches skip unchanged files. Uses SQLite FTS5 for full text and LanceDB for vectors | **Adopted:** local SQLite FTS5 and content-hash reuse across branches. **Diverged:** replaces LanceDB (which requires native CPU or library bindings) with pure-Go exact vector scans plus central fragment reuse from `afakt-server` |
| **GitHub Blackbird and Copilot** | [The technology behind GitHub's new code search](https://github.blog/engineering/architecture-optimization/the-technology-behind-githubs-new-code-search/) and [GitHub Copilot repository indexing](https://docs.github.com/en/copilot/concepts/prompting-and-context/repository-indexing) (vendor posts and docs) | Blackbird shards a custom Rust n-gram code index by Git blob ID and preserves code punctuation without stemming or stop-word stripping. Copilot indexes repositories remotely in the background (up to ~60 seconds initially for large repos, seconds incrementally) for semantic search | **Adopted:** sharding index units by Git blob ID and preserving code tokens. **Diverged:** adds a local worktree layer so uncommitted edits and offline sessions search cleanly without uploading local files |
| **Positional trigram indexer** | [Trigram index design document](https://github.com/sourcegraph/zoekt/blob/5405482efa8700113962a0ea3a9522956478c5c6/doc/design.md) | Positional trigram index storing byte offsets for every 3-character sequence, extracting literal substrings from regular expressions to achieve sub-50 ms search on multi-gigabyte Git corpora on solid-state disks | **Diverged:** afakt's repositories are far smaller than Android or Chromium, and `af kb grep` (`ripgrep`) already handles exact regular expression search without maintaining a 2× to 3× size positional trigram index |
