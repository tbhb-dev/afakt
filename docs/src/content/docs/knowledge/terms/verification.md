---
type: Term
title: verification
x-afakt-id: 01mb6pkc5mf54rh98bxg5jkv7k
description: A check that shows whether a product or design meets a written requirement or criterion.
x-afakt-term-status: draft
tags: [work]
x-afakt-relations:
  distinct-from: [validation.md]
generated:
  by: antigravity/gemini-neon
  at: "2026-12-31T18:42:42Z"
---

In [requirements management](../processes/requirements-management/manage-requirements.md#what-shows-that-afakt-meets-it), every approved requirement lists its expected checks in `x-afakt-verification`. Product checks use four methods: `test`, `inspection`, `analysis`, and `demonstration`. Design checks (`model-checking`, `review-of-design`, and `proof`) catch contradictions before code exists, whereas only a product check shows that the code follows the requirement.

Unlike [validation](validation.md), which judges whether the result serves what somebody actually needed, verification compares the product or design against what somebody wrote down. In the planned [work management model](../engineering/architecture/work-management/requirements.md#verifications), a verification is also a recorded pass or fail result with evidence, produced by a program, agent, or person who didn't do the work.
