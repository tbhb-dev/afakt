---
type: RFC
title: Knowledge base evaluations
description: Measures search regressions without a model and starts two small pilots for evaluating finished agent work.
x-afakt-id: 01mb9qg6k7eg5sqzg49dw05sc2
x-afakt-label: RFC-0039
x-afakt-rfc-status: draft
generated:
  by: codex/gpt-6
  at: "2027-01-01T22:56:00Z"
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Knowledge base evaluations

## Problem

Changes to `af kb` can remove a rule the agent needs or move it below the results the agent reads. Search authors need a repeatable check for those losses and a way to tell whether better retrieval helps agents finish their work.

Each of the two agent trials used the same 15 cases and ran one session for each case in each setup. In the second trial, file search alone found 22 of 50 target pages. Other setups found 23 to 26. Earlier reviewers used these pages, and `af kb assemble` omitted them. No setup had a clear lead, and a recall difference of about 20 percentage points could hide in a sample that small. Both trials measured the pages agents listed. Both left finished work and repeat variation for later evaluation. Some returned pages lack relevance grades. The underlying trial reports are unavailable in this repository. [Trial design and limits](pilots.md#earlier-trials)

## Proposal

**Decided.** Keep a standing evaluation harness and a process for using it. Include a control with the coding harness's built-in search only and no `af` in every agent comparison. Use the models that do afakt's work through their native coding harnesses so the evaluations include the system prompts and tools. Start with small pilots. Broader runs need the operator's approval.

**Decided.** Count finished work in three groups: code, design and planning, and review with validation and verification. Breaking even on code is enough if one of the other groups improves.

**Proposed.** First check whether two blind graders agree on page relevance and review outcomes. Use two grading sessions on existing material. If agreement is below the pilot's limit, revise the rubric and repeat before trusting the scores. Next use 24 work sessions and two grading sessions to compare repeat runs of a file-search control and current `af kb` on six review cases. If repeat noise dominates, budget more runs per case. If differences between cases dominate, budget more cases. An inconclusive pilot calls for another small trial. [Pilot design](pilots.md#pilots)

**Proposed.** On every change to search behavior, run an offline Bazel test with pinned cases. Compare top-ten recall, a precision-weighted score and graded ranking against accepted limits for each kind of query. Fail on a drop past a limit or a missed required result. Report ungraded pages and send them for grading. The test counts them against precision and skips them in the graded ranking measure. A useful new page can fail the test while it waits for a grade. [Regression check](regression.md#offline-test)

**Proposed.** Replay cases from the commit before the original change, with the answer outside the agent's reach. Keep page labels by permanent ID and reserve a private set for evaluation after tuning. An independent maintainer sets the cases, rubric, and limits. Graders see evidence without setup labels. Keep full records private and publish the method, public test, and summary findings. [Cases and reports](regression.md#cases-and-ownership)

**Proposed direction after the pilots.** Start with review because known faults and clean changes give checkable outcomes. Compare the built-in-search control, current search and the candidate on faults caught and false blocks. Consider a short index or supplied correct pages if the comparison leaves open whether easier navigation would help. Set cases and repeats from the pilots' agreement, observed spread, and the smallest difference that would change a decision. A later RFC proposes the broader program with those numbers.

## Decisions to make

**Proposed decision.** Approve this method for judging changes to knowledge base search before approving a new search design.

| Choice | Recommendation | Alternative | Strongest reason against the recommendation |
| --- | --- | --- | --- |
| First evidence | Calibrate two graders, then measure repeat noise on a small review pilot. | Compare finished work in a larger trial at once. | Calibration delays the first estimate of whether a change helps, and a small sample can leave repeat noise unresolved. |
| Regression gate | Require an offline comparison in CI for changes to finding or showing results. Exempt fixes that preserve the results and what they convey. | Rely on reviewer inspection and occasional agent runs. | Incomplete grades can delay a good change, and stable retrieval scores can miss a loss in finished work. |
| Authority and access | Give an independent maintainer the controls, keep a private holdout, and publish summary results. | Let search authors maintain a fully public suite and its limits. | Private cases limit public reproduction, and independent review adds work to each label or limit change. |
