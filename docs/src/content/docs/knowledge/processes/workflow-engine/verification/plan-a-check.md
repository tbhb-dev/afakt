---
type: Procedure
title: Plan a check of a workflow engine requirement
description: Decide what would show that the engine broke a promise and what evidence a reviewer needs.
x-afakt-id: 01mb6sxerxe67bv0802q4trdar
x-afakt-procedure-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T19:41:29Z"
x-afakt-relations:
  part-of: [../index.md]
sidebar: {label: Plan a check, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Plan a check of a workflow engine requirement

## When to use it

Use this procedure during [workflow engine design](../index.md) when a proposed rule changes what an observer can see. Revisit the plan when the rule, the requirement, or an assumption changes.

## What you need

- The [requirement](../../requirements-management/manage-requirements.md) and its reason. If the team is still comparing designs, label the example as a proposal.
- A [computation](../../../engineering/architecture/workflow-engine/computational-model.mdx#computation) that exercises the rule. Include the starting configuration and the events that could affect the outcome.

## Steps

1. Pick one observer. Which fact can the caller, operator, or external service establish? Give one trace the rule permits and one that would violate it.
2. Separate **safety** from **progress**. Could a later result replace the winner? Could the caller wait forever even after a success? State the delivery and scheduling assumptions that progress depends on.
3. Choose [how to check the rule](index.md#questions-for-the-verification-plan). Say which parts of the system the check exercises and which it simulates. Record the bounds of a search and the assumptions behind a proof.
4. Follow [Manage requirements](../../requirements-management/manage-requirements.md#what-shows-that-afakt-meets-it) to name each check in `x-afakt-verification`. Cite the requirement ID and check name at the property in a model or proof. An approved requirement also needs a check of the product.
5. Decide what a reviewer can reproduce. Identify the revision, inputs, event order, and expected observations. After a run, record the actual observations and keep the [smallest failing trace](../../../engineering/guides/go-testing.md#replay-a-trace) you can reproduce.

Suppose the caller must receive the first successful result once. Deliver A's success twice, then B's. A second reply violates safety. Checking for duplicates alone would let an engine that never replies pass. Under the stated assumptions, progress requires the caller to receive A.

## Done when

A reviewer can point to a violation the check would catch and explain what a passing result would leave open.

## When to stop and ask

If two interpretations would give different verdicts on the same trace, ask which guarantee the caller needs. For example, does a reply promise that the winner is final or that the losing check can no longer write?
