---
type: Architecture
title: Checking workflow definitions
description: How people and agents could find a mistake in a workflow definition and check a correction before running it.
x-afakt-id: 01mb728tryfdeb0pjc0hxbq96d
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T22:07:02Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Checking definitions, order: 17.5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Checking workflow definitions

An agent edits a workflow so a test can skip a draft. The next step still publishes the test report. What should the agent find out before it runs the workflow?

## What can the checker infer?

Suppose the test returns either a report or a skipped outcome. Only the first outcome includes a report. [Static analysis](static-semantics.md) could flag the use of the report on a path that skips the test. The author could move publication into the branch that receives the report.

A [diagnostic](diagnostics.md) should point to the use in the author's definition and the branch that skips the test. Give tools a stable rule ID and locations for both. If the checker can produce a failing input, include it so the agent can try the same draft again without posting anything.

## What does the author need to say?

A report from yesterday's revision might have the right type. Should the workflow publish it for today's revision? An author could declare an invariant alongside the definition. Whenever the workflow requests publication, the report must cover the revision the workflow considers current at that step.

That rule would also pass if the workflow never requested publication. Pair it with a progress property. Once a test produces a report for the current revision, the workflow must request publication of that report at some later step. Assume no revision change or cancellation. The scheduler must give ready steps a turn.

Both properties concern the request. To check what the service actually published, observe the service. An independent reviewer should check that the properties capture what the caller needs.

## How could the author challenge the definition?

Use these examples to compare candidate checks for a workflow before running it against live services. Check [interpreter conformance](conformance.md) separately.

- **Simulation.** Script the test results. Compare the [traces](computational-model.mdx) of the requests for a draft and for a revision ready to publish.
- **Property-based testing.** Generate revision changes and reports. Reduce a failing case to the shortest sequence the tool can find that still violates the invariant.
- **Symbolic execution.** Under what conditions can the workflow request publication of an old report? Look for an input that meets them together.
- **Bounded model checking.** Explore the possible orders of two revisions and their test results. Record the event bound and the scheduling assumptions with the result.
- **Fault injection.** Delay the first report until the second revision becomes current. Deliver the old result twice.
- **Mutation testing.** Remove the revision check. Does the same example now expose the stale request? Remove publication instead and check progress under the stated assumptions.
- **Behavioral comparison.** Give the old and edited definitions the same events. Show the author the first difference in the requests. Was that change intentional?

For each check, show which inputs and paths it covered. If a search stops at a limit, tell the author which question remains open. Keep a failing trace with the definition revision and the assumptions needed to reproduce it.

## How much work does a property cost?

Try the same edit in each proposed [authoring format](concrete-syntax.md). Start with the original workflow. Have an agent declare the revision invariant before it edits the workflow to let a draft skip the test. Can it keep the property intact when it moves the publication step?

Count the tokens the agent reads and writes. Measure the time to the first useful finding and the number of correction attempts. Compare those costs only for solutions that accept a valid request and expose the stale one. A short property that misses the fault fails the task.

Could the checker infer which paths supply a report and let the author state the revision rule once? That would save the author from repeating the rule at each call site. The syntax for declaring properties remains open.
