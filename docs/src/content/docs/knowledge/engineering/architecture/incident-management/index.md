---
type: Index
title: Incident management
description: What afakt does when a product fails its users, from the first alarm to the work that follows. For people and agents who build afakt.
status: draft
updated: "2026-12-29"
tags: [afakt, incident-management, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Incident management

An **incident** is a time in which a product fails its users, or is about to. These pages say how afakt notices one, who acts, and what shows that it's over. That holds for hosted services, apps, and libraries.

This page is a proposal. Nobody has built any of it. The operator has decided this much so far: incidents, problems, changes, and releases each get a design of their own, and an incident can [end with a `Defect`](incidents.md#conditions-for-closed) in place of a problem if its cause is clear.

## The model in one picture

![Signals are alarms and reports. They open an incident or join one. A responder works on the incident and writes notes, which belong to it. Products, systems, environments, and releases can be affected. An end condition says when it's over, and a verification shows whether that holds. Changes can be suspects, or end the incident. It can lead to work items, and a problem can explain it. The boxes of alarms, products, systems, environments, releases, changes, problems, verifications, and work items have dashed lines, because other pages describe them.](./model.d2)

- **The [incident](incidents.md) is about the effect on users,** while an [alarm](../alarms/index.md) is about one condition. The cause belongs to a [problem](../problem-management/index.md).
- **A [signal](incidents.md#signals) opens it.** That's an alarm or a report. Later signals about the same product and place join it.
- **It has the [levels](incidents.md#level) of the alarms,** `now` and `today`. They say how soon the operator has to know, and there's no other scale.
- **One [responder](response.md) works on it.** If possible, that's an agent. It first gets the product to work again, and leaves the cause for later.
- **Nobody gets more rights from an incident.** Each step is an action that an alarm allows, a [change](../change-management/index.md), or the [withdrawal of a release](../release-management/publishing.md#withdrawals), under the usual rules.
- **An [end condition](incidents.md#end-condition) shows that it's over.** Whoever restored the product never judges that.
- **Restored isn't fixed.** If nobody knows the cause, a problem takes over that question, and the incident can close.
- **Its [timeline](incidents.md#timeline) comes from afakt's own records.** Only its notes are from the responder.

[Problems](../problem-management/index.md), [changes, environments, and deployments](../change-management/index.md), and [releases](../release-management/index.md) have pages of their own.

## An example

Half of the requests to a hosted service fail, ten minutes after the deployment of a new release. Only one pull is new in it.

1. Because of the errors, an alarm goes off. Its definition says that this affects users, and afakt opens an incident with the level `today`. Soon, two more alarms report slow answers and a growing queue. They're about the same product and environment, and join it.
2. afakt starts one agent, and not three. The deployment was the last change before the first error, which makes it a suspect.
3. Going back to the earlier release takes a change, which the agent requests. This kind of change is [routine](../change-management/permission.md#routine-procedures), and it runs without a question. Before it starts, the server saves the logs of the failing release. Other changes to this environment wait.
4. After that, the errors stop, and the checks of all three alarms pass. Now the incident is `restored`. The operator didn't have to do anything, and reads about it in the summary.
5. Nobody knows why the deployment started it. That's now a problem. The next release would fail in the same way. For that reason, the agent also writes a work item to take that pull out again, and this environment waits for a release without it.
6. A day later, the checks still pass. The hold on new releases has a work item, and the cause has a problem. The incident gets its summary, and afakt closes it. Work on the problem goes on.

[Response to incidents](response.md#a-library-with-a-bad-release) has another example, with a library that nobody deploys.

## What isn't an incident

| What happened | What to call it |
| --- | --- |
| A part of the product failed, and worked again before anybody had to act | A [fault](../fdir/index.md) that the product handled. The history has it |
| A worker's disk is full, and other workers have room | An alarm. Users don't notice anything |
| A merge waits, because the forge is down | A wait. The product works as it should |
| A deployment fails its check, and undoes itself | A [failed change](../change-management/changes.md#failed-attempts) |
| A button has never worked, and people get by without it | A [work item](../work-management/work-items.md) of the type `Defect` |
| Somebody asks how to do something | A comment with the answer. If the manual lacks it, also a work item |

**An incident isn't a work item.** A work item starts after somebody has approved what it should reach. For an incident, the answer never changes: the product has to work as before. Nobody has time to write a plan for it.

**It can lead to a defect, or come from one.** The defect is about the code, and the incident about the users who have to live with it right now.

## afakt's own requirements

These drafts have the promises that matter most on this page and the ones below it:

- [Signals about one place join one incident](../../../../../../requirements/server/work-service/one-incident-per-place.yaml)
- [Only checks say that the product works again](../../../../../../requirements/server/work-service/restored-by-checks.yaml)
- [An incident with a loose end can't close](../../../../../../requirements/server/work-service/incident-leaves-nothing.yaml)
- [No agent responds to its own mistake](../../../../../../requirements/server/work-service/responder-not-a-suspect.yaml)
- [The operator hears about it once the time is over](../../../../../../requirements/server/work-service/incident-handover.yaml)

## Names

- **Incident** means one time. If the same thing happens again next week, that's another one.
- **Responder** means whoever works on the incident now. An [agent responder](../../../terms/agent-responder.md) does the same for an alarm.
- **Restored** means that users have what they need again. The cause can still be there, until its problem is `solved`.
- **Severity** isn't a part of an incident. [Fault pages](/knowledge/engineering/faults/) and problems have one, because they compare what could happen.

## Later

- **Incidents across projects.** Each project has its own record for now, even if one outage affects two of them.
- **A public status page** for products with users outside.
- **Reports without a wait.** An agent for `reproduce` could read a stranger's report before anybody has accepted it, because it has no secrets and answers only with a form. That loosens a [protection](../../../../../../requirements/server/work-service/text-from-strangers.yaml), so it needs a yes from the operator.
- **Exercises.** A test could cause an incident on purpose, as [alarms](../alarms/definitions.md#trying-out-a-new-alarm) already plan for their faults.
