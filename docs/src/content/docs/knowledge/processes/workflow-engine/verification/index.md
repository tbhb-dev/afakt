---
type: Index
title: Workflow engine verification
description: Which checks can show that the workflow engine meets a requirement, and where each check stops.
status: draft
updated: "2026-12-31"
tags: [afakt, workflows]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflow engine verification

[Plan a check](plan-a-check.md) for one guarantee at a time. In the [first success example](../../../engineering/architecture/workflow-engine/computational-model.mdx#the-first-success), the caller sees A in two cases. In one, B stops without writing. In the other, B writes after the reply. To distinguish them, check the service's record.

## Questions for the verification plan

Choose a method that can expose the mistake in question.

- **Model checking.** After the interpreter selects A, can a later reply change the winner? State the bounds. A search through four events can miss a counterexample that needs five.
- **Simulation.** What happens if the service commits a write and the worker loses the reply? One schedule shows one possibility. Keep the order of events so someone else can repeat it.
- **Interpreter conformance.** After each event, does the interpreter take a transition that the [rules of the language](../../../engineering/architecture/workflow-engine/dynamic-semantics.mdx) allow? Derive the expected observations independently. A model that takes its transitions from the interpreter can repeat its mistakes.
- **Temporal replay.** Can the Workflow reproduce its commands from a recorded history? [Replay](../../../engineering/architecture/workflow-engine/replay.md) can succeed even when the original decision broke a rule.
- **Integration test.** Did a retry produce a second write? Count effects at the service. One Workflow completion can hide two writes.

The [verification references](../references.md#verification) cover these methods. The [interpreter experiment](https://github.com/tbhb-dev/temporal-interpreter/blob/37b527ec6fa473157a0e7280af605e4c366db992/docs/fault-campaign.md) shows how a lost reply led to two reviews on a simulated service. Use that case to test afakt once the engine can run it.
