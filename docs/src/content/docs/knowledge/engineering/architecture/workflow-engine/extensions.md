---
type: Architecture
title: Extension points
description: What an extension must tell the interpreter and the checker.
x-afakt-id: 01mb6kpv6rej4azqy2fg2cxhvk
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-31T22:36:26Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Extension points, order: 20}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Extension points

Suppose the agent service starts a review task and the workflow loses the reply. Can a retry launch a second agent?

Separate what an author writes from what the interpreter can control and what the service promises. A concise instruction for starting a review could use the same [core rules](core-language.md) as other calls.

## Who runs the work?

A Temporal Activity can finish while an agent still works.

Suppose a registered operation uses an Activity to submit the task to afakt. Alongside the input and result types, describe how a caller uses the task ID to observe a result or request a stop. Can the caller recover that ID if the first reply goes missing?

Compare that contract with running a shell command through the workload service. Both may need separate evidence that a workspace is safe to reuse. A process can acknowledge cancellation while a writer it started still holds the file open.

Should authors also be able to call a Temporal Activity directly? Try the same lost reply. An Activity name and a result type alone tell the checker little about what a second attempt can change.

## What can an expression do?

If the interpreter embeds a language such as Starlark, which functions can it call? Try a deterministic calculation with a limit on the work it can do. A function that starts a process would need to declare that effect even if it returns only a number.

## Where does policy come from?

Consider making [Cedar](../../../terms/cedar.md) part of the language. A checker could check the principal, action, resource, and context against a schema. An adapter could supply the policies and entity data. Which sources can the host trust, and how can a simulation select a fixed revision of each?

[Cedar returns a decision and diagnostics](https://docs.cedarpolicy.com/auth/authorization.html). Define separately how afakt handles errors and tells the caller about obligations, such as collecting a review. Can the workflow handle a refusal, an unavailable decision and each obligation it might receive?

Suppose a policy permits a launch and changes while the workflow waits. The checker can inspect every path to the launch request. The [service that acts](principles.md#keep-authority-with-the-service-that-grants-it) still has to check authority for the launch. Test that boundary by removing the workflow check and trying the request again.

## What can the checker assume?

Describe each extension once so an author can reuse its contract across workflows. Try these checks against the agent launch.

| Part of the contract | Question for the tool |
| --- | --- |
| Inputs and outcomes | Can a step use a task ID after a refusal? |
| Effects and identity | Which attempts refer to the same task? Can one task start two processes? |
| Possible transitions | If the caller sees a timeout, could the task still be running? |
| Assumptions and guarantees | How long must the service remember a request to prevent a second launch? |
| Simulation | Can a test delay the first reply until after the retry? |
| Conformance | Do the service records show a launch the model rules out? |

A simulator can choose one outcome for a test. A checker that claims a property for every allowed run must account for all outcomes the contract permits. If the contract says nothing about repeated launches, allow for duplicates in the analysis. Report which conclusions depend on a stronger promise. The checker can still flag a missing task ID.

Apply the same test to [event sources](events-and-waits.md) and policy sources. Which guarantees can the host enforce? Which assumptions must the author see beside a [verification result](checking-definitions.md)?
