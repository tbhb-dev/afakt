---
type: RFC Page
title: Evidence and pilots
description: Explains what the earlier trials measured and how two pilots establish grading agreement and variation between runs.
x-afakt-id: 01mb9qg6kvfgfa7he6t8ng9j21
x-afakt-relations: {part-of: [index.md]}
generated:
  by: codex/gpt-6
  at: "2027-01-01T22:56:00Z"
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Evidence and pilots

## Earlier trials

Both trials used the same 15 merged changes and held the coding harness, model, and time limit fixed. One session per case in each setup listed pages that applied to the work. Setups in the first trial supplied starting pages for link and text search, access to `af kb`, or the full output of `af kb assemble` in the prompt. File search alone joined as the control in the second trial, without `af` or supplied pages. Its harness lacked a separate search tool, so the control used a file reader and a shell restricted to search and directory listing. Every setup started with the same links in page metadata.

The control found 22 of the 50 target pages missed by assembly. Links and text search found 23. The counts for `af kb` and full assembly in the prompt were 24 and 26. Each comparison with the control gave an interval that included zero when the analysis drew whole cases with replacement. Spread in the paired per-case recall scores put the detectable difference at about 20 percentage points for the noisier comparisons. That estimate applies to page recall in these cases. With one session per case in each setup, the trials can't estimate how the same case scores on repeat runs.

Known targets covered part of the relevant set. An informal assessment found useful pages among the results outside the target lists, so the trials can't establish precision. Page lists were the scored output. Text search inside `af` and semantic search still need tests.

### Evidence from other work

ContextBench found a gap between code agents explored and the context used in their patches. That supports checking precision during retrieval and measuring finished work separately. The study measured code repair. [ContextBench](https://arxiv.org/abs/2602.05892)

A vendor study on framework API tasks found that a compact documentation index in the prompt did well. An independent study of repository context files across coding tasks didn't find a general gain in task success. A comparison with a small index could tell whether that setup helps on afakt's tasks. [Vercel's study](https://vercel.com/blog/agents-md-outperforms-skills-in-our-agent-evals) and [Evaluating AGENTS.md](https://arxiv.org/abs/2602.11988)

An audit of question-answering benchmarks varied the evidence available to a fixed reader, up to supplying the right passages. It motivates checking whether better evidence could help before interpreting a small gap as parity. Its outcome was question answering. [Evidence-Ladder audit](https://arxiv.org/abs/2612.35738)

## Pilots

**Proposed.** Run both on Linux, in this order. Use fresh sessions with the native coding harnesses. Fix the model, harness version, effort, working time, and task within each comparison. Change the tools and supplied context between setups without changing how the harness talks to its provider.

### Grading agreement

**Proposed.** Use two grader sessions in total, one per grader from different providers, and reuse existing artifacts. Give both graders 30 page judgments and eight finished reviews. Include faulty and clean changes, and mix pages from different finders with known examples of each grade. Keep the sources and setup labels hidden when shuffling the material. Withhold the other grader's answers. Grade a page as 0 for irrelevant, 1 for useful, or 2 for directly governing or answering the task. Check each review for the confirmed fault and an explanation of why it matters. Check whether it cites the right rule when one applies. For clean changes, record whether the review blocks the change without grounds.

Before opening the scores, require at least 80% exact agreement and a chance-adjusted agreement score of at least 0.60 for both exercises. Use weighted kappa for page grades and ordinary kappa for the binary review verdict. Report counts by grade and outcome, disagreements, and the results of a maintainer's check against known faults and a sample of agreed grades. If both exercises pass and the spot check supports the rubric, resolve disagreements before adding labels. Revise the instructions or examples if either exercise fails or the sample is too uniform to compute agreement. Then repeat the pilot. High agreement alone can reproduce a shared mistake.

### Variation between runs

**Proposed.** Take three changes with confirmed faults and three independently checked clean changes. Pair the harness's built-in search alone with the same tools plus current `af kb` on each case. Run each setup twice in a fresh workspace, in shuffled order. This takes 24 work sessions and two more sessions for blind grading. Keep work failures as failed outcomes. Report infrastructure failures and the resulting gaps in the pairs. If too few valid pairs remain, report the pilot as inconclusive.

Compare the paired score differences within each case with the differences between case averages. More spread within a case calls for more repeats. More spread between cases calls for more cases. If the sample can't separate those sources, repeat a small pilot before proposing a larger run. Estimate uncertainty by drawing whole cases with replacement. To size any later comparison, use the observed spread and choose the smallest worthwhile difference before the run. Set the largest acceptable loss before claiming a setup breaks even. These pilots establish a method and rough sizing. Evidence of improvement requires a later comparison.
