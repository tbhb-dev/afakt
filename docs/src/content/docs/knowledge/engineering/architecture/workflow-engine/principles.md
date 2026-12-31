---
type: Architecture
title: Workflow engine design principles
description: How to judge proposed changes to the workflow language and its interpreter against afakt's goals and the factory constitution.
x-afakt-id: 01mb6kvyv5f5m8wadbjxdnq8ah
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T17:55:21Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Design principles, order: 0.5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflow engine design principles

Use these principles to judge a proposed change to the [workflow engine](index.md). The [short constitution](../../../../../../../../AGENTS.md#constitution) governs agents in the factory. The [full draft](../../../policies/factory-constitution.md) gives context. A principle here can't grant anyone authority.

## Design for agents and people from the start

Agents are primary authors and users of workflows. The constitution gives agents a standing duty to improve the factory, and the [architecture](../01-introduction-and-goals.md#stakeholders) counts them among both callers and responders. Give an agent a way to do each task through a documented interface. A person and an agent should get the same facts about the same run, subject to their permissions.

**Authoring.** Suppose a step reads a report that one branch never produces. Does the [diagnostic](diagnostics.md) identify the reference and the path that skips the report? Can an agent check a correction without opening a graphical editor?

**Operation.** A run stops making progress. What tells an agent [what blocks it](../../../design/foundations/principles.mdx#blocking-work), who can act, and when an answer is due? Can a person check the agent's explanation against the same record?

## Limit dependencies on afakt

Start with afakt's [interfaces and adapters](../08-crosscutting-concepts.md#interfaces-and-adapters). Keep the project model and the planned permission checks outside the interpreter. For each direct dependency, explain which guarantee it helps provide and why an adapter in the workflows module would make that guarantee harder to keep.

Try a refusal. Can a test exercise that path without loading a project or starting a policy engine? The [integration with afakt](afakt-integration.md) still has to enforce policy and record the decision.

## Proposals for the language and runtime

### Give a new rule a counterexample

Try to express a proposed [extension](extensions.md) with existing steps and calls to registered operations. Before adding a rule to the [core language](core-language.md), show a case where that expansion changes something a caller or operator can observe.

Suppose the first successful check decides the result. Waiting for both checks can delay the caller forever. Returning at once can leave the other check free to write a record. Can the expansion preserve both the time of the reply and the limits on that write?

### Define behavior independently of Temporal

Start with one step. What can it change? Use the same example to check the [rules for that step](dynamic-semantics.md) and the [execution model](execution-model.md) that puts them into practice on Temporal.

If a timer and an answer arrive together, which outcomes do the rules allow? A successful [replay](replay.md) alone can't show that the original choice was valid.

### Preserve the operator's power to stop work

The constitution requires agents to obey a stop at once. Follow afakt's [quality goals](../01-introduction-and-goals.md#quality-goals) for ownership and termination. Identify who can stop each outstanding operation, even if a replacement worker takes over.

A parent can request cancellation while a child still runs. What evidence would let the operator distinguish the request from a confirmed stop? Check whether a late retry could start the work again.

### Keep authority with the service that grants it

Apply afakt's [principle of authority](../../../design/foundations/principles.mdx#authority-follows-policy). A step can pass a decision to another step. The service that acts must check that the decision covers the proposed action.

For example, a review covers one revision. If a new revision arrives during a wait, what prevents the old approval from applying to the new revision?

### Make each decision traceable

Follow afakt's principles for [current evidence](../../../design/foundations/principles.mdx#current-evidence) and [traceable decisions](../../../design/foundations/principles.mdx#traceable-decisions). For each choice, can a reader find the definition that ran and the inputs that led the interpreter to take that path?

Consider a lost reply. A service may have written a record. What evidence would let a caller tell whether the write took place before trying again? Which facts belong in the [audit log](../audit/index.md) and which help someone [diagnose a failure](../observability/index.md)?
