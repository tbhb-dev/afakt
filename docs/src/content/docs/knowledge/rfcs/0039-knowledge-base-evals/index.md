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

Earlier trials counted the pages agents listed. They left open whether agents do better work and how much results vary across repeat runs. [Earlier trials](pilots.md#earlier-trials)

## Proposal

**Decided.** Use the models that do afakt's work through their native coding harnesses, and include built-in file search alone as the control in each agent comparison. Count finished work in three groups: code, design and planning, and review with validation and verification. Breaking even on code is enough if one other group improves.

**Proposed.** Run an offline test in CI against the code that the released `af` runs. Fail when a required page misses its rank limit or a required empty query returns a page. List gaps that the candidate still has. When the candidate meets a known gap's expectation, fail the check. The failure identifies the case and tells the author to make it required in the same pull request. Reviewers compare base and candidate scores. Build local text search alongside this work and make it the default in briefs once the check is on `main`. [Search regression check](regression.md)

**Proposed.** First check grading agreement on existing judgments and reviews. Then count how often repeated reviews disagree within and across setups. The first pass takes 28 sessions. One repeat of each pilot brings the total to 56. Cap the total at 60, with up to four sessions to retry failed starts one at a time. The second pilot waits for guest network isolation. [Pilot design](pilots.md#pilots)

Broader comparisons need the operator's approval. One would test whether showing agents how pages connect helps them finish their work. [Later comparisons](pilots.md#later-comparisons)

## Decisions to make

Approve the method for judging changes to knowledge base search and the session limit for the pilots.

| Choice | Recommendation | Alternative | Strongest reason against the recommendation |
| --- | --- | --- | --- |
| Regression gate | Check required ranks and empty queries in CI. Show known gaps and score changes. | Rely on reviewer inspection and occasional agent runs. | The gate can only catch failures covered by a case. |
| First evidence | Check the rubric, then count disagreements in a small review pilot. | Compare finished work in a larger trial at once. | The pilot gives only rough guidance for a later comparison. |
| Maintenance | Review case changes separately. Fail the check when a candidate meets a known gap until the same pull request makes the case required. | Review all case changes with the search change. | A new case needs its own review before the search change can use it. |
