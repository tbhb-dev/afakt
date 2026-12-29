---
type: Architecture
title: Gaps in the model behind the incident management workflows
description: What the incident workflow still needs from the incident model and from other areas.
x-afakt-id: 01mb12wmtkehr9prnnc8sy6xyv
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:23:03Z"
tags: [afakt, incident-management, workflows, architecture]
sidebar: {label: Gaps in the model, order: 12}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Gaps in the model behind the incident management workflows

This page says what the [workflows of incident management](index.md) still need from other designs.

## Gaps in the model

The [incident model](../index.md) lacks some parts that the workflow needs. Each answer here is a proposal, with its reason on the page, except where the design is still to come.

| Gap | Proposal |
| --- | --- |
| Who [carries out a step](incident/steps.md#steps)? | The server. The agent picks one step in its result, and its launch ends |
| Which part has the [time for the message](incident/operator.md#the-message-to-the-operator)? | A new field of the incident, from its opening on. Another one has the time and the reason of the handover |
| Do agents [go on when the time is over](incident/operator.md#the-message-to-the-operator)? | Yes, with the tries that they have left |
| Which number of [steps without an effect](incident/index.md#moves) leads to a handover? | Three, as for launches |
| When does the [hold](incident/end.md#the-hold-while-its-open) begin and end? | In the same transaction as the state. After going back to an earlier release, another hold follows without a gap |
| When can a responder [dismiss an incident](incident/end.md#not-an-incident)? | Only if no check has ever shown trouble for users |
| Can the operator [close an incident with something missing](incident/end.md#ended-by-the-operator)? | Yes, with a reason. The draft [requirement](../../../../../../../requirements/server/work-service/incident-leaves-nothing.yaml) has that exception. The cleanup stays |
| When can [two incidents become one](incident/signals.md#duplicate-incidents)? | As long as neither is over. It doesn't matter whether a check has failed for users. The holds, checks, and temporary steps move together |
| Who hears about an [alarm that needs a person](incident/operator.md#the-message-to-the-operator)? | The operator, at once, also while an agent responds |
| What starts if an incident [gets worse after three failed launches](incident/operator.md#when-no-agent-can-go-on)? | Nothing. The operator gets another message |
| How does an [accepted report](../response.md#reports-from-strangers) become an incident, with its work item as the one for the repair? | Still to come |

### Gaps in other areas

| Area | Gap | Proposal |
| --- | --- | --- |
| Changes | Which changes count as [the incident's own](incident/steps.md#steps)? | Those that it wrote, and those that bring a release with its repair into one of its environments |
| Changes | When does the incident's hold let the incident's own change through? | Once everything else allows the change, and the workflow has [saved the logs](incident/steps.md#evidence-before-a-step) that it would destroy |
| Changes | How does afakt learn that a [routine procedure](../../change-management/permission.md#when-it-stops-being-routine) caused an incident? | The incident says which suspect started it. The change area reads that |
| Releases | Where does a withdrawal begin? | With a record that anybody with the right can write. The workflow of the release starts its attempts, and says when each destination is through |
| Releases | What ends the hold after going back? | The first release that contains the pulls of the `defect` |
| Problems | Who writes the problem for an incident? | Only `AddCase`, a call of the problem area. The incident workflow calls it [at two moments](incident/end.md#after-the-product-works-again): when the product works again and nobody knows the cause, and after the time to watch if no `defect` has an approval. How it compares two failures is up to the problem area, and so is everything after that |
| Problems | What happens to a case if its incident turns out to be a false alarm or a duplicate? | It no longer counts. For a duplicate, the earlier incident is the case |
| Problems | Where do a new workaround from a responder and the use of one go? | The incident workflow writes both to the problem, and for a use also what it did. The problem area only reads them |
| Work items | Does an item [lose its origin](../../work-management/origins.md#rights-of-each-origin) when its incident closes? | No. The incident must not be over when somebody writes the item |
| Reviews | Can a containment be the [subject of a review](../../work-management/reviews.md#reviews)? | Yes, with the question whether the damage called for it, and who undoes it |
| Waits | Which [rows](../../work-management/waiting.md#kinds-of-wait) are missing? | The operator, for an incident that they have: 1 day. A step of an incident: none, because the change or the release has its own |
| Saved logs | How does afakt keep [what the workflow saves](incident/steps.md#evidence-before-a-step), for how long, and how do secrets come out of it? What saves the logs before a restart that this workflow doesn't start, such as after a crash? | Still to come, in a design of its own |
| Alarms | Who starts an agent for an alarm? | Only the alarm area, and only for an alarm without an incident |
