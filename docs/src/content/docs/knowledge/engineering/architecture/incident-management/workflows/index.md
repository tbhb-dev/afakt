---
type: Index
title: Workflows of incident management
description: How Temporal workflows take an incident from its first signal to its end. Covers who starts which workflow, how agents get their part, what starts late after an outage of the server, pauses and stops, and what the model still lacks.
status: draft
updated: "2026-12-29"
tags: [afakt, incident-management, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflows of incident management

The [incident model](../index.md) says which records there are. These pages say what moves them. For that, afakt has two workflows in Temporal. None of it has code yet, and everything on these pages is a proposal.

| Workflow | One run takes care of | It ends when |
| --- | --- | --- |
| [Incident](incident.md) | One incident, from its first signal to its end | The incident is `closed` or `dismissed` |
| [Report](report.md) | One accepted report by a stranger about a release | Somebody knows whether the effect is real |

**They don't give anybody more rights.** Whatever alters a product is an action that one of the incident's alarms allows, a [containment](../../change-management/permission.md#containment), a [change](../../change-management/index.md), or a withdrawal. Each keeps the approvals that it always needs.

**The message to the operator isn't a workflow.** [Alarm delivery](incident.md#the-message-to-the-operator) sends it without Temporal, so it also goes out if a workflow is stuck.

## Who starts what

![The work service starts the report workflow for an accepted report, and the incident workflow for each new incident. A report with an effect that an agent has seen goes back to the work service as a signal. When an incident opens, the work service also starts the workflow that copies its logs. The incident workflow starts a review for each containment. It also writes changes, withdrawals, work items, questions, and the cases of problems, whose own areas start the workflows. Dashed lines mark everything that these pages don't describe.](./starts.d2)

Each kind of start has one starter, as in [work management](../../work-management/workflows/index.md#who-starts-what):

| Start | Only starter | When |
| --- | --- | --- |
| Incident workflow | The work service | An incident is `open` or `restored` |
| Report workflow | The work service | Somebody with access has accepted a stranger's report about a release that people can install |
| Work of the kind `respond` | The incident workflow | The incident needs its next step, or its summary |
| Work of the kind `verify`, for an end condition | The incident workflow | No program can check it |
| Work of the kind `reproduce` | The report workflow for a report, and the incident workflow for an end condition | A release has to show whether it has the effect |
| Review of a containment | The incident workflow | The server has contained something |
| Change, work item, or question workflow | The work service, as for every one of these records | The incident workflow has written the record |
| Problem workflow, and the attempts of a withdrawal | Their own areas | The same |
| The [copy of the logs](incident.md#evidence-before-a-step), a workflow of problem management | The work service | An incident opens |

**Anybody with a [signal](../incidents.md#signals) only writes it.** In the same transaction, it joins an incident or [opens one](incident.md#signals). The work service then sees an open incident, and starts its workflow.

**In these cases, two starters could meet:**

- **An alarm that belongs to an incident doesn't get an agent of its own.** If an agent already works on it, that one finishes, and leaves its notes to the responder.
- **An open change belongs to its own workflow.** The incident workflow only watches it. It never prepares, reviews, or repeats one.
- **For an incident, only this workflow calls `AddCase`.** The call finds the problem or opens one, and the problem's own workflow starts from that record.
- **A report and an incident can be about the same failure.** There's [one work item for the repair](incident.md#one-work-item-for-the-repair), and whoever comes second links to it.

## How they work

The [rules of work management](../../work-management/workflows/index.md#how-they-work) apply here too. The records decide, the only signal is `wake`, and the look at everything open sends it as well. These workflows run on the Temporal worker in the server.

What's different:

- **Checks move an incident, and not only results of work.** They come from [detectors](../../fdir/detectors.md) and environments, and run without a workflow.
- **Incidents go first.** Their launches, reviews, and changes come before all other work that waits for the same thing.
- **After the third failed launch, there's no question.** The operator [gets the incident](incident.md#when-no-agent-can-go-on) in place of one, because one message is enough.

## Agents

A workflow never creates a launch. It uses the [calls for agents](../../work-management/workflows/index.md#agents-and-their-launches), and writes the agent's ID to its record between `CreateAgent` and `Wait`. A launch has one subject:

| Work | Subject | Agent |
| --- | --- | --- |
| `respond` | The incident (proposed) | First a new one, and then the same for each next step |
| `verify` | The end condition | Each time a new one, which had no part in the response |
| `reproduce` | The report, or the end condition (proposed) | Each time a new one, without secrets |
| `review` | The review | [For each review a new one](../../work-management/workflows/review.md#who-may-review), and never the responder |

**The responder stays,** because it knows what it has tried. A new one takes over in these cases:

1. An agent behind a [suspect](../response.md#agents-that-may-be-the-cause) is the same one. That includes a suspect that appears later.
2. The next step needs an `action` of an alarm that joined later. The rights of an agent [never grow](../../agents/identity.md).
3. Its last two launches have failed.
4. Somebody has deleted it, or its provider is down.

**In the first build, an agent has one launch,** and its answer is the result. That's enough here, because each launch ends with [one step for the server](incident.md#steps). Until `Send` exists, each launch gets a new agent with the timeline and all notes.

**A `respond` launch gets** the signals, the timeline, the suspects, the checks with their results, the procedures of its alarms, and the workarounds of the problem with the same key.

### Limits for agents

**Logs and reports are input that nobody trusts.** Either can contain a stranger's text with orders for an agent. If an agent follows them, these limits apply:

- **A launch only reads, and leaves a result.** The server does the step. It compares the step with the agent's rights, and before each try it looks for a stop.
- **Most steps need a yes from somebody else.** Without one, a responder can have an alarm's approved `action` or a [routine procedure](../../change-management/permission.md#routine-procedures) carried out. It can also contain damage and withdraw a release.
- **Logs come [without what looks like a secret](../../problem-management/causes.md#an-investigation).** Patterns miss some, and for that reason the agent's network allows only its model and afakt's own tools.
- **A responder never gets the text of a report.** Only the agent for `reproduce` does. Its workload is empty and has no secrets, and its result is a form with fixed choices.

An agent can still do damage, such as turning off a product that works. The [faults](incident.md#faults) say what shows that. The [threat model](../../../security/threat-model/index.md) covers the workload itself.

## While the server is down

Workflows stand still then. The [watchdog](../../fdir/watchdog.md) tells the operator, and starts an agent of its own. Agents and attempts on other computers can go on, but nobody reads their results until the server is back.

After the start, this comes late:

| What | What happens after the start |
| --- | --- |
| The incident for this outage | If a product failed its users because of it, the server writes the incident from the watchdog's report, with the real time of its beginning. The operator has heard about it already, so there's no second message. If its checks pass at once, what's missing is the summary and the problem |
| New alarms and events | The detectors look at every condition again. An incident then begins later in the record than for its users |
| The hold of an incident that nobody had noticed | It starts with the incident. Until the server has looked at the alarms and the environments once, it doesn't start a change (proposed) |
| The next step of an open incident | The workflow goes on from the same place. A step without a result comes first |
| The message to the operator | A time that ended meanwhile counts as over, and the message goes out at once |
| The time to watch | The hours without results don't count. The incident closes later by that time |

**If only Temporal is down,** the server can still open incidents, with their holds. No agent can start, so alarm delivery treats each open incident as handed over.

## Pauses, stops, and cancellation

| What happens | Incident workflow | Report workflow |
| --- | --- | --- |
| Somebody [pauses](../../work-management/waiting.md#pauses) the record | It doesn't start a launch or a step. What runs can finish. The checks, the hold, and the time go on. A result counts after the pause | It doesn't start a launch |
| Somebody stops an agent | The incident gets a pause in the name of whoever did that | The item gets the pause |
| The operator stops everything, or safe mode begins | Its agents stop in the first case. An open incident is `handed-over`, because agents can't start. Actions don't start either. The operator can still have a release withdrawn. The checks go on | Its agent stops in the first case. It starts nothing until the operator has ended safe mode |
| Somebody cancels the workflow itself | It passes that on to its agents and reviews, and waits until they have stopped. The next wake starts it again. Whoever wants an incident to end [closes or dismisses it](incident.md#ended-by-the-operator) | The same. Whoever wants it to end drops the item |
| The workflow fails | Its agent goes on. The next wake starts the workflow again, and it finds its state in the records | The same |

**A change goes on after a pause or a stop of the incident,** as its own area says. It has a pause of its own.

## Time limits

The [limits of work management](../../work-management/workflows/index.md#time-limits) also apply here. These are new, and first guesses:

| Kind of step | One try | Total for the tries |
| --- | --- | --- |
| `TakeAction`, `Contain` | 1 minute | 5 minutes, and then the result is `unknown` |
| The wait for the [copy of the logs](incident.md#evidence-before-a-step) | 1 minute | 1 minute, and then the step starts |
| An activity that only waits, for example for an agent | 5 minutes, with a heartbeat every 30 seconds | No limit on its tries. The launch that it waits for has one |
| A launch for `respond` | 20 minutes | The third failure in a row leads to the handover |
| A launch for `reproduce` or `verify` | 30 minutes | The third failure in a row leads to the handover, or to a question about the report |

## Gaps in the model

The workflows need more than the [incident model](../index.md) has today. Each is a proposal, with its reason on the page.

| Gap | Proposal |
| --- | --- |
| Who [carries out a step](incident.md#steps)? | The server. The agent picks one step in its result, and its launch ends |
| Which part has the [time for the message](incident.md#the-message-to-the-operator)? | A new field of the incident, from its opening on. Another one has the time and the reason of the handover |
| Do agents [go on when the time is over](incident.md#the-message-to-the-operator)? | Yes, with the tries that they have left |
| Which number of [steps without an effect](incident.md#moves) leads to a handover? | Three, as for launches |
| Who is the responder? | An agent or a person, and no longer a launch |
| When does the [hold](incident.md#the-hold-while-its-open) begin and end? | In the same transaction as the state. After going back to an earlier release, another hold follows without a gap |
| When can a responder [dismiss an incident](incident.md#not-an-incident)? | Only if no check has ever shown trouble for users |
| Can the operator [close an incident with something missing](incident.md#ended-by-the-operator)? | Yes, with a reason. The draft [requirement](../../../../../../../requirements/server/work-service/incident-leaves-nothing.yaml) has that exception. The cleanup stays |
| When can [two incidents become one](incident.md#duplicate-incidents)? | As long as neither is over. It doesn't matter whether a check has failed for users. The holds, checks, and temporary steps move together |
| Who hears about an [alarm that needs a person](incident.md#the-message-to-the-operator)? | The operator, at once, also while an agent responds |
| What starts if an incident [gets worse after three failed launches](incident.md#when-no-agent-can-go-on)? | Nothing. The operator gets another message |
| What does a report about a [hosted service](report.md) open? | Nothing by itself |

### Gaps in other areas

| Area | Gap | Proposal |
| --- | --- | --- |
| Changes | Which changes count as [the incident's own](incident.md#steps)? | Those that it wrote, and those that bring a release with its repair into one of its environments |
| Changes | How does afakt learn that a [routine procedure](../../change-management/permission.md#when-it-stops-being-routine) caused an incident? | The incident says which suspect started it. The change area reads that |
| Releases | Where does a withdrawal begin? | With a record that anybody with the right can write. The workflow of the release starts its attempts, and says when each destination is through |
| Releases | What ends the hold after going back? | The first release that contains the pulls of the `defect` |
| Problems | Who writes the problem for an incident? | Only `AddCase`, a call of the problem area. The incident workflow calls it [at two moments](incident.md#after-the-product-works-again). How it compares two failures is up to the problem area, and so is everything after that |
| Problems | Who keeps the logs? | The problem area, in [one copy](incident.md#evidence-before-a-step) for each failure, from the opening of the incident on |
| Problems | Where does the use of a workaround go? | The incident workflow writes it to the problem, with what it did. The problem area only reads it |
| Work items | Does an item [lose its origin](../../work-management/origins.md#rights-of-each-origin) when its incident closes? | No. The incident must not be over when somebody writes the item |
| Work items | What happens to the item of a report after the [repair that blocked it](incident.md#one-work-item-for-the-repair)? | It goes to `verifying` first. A build starts only if a criterion fails |
| Reviews | Can a containment be the [subject of a review](../../work-management/reviews.md#reviews)? | Yes, with the question whether the damage called for it, and who undoes it |
| Waits | Which [rows](../../work-management/waiting.md#kinds-of-wait) are missing? | The operator, for an incident that they have: 1 day. A step of an incident: none, because the change or the release has its own |
| Alarms | Who starts an agent for an alarm? | Only the alarm area, and only for an alarm without an incident |

## Not on these pages

- **CI, and how a release gets onto the computers of an environment.** Nobody has decided yet whether deployments get an area of their own. For an incident, a deployment is a change like any other.
- **Objectives for service levels.** They [raise alarms](../../service-levels/budgets.md#incidents), and an incident sees only those.

## Open questions

1. **Does a responder pick only one step for each launch?** The proposal is yes. It costs the start of another launch for each step, about a minute. With the other choice, one launch goes on through all steps. That needs tools inside the workload for requests to the server.
2. **Do reports need a workflow of their own?** The proposal is yes. Before the trial, there's no incident, and the work item workflow shouldn't have to know about releases.
