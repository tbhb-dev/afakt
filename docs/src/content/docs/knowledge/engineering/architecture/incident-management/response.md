---
type: Architecture
title: Response to incidents
description: Who works on an incident, in which order, and with which rights. Covers the handover to the operator, reports from strangers, outages, the bad release of a library, and the work for agents.
x-afakt-id: 01mayqjx0xf6ybsx53fw1t1yqr
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T16:26:23Z"
tags: [afakt, incident-management, agents, architecture]
sidebar: {label: Response, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Response to incidents

The **responder** works on an [incident](incidents.md) until users have what they need again. There's one for the whole incident, and its alarms don't get agents of their own. If possible, it's an agent. The operator can take over at any time.

This page is a proposal.

## Order of steps

Programs come first: a part of the product [repairs itself](../fdir/recovery.md), or a deployment that fails its check undoes itself. If that isn't enough, the responder goes on. The server does the first step for it:

1. **Save what a restart would delete,** such as logs. The server does that [before every step](workflows/incident/steps.md#evidence-before-a-step) that would delete some. It may take a minute (proposed), and not longer while users wait.
2. **Stop the damage** if it grows. That can mean to cut something off, or to withdraw a release.
3. **Bring back what worked.** The newest change before the beginning is the first suspect, and afakt has the list. Going back is faster and safer than a repair. The responder also gets the workarounds of the problem with the [same key](../problem-management/workflows/gaps.md#gaps-in-the-model). With nothing to go back to, the incident lasts until the repair is out.
4. **Wait for the checks.** They decide whether the step helped.
5. **Leave the rest to others.** That's [the cause, the repair, and the temporary steps](#afterward).

**It takes one step at a time.** After two at once, nobody knows which one helped. The responder undoes a step without any effect before the next one.

**It looks for the cause only as far as these steps need it.** A rollback that helps shows which change started the incident, but not why.

## Rights of the responder

**An incident gives nobody more rights.** The responder can read everything about the product, but not alter it by itself. It starts with the [procedures](../alarms/definitions.md#the-procedure) of its alarms, and may take the `actions` in their definitions. For the `actions` of a later alarm, a new agent takes over. Only a conversation can [gain rights](../agents/identity.md#rights-fixed-at-creation), through a recorded change of its profile. Workflows don't make such a change. The responder can also [contain damage](../change-management/permission.md#containment). For every other step, it requests a change or the withdrawal of a release, and the usual rules decide. A log can contain a stranger's text with orders for an agent, and this limits the harm. The responder gets logs [without their secrets](../problem-management/causes.md#an-investigation), and never the audit log. If an agent is what the incident is about, the operator reads that log.

| Step | Who decides |
| --- | --- |
| [Stop, revoke, or isolate](../change-management/permission.md#containment) something | The responder, at once |
| [Withdraw a release](../release-management/publishing.md#withdrawals) | The responder, at once. Nobody deletes anything |
| Go back to an earlier release, or start something again | The responder, if this is a [routine change](../change-management/permission.md#routine-procedures). If not, another agent reviews it first |
| Repair the code | Nobody alone. That's a [work item](../work-management/work-items.md) and a [pull](../work-management/pulls.md) with its reviews. If the [risk](../work-management/origins.md#rights-of-each-origin) is `High`, the operator has to agree too |
| Something that nobody can undo, or that costs money or alters somebody's rights | The operator |

An incident changes only the order. Its launches, reviews, and changes go first. While it's open, it puts a hold on other changes to the same environments.

## Handover

The server decides from facts when an agent hands over to the operator. These are the [conditions of the alarms](../alarms/index.md#handover-conditions), such as no time left. The time is the shortest one from its alarms, or an hour without any (proposed).

**The operator gets one message for each incident,** also if it has no alarm. With the level `now`, it comes at once. Otherwise, it comes at the handover. It goes the same way as [the one of an alarm](../alarms/delivery.md), so they can acknowledge or shelve it, and quiet hours count. The incident's alarms don't send their own, except for each one with the level `now`.

If the operator has to decide something, they get a [question](../work-management/questions.md) about the incident. They can also start each step without an agent.

**The product has to be safe without an answer.** At night, nobody may give one. If the damage grows, the responder can turn the product off.

## Agents that may be the cause

**An agent never responds to an incident that it may have caused.** afakt compares the responder with the agents behind each suspect. If one of them is the same, a different agent starts.

It's worse if an agent may have done something without permission. That's [one of the five cases](../alarms/index.md#levels) with the level `now`. afakt stops that agent and ends its access, and an agent from another provider responds, if there's one.

## Outages outside

- **The product depends on a service that's down.** If there's a way around it, that's a step. Otherwise the incident waits, without an agent at work. The checks go on, and the operator gets a message after an hour (proposed).
- **The model provider is down.** An agent that uses another provider responds. If there's none, afakt hands over to the operator at once. Programs still do their part, such as the checks and the undo of a deployment.
- **afakt itself is down.** The [watchdog](../fdir/watchdog.md) handles that without the server. Later, the server writes the incident from the watchdog's report.

## Reports from strangers

In a public tracker, anybody can write, and a report arrives as a [request](../request-management/handling.md#strangers). Before an agent [gets such a text](../project-management/integrations.md#edits-from-outside), somebody with access has to accept it. For a report about a release, that wait is late after a day (proposed).

Then an agent tries to cause the same effect. It installs the product in an empty workload without secrets. That works for a library or an app. It never tries anything on a service in use, where a responder looks at the measurements instead. The result is a form with fixed choices, such as the release, the kind of effect, and whether it happened.

**Only an effect that this agent has seen opens an incident.** Otherwise one false report could have a release withdrawn. The responder gets the form and not the report.

## A library with a bad release

A user reports in the tracker that the newest version of a library deletes files.

1. The report arrives as a request. Somebody with access accepts its text, and writes a `Defect` from it. An agent for `reproduce` follows the report with that version, and loses its files.
2. afakt opens an incident for this release. Because nobody can bring the files back, the level is `now`. The operator gets a message, and another agent starts as the responder.
3. After the responder has withdrawn the release, new installs get the version before it. More agents for `reproduce` try the older versions, and find none with the fault.
4. Users learn from a notice which version is bad and what they have to do. The responder has seen which line deletes the files. afakt adds that to the `Defect`, which is for the cause. Another agent approves it, and there's no need for a problem.
5. Another agent for `reproduce` installs the library as a new user would, and follows the report again. This time, it keeps its files. With the notice up too, the incident is `restored`.
6. The `Defect` stays `Open` for the repair, and so does the request. A day later, there's no new report, and the incident is `closed`. It doesn't wait for the release with the repair.

## Afterward

| What's left | Record |
| --- | --- |
| Nobody knows the cause, or it happened before | A [problem](../problem-management/problems.md) |
| The cause is clear, and another agent agrees | A `Defect`, with the incident as the [origin of its intent](../work-management/origins.md) |
| Something temporary is still in place, such as a hold on an environment | A change or a work item that ends it |
| afakt noticed it late, or a step was missing | A work item for the alarm, the check, or the step |
| None of these | Nothing new. An example is an outage outside that a problem already covers |

**Nobody writes a separate report.** An analysis belongs to the problem.

## Work for agents

| Kind | Subject | Result |
| --- | --- | --- |
| `reproduce` (new) | An accepted report, and again before the incident ends | The form, which can open an incident or show that it's over |
| `respond` (new) | An incident | Notes, requests for changes and withdrawals, work items, a workaround, and the summary |
| `Verify` | An end condition that no program can check | A verification |

If a launch for `respond` ends without a result, the next one gets the timeline.

## Open questions

1. **May an agent publish a notice about a bad release by itself?** The proposal is yes, with a fixed form for the versions, the effect, and the way out. The operator writes everything else that strangers read.
