---
type: Architecture
title: Core language
description: Which operations need a rule in the language and which can use existing rules or call an activity.
x-afakt-id: 01mb6k6zabe4rr5v5gzctz0b2g
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.2-sol
  at: "2027-01-01T00:26:00Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Core language, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Core language

An author wants to run a group of checks until one succeeds. Could a tool expand that request into simpler steps? Would the expansion start the same work and cancel the same checks if a reply arrived twice?

## When does a construct need a rule?

An answer is due at noon. Which of these designs can enforce the deadline the caller expects?

1. Expand the request into steps that wait for a notification, read the answer, and check a deadline.
2. Ask a [registered operation](extensions.md) to check the receipt against the deadline and return the outcome.
3. Give the interpreter a rule that selects an answer or expires the wait.

For each version, let the service accept an answer one second before noon and delay the notification until after noon. Compare what the caller learns, what the operator can stop and what the service records. If two versions differ, identify who had the evidence needed to choose. A new interpreter rule alone can't recover a missing receipt.

## How could a tool present the rules?

Keep the specification of the language separate from [the format authors use](concrete-syntax.md). Try writing each rule as a set of premises and a conclusion about one [transition](computational-model.mdx). Give the rule a name so a trace can refer to it.

For example, suppose the deadline applies to the time the service accepted the answer. Only an open wait can accept an answer. Check that the question IDs match and the receipt precedes the deadline. The step closes the wait and binds the answer. What evidence allows the expiry branch? A timer alone can't rule out the delayed notification.

Try storing that rule in a structured file. Could a documentation component render a derivation tree that lets a reader inspect each premise? Could a stepper use the same file to show every permitted next step and explain why a second answer no longer qualifies?

Compare the results with an independent [conformance check](conformance.md). A mistake in one shared rule could otherwise make the illustration and the interpreter agree on the wrong answer.

## Which steps can contain graphs?

Keep the rules for executing nested graphs in the core language. A step's kind determines which bodies it can contain. An [extension](extensions.md) can supply an operation or policy. An author can compose a review panel from existing operations and a parallel step. A shorthand for that panel should expand into a structure the checker can inspect.

The following kinds are candidates. A step without a child graph can still wait, fail, or move through a series of transitions.

| Candidate | Graphs in the definition | Execution question |
| --- | --- | --- |
| Call, assign, choose, receive, sleep, return, or fail | None | Which [common step behaviors](dynamic-semantics.mdx) apply? |
| Group | One body | Which parent values can it read or change? |
| For each | One body | What limits [concurrent items](concurrency.md)? |
| Parallel | Named branches | Which results let the owner finish? |
| Try | A body, handlers, and optional cleanup | Which failure reaches the caller if cleanup fails too? |

For each owner, specify the allowed number of graphs, when each starts, what state it can share, and how it returns. Define how results combine, which work stops, and who handles outstanding effects. A nested graph needn't start a Temporal child workflow.

## How can tools check the distinction?

Use a CUE schema for the structure shared by tools. Try rejecting a call with a body and a collection step without one. Then check local references and value availability across routes. Use Redex judgments to describe permitted transitions. Test that a late reply from one item can't settle another.

The experiment in `internal/modules/workflows/spec` checks observations of a wait. Run `bazel test //internal/modules/workflows/spec:cue_test` for structure. With Racket and Redex installed, run `bazel test --test_env=RACKET="$(command -v racket)" //internal/modules/workflows/spec:redex_test` for the example rules. The experiment leaves the workflow schema and deadline policy open.
