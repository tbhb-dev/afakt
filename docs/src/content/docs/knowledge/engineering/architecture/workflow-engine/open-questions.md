---
type: Architecture
title: Open questions about the workflow engine
description: Which design choices remain open and how to compare the alternatives.
x-afakt-id: 01mb743sd9fgcvgg103cedsnfn
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2027-01-01T01:00:39Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Open questions, order: 0.75}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Open questions about the workflow engine

Start with the [design principles](principles.md). Authors write structured definitions. The interpreter runs in Go on Temporal. Agents and people need a way to check a definition before running it. The choices below remain open.

Keep one entry here for each choice that affects more than one part of the design. Put the alternatives and evidence on the linked page. When a decision settles a question, record the answer and its limits there and remove the entry here.

## What do authors write?

- **[Authoring tools](concrete-syntax.md).** Would shared defaults justify an extra evaluation step beyond JSON with comments? Change one deadline without changing another. Can a diagnostic point to the right place in the source?
- **[Program structure](abstract-syntax.mdx).** Should nested bodies and the root graph share a schema? Inline a shared body and compare routes, visit identities, and diagnostic locations.
- **[Values and expressions](types-and-bindings.md).** What can a guard read after a branch skips a test? Try a small set of expressions and a restricted evaluator. Check whether each can explain a missing report before execution.
- **[Interpreter input](intermediate-representation.md).** Can the interpreter use the checked syntax tree directly? Compare it with a separate representation that resolves names and expands shorthand. Trace an invalid route back to its source in both.

## Which behaviors belong to a step?

- **[Visits and limits](control-flow.mdx).** Can limit routes form a cycle that doesn't consume a visit?
- **[History queries](data-flow.md).** Can a guard tell that a check last ran on an earlier pass? Which values must the next run recover?
- **[Retry boundaries](failure-and-cancellation.md#what-repeats-after-a-failure).** Which recovery policies can authors configure? Can collection resume after the worker loses its files? Which deadline governs a receipt lookup?
- **[Retry eligibility](failure-and-cancellation.md).** When does the clock start? Can the author bound scheduling, start, or completion? Queue a retry before the cutoff and deliver it a day later.
- **[Containment](core-language.md#which-steps-can-contain-graphs).** Can built-in scopes express a review panel with a quorum and safe cleanup? Try a stop while a batch still has queued work.
- **[Step lifecycle](dynamic-semantics.mdx#step-lifecycle).** Which bindings run before the guard? Which hooks can repeat? Can a hook own a nested graph? Which embedded script languages can the checker analyze?
- **[Attempt inputs](dynamic-semantics.mdx).** Can a retry use feedback from the previous attempt while retaining the original visit input? Which operations can repeat after an uncertain result?

## Which rules belong in the language?

- **[Core rules](core-language.md).** Can one machine-readable specification drive examples, derivation trees, and a stepper? Try a choice with two possible next steps. Can a reader see why each step qualifies?
- **[Operations](extensions.md).** Do agent tasks, shell commands or direct Activity calls need their own rules? Lose a launch reply and try to stop the work without launching a second copy.
- **[Workflow artifacts](extensions.md#workflow-artifacts).** Who sets the threshold for automatic storage? How does replay recover a value that a guard needs? How long must a workflow artifact survive? Who stages inputs and retains outputs when a retry changes workers? What does the storage adapter need to recover a lost upload receipt?
- **[Policy](extensions.md#where-does-policy-come-from).** How much of Cedar should the language understand? Change the policy after a workflow checks it. Which service checks authority when the action starts?
- **[Events and waits](events-and-waits.md).** Can one instruction cover answers before the wait, after the deadline, and on a retry? Deliver an answer at the deadline and change runs before the workflow reads it.

## What must carry over between runs?

- **[Instance identity](instance-lifecycle.md).** When does a new run continue an instance? Start the same definition twice and deliver an answer for only one instance.
- **[Configuration](configuration.md).** Can the interpreter resume a join after two checks finish and a third branch starts waiting? Compare the possible next steps on both sides of the handoff.
- **[History](instance-history.md).** Which decisions can a reader reconstruct from Temporal events alone? Try two pure steps between calls to an Activity.
- **[Persistence and replay](replay.md).** Which definition, operation contracts, pending commands and receipts must the interpreter keep across restarts and runs? Send two different answers with the same request ID on either side of the handoff.
- **[Effects](effects.md).** Who resolves an uncertain write? Delay the original request until after a retry succeeds. Can an operator find both receipts and see the risk before authorizing another attempt?
- **[Concurrency](concurrency.md).** Can a parent report the first success before the [scope finishes](invariants.md#check-execution-and-recovery)? When can the next task reuse a workspace? Let the losing task acknowledge cancellation and then write again.
- **[Recovery](failure-and-cancellation.md).** What must the caller learn when cleanup also fails? Cancel a task after it creates a file and deny the removal twice. Can a replacement worker find the remaining work?
- **[Child workflows](child-workflows.md).** Who can stop a child after its parent finishes? Try the same stop before and after a worker restart.

## What can a tool establish?

- **[Properties](checking-definitions.md).** Which facts can the checker infer and which invariants must an author supply? Remove publication from a workflow. Does a progress check catch the omission even when every safety check passes?
- **[Extension contracts](extensions.md#what-can-the-checker-assume).** What evidence does each check need? Remove the retry guarantee from an operation and identify which conclusions the checker must withdraw.
- **[Conformance](conformance.md).** Which observations let a tester compare a model with a Temporal execution? Try a run that passes replay but accepts an answer for the wrong question.
- **[Interfaces](rest-api.md).** How should the API and [agent tools](agent-tools.md) distinguish definitions, instances, and system workflows? Start one definition twice and a system workflow once. What can a caller list, inspect, and stop?
