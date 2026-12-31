---
type: Architecture
title: Common rules of the incident management workflows
description: How the incident workflow wakes and gets agents their part, with outages of the server, pauses, stops, and time limits.
x-afakt-id: 01mb12wmtdf839j6n1acc8r375
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:23:03Z"
tags: [afakt, incident-management, workflows, architecture]
sidebar: {label: Common rules, order: 11}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Common rules of the incident management workflows

This page has the rules that the [workflows of incident management](index.md) share.

## How they work

The [rules of work management](../../work-management/workflows/common-rules.md#how-they-work) apply here too. The records decide, the only signal is `wake`, and the look at everything open sends it as well. The incident workflow runs on the Temporal worker in the server.

What's different:

- **Checks move an incident, and not only results of work.** They come from [detectors](../../fdir/detectors.md) and environments, and run without a workflow.
- **Incidents go first.** Their launches, reviews, and changes come before all other work that waits for the same thing.
- **After the third failed launch, there's no question.** The operator [gets the incident](incident/operator.md#when-no-agent-can-go-on) in place of one, because one message is enough.

## Agents

A workflow never creates a launch. It uses the [calls for agents](../../work-management/workflows/agents.md#agents-and-their-launches), and writes the agent's ID to its record between `CreateAgent` and `Wait`. A launch has one subject:

| Work | Subject | Agent |
| --- | --- | --- |
| `respond` | The incident (proposed) | First a new one, and then the same for each next step |
| `Verify` | The end condition | Each time a new one, which had no part in the response |
| `reproduce` | The end condition (proposed) | Each time a new one, without secrets |
| `Review` | The review | [For each review a new one](../../work-management/workflows/review/reviewers.md#who-may-review), and never the responder |

**The responder stays,** because it knows what it has tried. A new one takes over in these cases:

1. An agent behind a [suspect](../response.md#agents-that-may-be-the-cause) is the same one. That includes a suspect that appears later.
2. The next step needs an `action` of an alarm that joined later. The current responder can use approved actions only for the alarms it started with. A new responder gets access to the action for the next step.
3. Its last two launches have failed.
4. Somebody has deleted it, or its provider is down.

**In the first build, an agent has one launch,** and its answer is the result. That's enough here, because each launch ends with [one step for the server](incident/steps.md#steps). Until `Send` exists, each launch gets a new agent with the timeline and all notes.

**Each launch for `respond` gets** the signals, the timeline, the suspects, the checks with their results, the procedures of its alarms, and the workarounds of the problem with the same key.

### Limits for agents

**Logs and reports are input that nobody trusts.** Either can contain a stranger's text with orders for an agent. If an agent follows them, these limits apply:

- **An agent only reads, and each launch leaves a result.** The server does the step. It compares the step with the agent's rights, and before each try it looks for a stop.
- **Most steps need a yes from somebody else.** Without one, a responder can have an alarm's approved `action` or a [routine procedure](../../change-management/permission.md#routine-procedures) carried out. It can also contain damage and withdraw a release.
- **Logs come [without what looks like a secret](../../problem-management/causes.md#an-investigation).** Patterns miss some, and for that reason the agent's network allows only its model and afakt's own tools.
- **A responder never gets the text of a report.** Only the agent for `reproduce` does. Its workload is empty and has no secrets, and its result is a form with fixed choices.

An agent can still do damage, such as turning off a product that works. The [faults](incident/faults.md#faults) say what shows that. The [threat model](../../../security/threat-model/index.md) covers the workload itself.

## While the server is down

Workflows stand still then. The [watchdog](../../fdir/watchdog.md) tells the operator, and starts an agent of its own. Agents and attempts on other computers can go on, but nobody reads their results until the server is back.

After the start, this comes late:

| What | What happens after the start |
| --- | --- |
| The incident for this outage | If a product failed its users because of it, the server writes the incident from the watchdog's report, with the real time of its beginning. The operator has heard about it already, so there's no second message. If its checks pass at once, the workflow opens a problem, because nobody knows the cause. What's missing then is the summary |
| New alarms and events | The detectors look at every condition again. An incident then begins later in the record than for its users |
| The hold of an incident that nobody had noticed | It starts with the incident. Until the server has looked at the alarms and the environments once, it doesn't start a change (proposed) |
| The next step of an open incident | The workflow goes on from the same place. A step without a result comes first |
| The message to the operator | A time that ended meanwhile counts as over, and the message goes out at once |
| The time to watch | The hours without results don't count. The incident closes later by that time |

**If only Temporal is down,** the server can still open incidents, with their holds. No agent can start, so alarm delivery treats each open incident as handed over.

## Pauses, stops, and cancellation

| What happens | Incident workflow |
| --- | --- |
| Somebody [pauses](../../work-management/waiting.md#pauses) the record | It doesn't start a launch or a step. What runs can finish. The checks, the hold, and the time go on. A result counts after the pause |
| Somebody cancels a task or interrupts a conversation for the responder or any other agent on the incident | The incident gets a pause in the name of whoever did that |
| The operator stops everything, or safe mode begins | Its agents stop in the first case. An open incident is `handed-over`, because agents can't start. Actions don't start either. The operator can still have a release withdrawn. The checks go on |
| Somebody cancels the workflow itself | It passes that on to its agents and reviews, and waits until they have stopped. The next wake starts it again. Whoever wants an incident to end [closes or dismisses it](incident/end.md#ended-by-the-operator) |
| The workflow fails | Its agent goes on. The next wake starts the workflow again, and it finds its state in the records |

**A change goes on after a pause or a stop of the incident,** as its own area says. It has a pause of its own. The incident workflow still [saves the logs](incident/steps.md#evidence-before-a-step) before it.

## Time limits

The [limits of work management](../../work-management/workflows/common-rules.md#time-limits) also apply here. These are new, and first guesses:

| Kind of step | One try | Total for the tries |
| --- | --- | --- |
| `TakeAction`, `Contain` | 1 minute | 5 minutes, and then the result is `unknown` |
| `SaveEvidence`, [before a step](incident/steps.md#evidence-before-a-step) that would destroy logs | 1 minute | 1 minute, and then the step starts |
| An activity that only waits, for example for an agent | 5 minutes, with a heartbeat every 30 seconds | No limit on its tries. The launch that it waits for has one |
| A launch for `respond` | 20 minutes | The third failure in a row leads to the handover |
| A launch for `reproduce` or `Verify` | 30 minutes | The third failure in a row leads to the handover |
