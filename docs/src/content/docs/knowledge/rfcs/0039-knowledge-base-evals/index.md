---
type: RFC
title: Knowledge base evaluations
description: Proposes an offline search regression gate and two small pilots for evaluating finished agent work.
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

Earlier trials counted pages that agents listed. No setup had a clear lead over file search alone, and the samples could miss a recall difference of about 20 percentage points. Each setup did one run per case. The trials leave open whether agents do better work and how much the same case varies across runs. [Earlier trials](pilots.md#earlier-trials)

## Proposal

The offline gate and small agent pilots belong in one RFC because the operator asked for one standing evaluation harness and authorized small pilots.

**Decided.** Use the models that do afakt's work through their native coding harnesses, and include built-in file search alone as the control in each agent comparison. Count finished work in three groups: code, design and planning, and review with validation and verification. Breaking even on code is enough if one other group improves.

**Proposed.** Run an offline test in CI against the code that the released `af` runs. A case fails if a required page leaves the rank it names or an empty case returns a page. Reviewers compare the scores with the base version's. [Search regression check](regression.md)

**Proposed.** Use two sessions to check the grading rubric on existing page judgments and finished reviews. Use 24 work sessions and two grading sessions to see how differences between two setups vary across cases and repeat runs. The first pass through both pilots takes 28 sessions. One repeat of each fits within a hard limit of 56 sessions, including failed starts. Stop at that limit and let the operator decide what follows. [Pilot design](pilots.md#pilots)

The pilots inform grading and sizing for later agent comparisons. The offline gate and local text search can proceed while the pilots run.

**Proposed direction after the pilots.** Start each later comparison with a question that could change a decision. Begin with reviews, where known faults and clean changes give checkable outcomes. The candidate stays off by default if the comparison shows a loss that breaches its agreed criterion. For the presentation question from RFC 0025, give agents the same pages as a flat list or a view of their connections and compare finished work. A later RFC can propose a broader program using the pilot results. Broader runs need the operator's approval. [Later comparisons](pilots.md#later-comparisons)

## Decisions to make

Approve the method for judging changes to knowledge base search and the session limit for the pilots.

| Choice | Recommendation | Alternative | Strongest reason against the recommendation |
| --- | --- | --- | --- |
| Regression gate | Check required ranks and empty cases in CI. Put score changes in front of the reviewer. | Rely on reviewer inspection and occasional agent runs. | The gate can only catch failures covered by a case. |
| First evidence | Check the rubric, then measure repeat variation on a small review pilot. | Compare finished work in a larger trial at once. | The small pilot can leave the size of a later comparison unresolved. |
| Maintenance | Review changes to cases, labels and limits in their own pull requests. | Update the cases alongside the search change. | A new case can take an extra review before the search change can use it. |
