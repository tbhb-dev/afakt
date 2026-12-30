---
type: Architecture
title: Incidents
description: The parts of an incident, and how afakt knows that it's over. Covers when something is one, signals, the level, states, the end condition, and the timeline.
x-afakt-id: 01mayqjx00e92vqrxz86f9nyd2
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T16:26:23Z"
tags: [afakt, incident-management, architecture]
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Incidents

An **incident** is a time in which a [product](../project-management/products.md) fails its users, or is about to. It belongs to one [project](../project-management/index.md).

This page is a proposal.

## When it's an incident

It meets each of these conditions:

1. **It's about a product in use.** That's a service that runs, or a release that people can install. A test environment without users doesn't count.
2. **Users don't get what the product promises,** or soon won't. They can be people, agents, or other products.
3. **It doesn't pass by itself, and the normal order of work would be too slow.**

It also counts if nobody at the factory can end it, as in an outage of the company that hosts the product. The incident then [waits](response.md#outages-outside).

## Signals

A **signal** is what points to an incident. The first one opens it.

| Signal | Who opens the incident |
| --- | --- |
| An [alarm](../alarms/index.md) whose [definition](../alarms/definitions.md) says that it affects users | A program, at once. It opens the incident in the transaction that stores the alarm, and doesn't wait for an [event](../events/index.md) |
| Any other alarm | The agent that answers it, if users have trouble. Then its launch ends, and a new agent becomes the responder, with its notes |
| A check of an [environment](../change-management/environments.md#environments) that keeps failing | A program, at once |
| Something that an agent notices during other work | That agent |
| What the operator says | The agent that they said it to, or a command |
| An alarm or an incident in an outside tool | The [integration](../project-management/integrations.md) |
| A report from a stranger | A program, after an [agent](response.md#reports-from-strangers) has seen the same effect |

**When in doubt, open one.** A false alarm costs one launch. The responder can dismiss the incident if the checks don't show any effect. In the [five cases](#level), only the operator can.

### Signals for the same incident

**A new signal joins an incident that isn't closed, if both are about the same product and the same place.** The place is an environment, or a release if there's no environment. A signal without a place joins too.

- **If a signal shows a second place,** the incident affects both from then on.
- **If two incidents turn out to be one,** the responder dismisses the later one and moves its signals.
- **If one turns out to be two,** the responder opens another and moves signals there.

With a responder each, two incidents in one place would get in each other's way. A signal in the wrong incident only delays its end.

## Parts of an incident

| Part | Meaning | Number |
| --- | --- | --- |
| Title | What users can't do | 1 |
| [Signals](#signals) | The alarms and reports that point to it | 1 or more |
| Products | What fails its users | 1 or more |
| [Systems](../work-management/requirements.md#systems) | The parts of the product that fail, if somebody knows them | Any |
| [Environments](../change-management/environments.md) | Where it fails | Any, and none for a library |
| [Releases](../release-management/releases.md) | The versions that have the fault | Any |
| [Level](#level) | How soon the operator has to know | 1 |
| [Budget used](../service-levels/budgets.md#incidents) | The number of failures that it cost, for each objective. A program counts them | Any |
| [State](#states) | One of the four states | 1 |
| Times | When it began, when afakt noticed, and when the product worked again | Up to 3 |
| [End condition](#end-condition) | The checks that show that it's over | 1 or more |
| [Responder](response.md) | The agent or the person who works on it now | 0 or 1 |
| Suspects | Changes and releases that may have started it, and later which one did | Any |
| Steps | The actions, changes, and withdrawals because of it, with the result of the checks after each one | Any |
| Notes | What the responder saw and thought | Any |
| Work items | The work that it led to | Any |
| Summary | What later readers need | 1 when it closes |

It also has [the parts of every record](../work-management/index.md#parts-of-every-record). The link to a problem is a part of the problem.

## Level

The levels are the two [of an alarm](../alarms/index.md#levels). An agent starts at once with both.

| Level | When | The operator hears about it |
| --- | --- | --- |
| `now` | The damage grows, and nobody can undo it, such as deleted files. Also in the [five cases](../alarms/index.md#levels) that are always `now` | At the same moment as the agent |
| `today` | Everything else, even if a whole service is down | When the agent [hands over](response.md#handover) |

afakt works the level out from the alarms and from the kind of effect. The highest one counts. A responder can raise it, but only the operator can lower it.

**There's no severity,** because it wouldn't change what anybody does.

## States

| State | Meaning |
| --- | --- |
| `open` | The product fails its users, or is about to |
| `restored` | The [end condition](#end-condition) holds, and afakt watches whether that lasts |
| `closed` | It's over, and nothing is left to do here |
| `dismissed` | It wasn't an incident, or it's the same as another one. Says why |

**“Contained” isn't a state,** and neither is “cause found.” The timeline shows both.

**A closed incident never opens again.** If the same thing happens later, that's a new one with a link to the old one.

## End condition

The end condition is a list of checks. For each alarm, it has the one that [ends the alarm](../alarms/definitions.md#the-record). For a report, somebody tries again what the user did. The incident is `restored` when every check passes.

**The checks look at the place where users get the product:**

| Product | It works again when | Afterward, afakt watches |
| --- | --- | --- |
| A hosted service | The checks of the environment pass | The same checks |
| An app that updates itself | Its [channel](../release-management/publishing.md#channels) offers a release without the fault, and an installed copy updates to it | The same, and new reports |
| A library | A fresh install gets a version without the fault, and a notice tells users about the bad one | The same, and new reports |

Copies that people installed earlier still have the fault. afakt can't replace them, but it can tell their users.

**The responder never says that it's over.** That comes from a program, or from a [verification](../work-management/requirements.md#verifications) by another agent.

**If a check fails again while afakt watches, the incident is `open` again.** The time to watch is one day (proposed), because the load on a product often repeats every day.

## Conditions for closed

afakt closes a `restored` incident as soon as it meets these conditions:

1. The time to watch is over.
2. There's a [problem](../problem-management/problems.md) for the cause, or a `Defect` that somebody other than the responder has approved. A sentence in a note isn't enough. If the same thing happens again, afakt opens a problem anyway, once the product works again.
3. Each temporary step has a change or a work item that ends it.
4. It has a summary.

In the five cases that are always `now`, only the operator closes it, as with their [alarms](../alarms/index.md#levels).

## Timeline

The timeline shows what happened to the product, and what somebody did about it. Changes to the record itself are in its history.

**It's a view and not another log.** afakt sorts what it has already, such as alarms, deployments, launches, and messages to the operator. Only the notes are new.

- **Only the responder writes notes,** such as a guess, an observation, or the reason for a step. Each one has its source.
- **An entry says when something happened, and when afakt learned about it.** A long time between them means that an alarm is missing.
- **Nobody edits a note.** A correction is a new one.
- **No secrets or private data go into a note.** Link to the log instead.
- **afakt keeps the logs and measurements behind it** while a problem needs the incident. After a [merge](workflows/incident/signals.md#duplicate-incidents), that includes the ones of the later incident.

The responder writes the summary once the incident is `restored`. It says who had trouble and for how long, which step helped, and what's still temporary. Whoever looks for the cause starts from the timeline, because a summary picks one version of the story.

## Open questions

1. **Can an incident be `now` outside the five cases?** The alarm pages recommend waiting for an example. The proposal is yes, but only for growing damage that nobody can undo.
2. **Does an incident in an outside tool have the last word there?** The proposal is no. afakt keeps the record, and the tool gets a copy.
