---
type: Architecture
title: Steps in the incident workflow
description: The steps that a responder can pick, the logs that afakt saves before one, and the work item for a repair.
x-afakt-id: 01mb12wmmmeyv9cr837jxtfbh9
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:23:03Z"
tags: [afakt, incident-management, workflows, architecture]
sidebar: {label: Steps, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Steps in the incident workflow

This page says what an agent or the operator can do in the [incident workflow](index.md).

## Steps

**A responder picks one step, and the server does it** (proposed). Its launch ends with that step as part of the result. This way, two steps can't overlap, and the server compares each one with the rights that the agent got at its creation. It also works in the first build, where the answer of an agent is its result.

| Step | Who does it | It's over when |
| --- | --- | --- |
| An `action` from the definition of one of its alarms | The server, with `TakeAction` | The server has the result |
| A [containment](../../../change-management/permission.md#containment) | The server, with `Contain`. Only at the targets of this incident | At once |
| A [change](../../../change-management/changes.md) | The change's own workflow. This one only writes the record | The change is `done` or `dropped` |
| The [withdrawal](../../../release-management/publishing.md#withdrawals) of a release | Release management. This one only writes the withdrawal | It's done at each destination |

- **An incident doesn't permit anything.** `TakeAction` compares the action with the approved definition at that moment. A change needs its verdict or its yes, [as always](../../../change-management/permission.md#who-decides), and again after each edit.
- **The operator's steps take the same way.** Picking a step isn't the yes to a reserved change. That needs an answer to the question about the change.
- **After a step without an effect, the responder has to undo it, or say why it stays.** That [departs from the response page](index.md#departures-from-the-response-page). `StoreResponse` refuses a result with neither. The undoing is a step too, but doesn't count as a try. Whatever stays is temporary until a change or a work item ends it.
- **Containment doesn't count as a try either.** It stops damage, and doesn't bring the product back.
- **Each containment gets a review afterward,** while the other steps go on. The reviewer asks whether the damage called for it, and who undoes it. After `changes-requested`, the findings go to the responder, who writes an answer to them or picks the undoing as the next step.
- **A repair takes the usual way.** Its work item needs an approval, and the build its reviews. With a `high` risk, it also [needs the operator's yes](../../../work-management/origins.md#rights-of-each-origin). The release with it has to get through the incident's own hold. For that, its change counts as one [for this incident](../gaps.md#gaps-in-other-areas).

### Evidence before a step

A restart can delete logs. **Before every step that would destroy logs, `SaveEvidence` saves what the step would delete,** together with the measurements from that time. The [response](../../response.md#order-of-steps) starts with that too. The step waits for one minute at most. Then it starts anyway, because users are waiting, and its result says what's missing.

- **Each of these steps gets a save of its own,** because an earlier one doesn't have what came later. That's also true after a step that failed, after a handover, and after the incident opens again. The operator's steps are no exception.
- **A restart is such a step,** and so is going back to an earlier release. The withdrawal of a release isn't. In a case of doubt, the workflow saves first.
- **With a change, the save comes last** (proposed). A change can wait a long time for its yes, and the logs go on meanwhile. For that reason, the [hold](end.md#the-hold-while-its-open) keeps it back until everything else allows it and the save is over. A change that brings in the release with the repair waits for that too, and so does the merge of a [separate pull with configuration files](../../../change-management/workflows/targets.md#pulls-with-configuration-files) for this incident.

### One work item for the repair

**One failure has one work item for its repair.** It can be there before the incident, for example as an open fix of the problem with the same key. The incident then links to it, and `StoreResponse` writes a `defect` only if there's no such item.

**An item doesn't show that somebody knows the cause.** Once the responder does, `StoreResponse` adds the cause to the item as a new version, which needs an approval by somebody other than the responder. The item then counts as the `defect` for the cause.

After a merge of two incidents that both have an item, the earlier incident's item becomes the [blocker](../../../work-management/work-items.md#blockers) of the other one. No workflow drops an item.
