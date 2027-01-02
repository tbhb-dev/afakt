---
type: Architecture
title: Attempt workflow
description: How afakt carries out one version of a change's steps, with the states and moves of the workflow.
x-afakt-id: 01mb0a1yj6e3j8x78bvvwjr04n
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:07:00Z"
tags: [afakt, change-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Attempt workflow

One run of this workflow is one [attempt](../../changes.md#attempts) to do what one version of a change's steps says. After each step comes its check. If something fails, the attempt goes back. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [change workflow](../change/index.md), as a child, after `StartAttempt` has written the attempt |
| ID | `attempt/ATTEMPT`, with the ID of the attempt's record |
| Ends | With the attempt `succeeded`, `undone`, or `halfway` |
| Starts | Agents for `operate`, one after the other |

It doesn't decide whether the change is right or allowed. That's over before it starts, and [`StartAttempt`](../change/permission.md#conditions-for-the-start) has given it the targets. If an earlier attempt of the change was `halfway`, they came from that one.

These pages have the rest:

- [Steps](steps.md)
- [Going back and stops](going-back.md)
- [Activities and waits](activities.md)
- [Faults](faults.md)

## States

![An attempt starts in acting, once it has its targets. When a step is over, checking follows. If the check passes, the next step leads back to acting. After the last check, the attempt has succeeded, or is undone if its steps led back. A step or a check that fails leads to going-back. From there, the attempt ends as undone if everything is as before, and as halfway if a way back is missing or fails. A dashed line leads from halfway to a box with the faults that can be behind it, such as a way back that fails or a person's wrong observation.](./states.d2)

| State | What happens |
| --- | --- |
| `acting` | A program, an agent, or a person does one step |
| `checking` | A program looks whether the step has worked |
| `going-back` | The ways back run, the newest step first |

The diagram leaves out an attempt that [began `halfway`](going-back.md#after-a-halfway-attempt), and the [stops](going-back.md#a-stop), which can end any attempt in each of these states. Another try and the next way back aren't there either, because the state remains the same.

The record says `running` during all three. The other states are the same in the [model](../../changes.md#attempts).

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The attempt is `running`, and has its targets | `acting` | Opens the [grant](../../permission.md#access-for-one-attempt), and begins the first step |
| `acting` | The step is over | `checking` | Runs its check |
| `acting` | A try failed, and the step has time and tries left | `acting` | Asks for [a new permit](steps.md#before-each-step), and tries again. The new try looks first whether the action has happened |
| `acting` | The step failed, its time is over, or the server refused a request of its agent | `going-back` | Runs `StoreResult` with `failed` or `unknown`, and with the cause and the time of the turn |
| `checking` | The check passes, and another step follows | `acting` | Runs `StoreResult` with `done` and the evidence, which also frees each target whose last step this was. Then it begins the next step |
| `checking` | The last check passes, and the steps led forward | `succeeded` | Runs `StoreResult` with `done` and the evidence, and then `EndAttempt` |
| `checking` | The last check passes, and the steps [led back](going-back.md#after-a-halfway-attempt) | `undone` | The same |
| `checking` | The check fails, or hasn't passed within its time | `going-back` | Runs `StoreResult` with `failed` and the evidence, and with the cause and the time of the turn |
| `going-back` | A way back has worked, and there's an earlier step | `going-back` | Runs `StoreResult` with `undone` and the evidence, and goes on with that step |
| `going-back` | Every way back has worked, and the targets are as they were before the change | `undone` | Runs `StoreResult` for the last one, and then `EndAttempt` |
| `going-back` | A way back is missing, fails, or no longer fits, or the attempt [began `halfway`](going-back.md#after-a-halfway-attempt) and is there again | `halfway` | Runs `StoreResult` if a way back has run, and then `EndAttempt`, which keeps the targets. [A person's wrong observation](../change/faults.md#faults) can end the workflow here, and so can [other faults](faults.md#faults) |
| `acting` | A [stop](going-back.md#a-stop) arrives before the first step has begun | `undone`, or `halfway` if the attempt began that way | Runs `EndAttempt` |
| `acting`, `checking`, `going-back` | A stop arrives later | `succeeded` or `undone` if there was nothing more to do, and otherwise `halfway` | Ends what's under way, as [the tables for stops](going-back.md#a-stop) say. Then it runs `StoreResult` and `EndAttempt`. After a fault of [an outside system](faults.md#faults), the end is `halfway` |

## Open questions

1. **Should one agent do all steps of an attempt?** The proposal is a new one for each step. Its rights then end with the step, but it doesn't know what the one before it has seen beyond the results.
2. **Does the attempt go back at once if a check fails that may recover?** The proposal is to wait until the end of the step's time only for “not yet”. A clear failure turns the attempt around at once.
3. **May an attempt go back while the launch of its agent is still open?** The proposal is yes, but only with programs and people, and after the grant has ended. To wait is simpler, but a target could then be half changed until a computer is back.
4. **Which requests of an agent get a credential?** The proposal is only operations from the integration's list, at the targets of the step, and over HTTPS. For whatever isn't on the list, the server doesn't add one, even if the step mentions it. The [parts for this](../../permission.md#missing-parts) are still missing. Until they exist, [every step is for a program or a person](../index.md#open-questions).
