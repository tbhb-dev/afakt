---
type: RFC Page
title: Research
description: Summarizes the benchmarks, traceability studies, vendor studies, and codebase index designs consulted for this RFC, noting self-measurements and scope limits.
x-afakt-id: 01mb75evebevfbtjkvw0sbfsw7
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
tags: [knowledge-base, search, research]
sidebar: {label: Research, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Research

Every external claim on this page comes from a source opened and checked. The academic papers below measure code localization, code repair, question answering, or trace links between requirements and code. None measures design, planning, or code review, so their results don't tell what knowledge search contributes to those tasks. Where authors or a vendor measured their own system, the entry says so.

## Benchmarks and empirical studies

### ContextBench

**Source.** [ContextBench](https://arxiv.org/abs/2602.05892) (`arXiv` 2602.05892, independent research on context retrieval in coding agents).

- Read for this page: the abstract.
- Tests 1,136 issue-resolution tasks across 66 repositories and 8 programming languages, each paired with human-annotated gold code contexts across 4 frontier models and 5 coding agents.
- **Findings.** Sophisticated agent scaffolding yields only marginal gains in context retrieval. Models consistently favor recall over precision (pulling far more code than they use), and a large gap remains between context agents explore and context they actually use in final patches.
- **Takeaway.** Supports capping appended search results near 10 and weighting precision heavily in Tier 1 (`F0.5@10`). It also reinforces benchmarking against a plain built-in-search control.

### LocAgent

**Source.** [LocAgent](https://arxiv.org/abs/2503.09089) (`arXiv` 2503.09089, [HTML v2, sections 5.6 and 5.8 and appendix A](https://arxiv.org/html/2503.09089v2)). **The authors measured their own system.**

- Parses codebases into a directed heterogeneous graph of files, classes, and functions connected by imports, invocations, and inheritance edges. It measures finding the code to change, not finished work, apart from the repair test in Table 8.
- **Table 6.** With a fine-tuned `Qwen2.5` model from Alibaba (7 billion parameters), taking away the tool that walks the graph lowered file accuracy in the top 5 from 88.32% to 86.13%, module accuracy in the top 10 from 82.85% to 78.47%, and function accuracy in the top 10 from 71.53% to 66.06%.
- **Table 9.** Forms of the same graph, with Claude-3.5. Function accuracy in the top 10 was 38.24% for one line of edges at a time, 32.35% for numbered nodes, 35.29% for the `DOT` language of Graphviz, and 41.18% for both JSON and the authors' tree, which shows types, directions, and full IDs. The tree doesn't win every column. The text says 37 samples and every figure in the table fits a count out of 34, so one case is about 3 points.
- **Table 8 (repair, with Claude-3.5 editing through `Agentless`):**

| Method | Localization model | Acc@5 | Pass@1 | Pass@10 |
| --- | --- | --- | --- | --- |
| `Agentless` (baseline) | Claude-3.5 | 58.39% | 26.31% | 33.58% |
| LocAgent | Fine-tuned `Qwen2.5`, 32 billion parameters | 69.34% | 26.79% | 36.13% |
| LocAgent | Claude-3.5 | 73.36% | 27.92% | 37.59% |

- **Takeaway.** 15 more points of file accuracy (Acc@5) produced only 1.6 more points of Pass@1 and 4.0 more of Pass@10 on bug repair. That's a reason to require measured gains before building the code graph, and to compare forms of the graph with enough cases to see a difference.

### Evaluating `AGENTS.md`

**Source.** [Evaluating AGENTS.md](https://arxiv.org/abs/2602.11988) (`arXiv` 2602.11988, independent research on repository context files for coding agents).

- Read for this page: the abstract and the summary in the introduction.
- Tests software-engineering benchmark tasks with model-generated context files and real repository issues with developer-written context files across different coding agents and models.
- **Findings.** Providing repository context files doesn't generally improve task success rates and increases inference cost by over 20% on average. Agents follow explicit instructions in context files, yet broad repository overviews don't help. The authors suggest leaving out model-written context files for now. In their view, a file that a person writes should include only the instructions that the README lacks.
- **Takeaway.** Warns against dumping large summaries or wide graph walks into prompts and reinforces keeping context assembly compact and cited. It also motivates measuring token cost beside task outcome.

### Evidence-Ladder audit of multi-hop benchmarks

**Source.** [An Evidence-Ladder Audit of Five QA Benchmarks](https://arxiv.org/abs/2612.35738) (`arXiv` 2612.35738, independent research).

- Read for this page: the abstract.
- Holds the reader model fixed and steps evidence from no retrieval, through dense retrieval and the strongest multi-hop pipeline, up to gold passages across five question-answering benchmarks.
- **Findings.** On three of five benchmarks, the strongest pipeline beats plain dense retrieval by at most 3.5 F1, and HippoRAG 2 is indistinguishable from its own dense retriever. Questions naming every required entity don't show a detectable gain from stronger retrieval. Real headroom concentrates in serial chains with two or more unnamed hops or implied relations, and most published gaps are too small for 1,000-question test sets to detect reliably.
- **Takeaway.** Directly motivates including both a plain Control (Setup 1) and an Oracle ceiling (Setup 5) in [Tier 2 evaluations](evals.md#tier-2-scheduled-agent-suite). It also supports checking smallest detectable effect sizes and focusing retrieval on missing-link and implied-relation tasks rather than already-named files.

## Requirements and trace links

### Recovering links from requirements to code

**Source.** [Rethinking Requirement-to-Code Traceability](https://arxiv.org/abs/2611.09162) (`arXiv` 2611.09162). **The authors measured their own methods.** Read: the methods and results tables, plus parts of the analysis.

- Tests how a model can recover links with the whole repository in view, on three benchmark datasets of Java code.
- **Findings.** One agent with a prompt that favors recall found 80.9% of the true links, with a precision of 17.8%. A debate between agents found 71.0% with a precision of 24.5%. Averaged over the datasets, no method in the results had more than half of its claimed links right, measured against the datasets' own link lists.
- **Takeaway.** The main reason why models only suggest links, and somebody confirms each one.

### RepoTrace

**Source.** [RepoTrace](https://arxiv.org/abs/2610.35333) (`arXiv` 2610.35333). **The authors measured their own system.** Read in full.

- Before each round of a long coding task, it puts a guess at which files the new requirement concerns, plus the code's structure, into the agent's context. Its requirements are the task's text, not recorded requirements.
- **Findings.** With Claude Code and one model, the mean reward per round rose from 44.65 to 54.87. One of the four models in another harness gained nothing.
- **Takeaway.** Pointing an agent from a requirement to code may help finished work. It doesn't show that recorded links do.

### TraceDev

**Source.** [TraceDev](https://arxiv.org/abs/2607.18886) (`arXiv` 2607.18886). **The authors measured their own system.** Read: the method and results, including the ablation and the threats to validity.

- Agents write code from use cases, and one of them keeps a graph from requirements through designs to code files and reports missing links to the others.
- **Findings.** Removing that agent lowered the share of requirements covered from 54.78% to 39.91% on one dataset with one model.
- **Takeaway.** Naming missing links to an agent may help it. The ablation removes a whole agent, not only the graph.

### ReqToCode

**Source.** [ReqToCode](https://arxiv.org/abs/2603.13999) (`arXiv` 2603.13999). A proposal by one author, who reports using their own tool on itself. The paper reports measurements of neither. Read: the approach with its example, and the limitations.

- It generates a code element for each requirement, which code and tests refer to. Removing a requirement then breaks the build.
- The author's own limits are that a reference doesn't show that the code is right, and that nothing notices a reference that nobody added.
- **Takeaway.** Both limits hold for test tags too. Generated elements would need a generator for each language, and no compiler checks a script. This RFC proposes a comment and a check instead.

### Wording of requirements

**Source.** [How Requirements Quality Makes (or Breaks) Traceability Link Recovery](https://arxiv.org/abs/2606.11834) (`arXiv` 2606.11834). One author also helped build two of the five methods that the study tests. Read: the method and results, plus the threats to validity.

- Relates defects in 189 use case descriptions to how well five methods recover links.
- **Findings.** Of 16 quality factors, 13 had at least a weak effect. Long requirements hurt, and so did negations and scattered requirements. Details of the build in a requirement helped. The authors warn that two datasets support only careful conclusions.
- **Takeaway.** The wording of a requirement affects what automated linking finds, which is another reason to confirm links, and not to change a sentence only to suit a tool.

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
| **GitHub Blackbird and Copilot** | [The technology behind GitHub's new code search](https://github.blog/engineering/architecture-optimization/the-technology-behind-githubs-new-code-search/) and [GitHub Copilot repository indexing](https://docs.github.com/en/copilot/concepts/prompting-and-context/repository-indexing) (vendor posts and docs) | Blackbird shards a custom Rust n-gram code index by Git blob ID and preserves code punctuation without stemming or stop-word stripping. Copilot indexes repositories remotely in the background (up to ~60 seconds initially for large repos, seconds incrementally) for semantic search | **Adopted:** keying index units by Git blob ID and preserving code tokens. **Diverged:** indexes a worktree's own files locally, so uncommitted edits and offline sessions search too. Only the text of changed sections and of queries leaves the computer, to `afakt-server`, for embeddings |
| **`Zoekt`, `Sourcegraph`'s open source code search** (a fork of a Google project) | [Design document](https://github.com/sourcegraph/zoekt/blob/5405482efa8700113962a0ea3a9522956478c5c6/doc/design.md) | Stores the position of every 3-character sequence and takes literal strings out of regular expressions. It aims for answers in under 50 ms on code bases such as Android, with an index about 3 times the size of the code | **Diverged:** afakt's repositories are far smaller, and `af kb grep` with `ripgrep` covers exact and regular expression search without such an index |
