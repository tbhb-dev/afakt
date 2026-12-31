---
type: Architecture
title: Incident workflow
description: How afakt takes one incident from its first signal to its end, with the states and moves of the workflow.
x-afakt-id: 01mb0eakq0e78830xz3ahsvj76
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:23:03Z"
tags: [afakt, incident-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
x-afakt-relations:
  describes:
    - ../../../../../../../../requirements/server/work-service/incident-leaves-nothing.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Incident workflow

This workflow takes one [incident](../../incidents.md) from `open` to `closed`. A [responder](../../response.md) picks one step after the other, and the server does it. Checks decide whether the product works again. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [work service](../index.md#who-starts-what), as soon as an incident is there |
| ID | `incident/INCIDENT`, with the ID of the incident's record |
| Ends | With the incident `closed` or `dismissed`. Neither opens again |
| Starts | Agents for `respond`, `Verify`, and `reproduce`, and a review of each containment. Everything else that it needs, it writes as a record, and [others start the work](../index.md#who-starts-what) |

These pages have the rest:

- [Signals](signals.md)
- [Steps](steps.md)
- [The operator](operator.md)
- [The end](end.md)
- [Activities and waits](activities.md)
- [Faults](faults.md)

## States

![An incident starts in responding. A step for the server leads to acting, and an outage outside or a repair to waiting. If no agent can go on, the incident is handed over. A false alarm or a duplicate is dismissed. After a step, or once a wait is over, checking follows. If a check still fails, the next step is up to responding, or to the operator after the third step without an effect. Acting leads back to responding after a containment or a refusal, and to handed-over if the step needs the operator. From there, an answer leads to responding, and a step that the operator picks to acting. When every check passes, watching begins. If a check fails again, responding follows. After a day, the incident is closing, and it's closed when the conditions hold.](./states.d2)

| State of the record | State | What happens |
| --- | --- | --- |
| `open` | `responding` | An agent for `respond` looks at the incident, and picks [the next step](steps.md#steps) |
| `open` | `acting` | The server does that step, or waits for the change or the withdrawal behind it. If the step would destroy logs, the server [saves them first](steps.md#evidence-before-a-step) |
| `open` | `waiting` | Nothing in the incident can help. An outage outside has to end, or a repair of the code has to be in use |
| `open` | `checking` | The [end condition](../../incidents.md#end-condition) shows whether the step helped |
| `open` | `handed-over` | The operator has the incident, because agents can't go on or because they want to do it |
| `restored` | `watching` | The end condition holds. For a day, afakt watches whether that lasts, and [what's left](end.md#after-the-product-works-again) gets its records |
| `restored` | `closing` | The day is over. A condition for the end may still be missing |

The checks go on in every state. The diagram shows each move only from the state where most of them start. The table also has the other states, the way back from `closing`, and what the operator can do at any time.

## Moves

“Starts `respond`” means a new agent the first time. After that, [the same one](../common-rules.md#agents) gets the work, as long as it may.

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The incident is `open` | `responding` | Runs `ReadProblem`, and then starts `respond` with the workarounds |
| `responding` | The responder picks an action, a containment, a change, or a withdrawal | `acting` | Does it, or writes the record for it. Before anything that would destroy logs, runs [`SaveEvidence`](steps.md#evidence-before-a-step) |
| `responding` | Only the end of an outage outside or a repair of the code can help | `waiting` | Stores what it waits for. For a repair, it links to [the work item for it](steps.md#one-work-item-for-the-repair), or writes a `Defect` |
| `responding`, `watching` | The responder says that it isn't an incident, and the [conditions for that](end.md#not-an-incident) hold | `dismissed` | Runs `DismissIncident` |
| `responding`, `watching` | The responder says that it's the same as an earlier incident, and it meets the [conditions for a merge](signals.md#duplicate-incidents) | `dismissed` | Runs `MergeIncidents` |
| `responding` | The launch left nothing that afakt can use | `responding` | Counts a failed launch, and starts the next one with the timeline |
| `responding` | The responder has a question or gives up, a third launch in a row has failed, or [no agent can start](operator.md#when-no-agent-can-go-on) | `handed-over` | Runs `HandOver` with the reason |
| `acting` | The step is over | `checking` | Runs the checks |
| `acting` | The step only contained something, or it didn't happen, such as a change that somebody dropped | `responding` | Starts `respond` with the result or the reason |
| `acting`, `waiting` | What it waits for needs an answer from the operator | `handed-over` | Runs `HandOver` with the open question |
| `waiting` | The outage is over, or the release with the repair is in use | `checking` | Runs the checks |
| `waiting` | The incident gets worse, or somebody dropped the work item for the repair | `responding` | Starts `respond` with that |
| `checking` | A check still fails or has no result after [its time](activities.md#signals-and-waits) | `responding` | After a step, counts one without an effect. Starts `respond` with the results |
| `checking` | The same, but it's the third step without an effect, or the operator has the incident | `handed-over` | Runs `HandOver`, if the operator doesn't have it yet |
| `handed-over` | The operator picks a step | `acting` | The same as for a step by the responder, under the same rules |
| `handed-over` | The operator has answered what the step or the wait needed | `acting` or `waiting` | Goes on as before |
| `handed-over` | The operator answers the responder, or gives the incident back | `responding` | Starts `respond` with their words. All counts start again |
| `handed-over` | The incident gets worse, or there was no agent and now one can start. The operator hasn't taken over, and fewer than three launches in a row have failed | `responding` | Starts `respond` |
| `handed-over` | The incident gets worse after the third failed launch in a row | `handed-over` | Starts nothing. The operator gets [another message](operator.md#the-message-to-the-operator) |
| `responding`, `waiting`, `handed-over`, `checking` | The [end condition](end.md#checks-for-the-end) holds | `watching` | Runs `SetRestored`. If [nobody knows the cause](end.md#after-the-product-works-again), runs `AddCase` at once. Starts `respond` for the summary |
| `watching`, `closing` | A check fails again | `responding` | Runs `OpenAgain`, and starts `respond` with what's new |
| `watching`, `closing` | A check fails again, for the third time or while the operator has the incident | `handed-over` | Runs `OpenAgain`, and then `HandOver` if the operator doesn't have it yet |
| `watching` | The [time to watch](end.md#after-the-product-works-again) is over | `closing` | Runs `AddCase` if no `Defect` has an approval and there's no case yet. Works out what's missing |
| `closing` | The [conditions for closed](../../incidents.md#conditions-for-closed) hold | `closed` | Runs `CloseIncident` |
| Any while the record is `open` | The operator takes over | `handed-over` | Starts nothing more. A step that's under way goes on to its end |
| Any | The operator [ends it](end.md#ended-by-the-operator) with a reason, or merges it | `closed` or `dismissed` | Keeps the cleanup of its temporary steps. Cancels its agents and reviews, and waits until they have stopped |

**An incident gets worse** when its level goes up, or when a second place joins. Only these two count. Otherwise, an alarm that comes and goes would start launches without an end.

**A step always runs to its end,** even if the end condition holds in the meantime. Nobody leaves a change halfway.

**Sometimes a launch is too late.** The end condition holds before it's over, or the operator takes over. Its notes still count then. The server leaves out its step, which the operator sees as a recommendation.

## Departures from the response page

[Response to incidents](../../response.md) describes some steps differently. These pages propose the following instead:

| Response to incidents | Here | Why |
| --- | --- | --- |
| The responder undoes a step without an effect before the next one | The step can stay, with a reason | Undoing can do harm too, such as when a newer release has already changed the data. What stays counts as temporary, so somebody has to end it |
| The responder takes its steps itself | It picks one, and the server does it | Steps can't overlap, and the server compares each one with the agent's rights |
| With the level `today`, the operator hears about it at the handover | Also at once, if an alarm needs a person | No agent can end that one, so users would wait for nothing |
| An agent hands over when the time is over | The operator gets the message, and the agents go on | Users shouldn't have to wait through quiet hours |
| If the damage grows without an answer, the responder can turn the product off | Not after three failed launches in a row | Another launch would probably fail too |

## Open questions

1. **Do the agents go on when the time is over?** The proposal is yes, with the tries that they have left. The other choice is to stop at that moment, and [Response to incidents](../../response.md#handover) can mean that too. It saves launches, but then users wait for the operator, even through quiet hours.
2. **Does an agent that has handed over still get a launch if the incident gets worse?** The proposal is yes, because the damage may grow at night. The operator stops that by taking over. After three failed launches in a row, the answer is no.
3. **May the operator close an incident with something missing?** The proposal is yes, with a reason. Otherwise, a broken check could keep one open forever. The draft [requirement](../../../../../../../../requirements/server/work-service/incident-leaves-nothing.yaml) already has that exception.
