---
type: Architecture
title: The operator in the incident workflow
description: Which message the operator gets about an incident, and what happens when no agent can go on.
x-afakt-id: 01mb12wmmrf4p9ek3mqa6yps5f
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:23:03Z"
tags: [afakt, incident-management, workflows, architecture]
sidebar: {label: The operator, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The operator in the incident workflow

This page says when the [incident workflow](index.md) turns to the operator.

## The message to the operator

**This workflow doesn't send it** (proposed). Otherwise, a workflow that's stuck would also keep the operator from hearing about it. [Alarm delivery](../../../alarms/delivery.md) reads the incident from the database, without Temporal. It sends one message, which [replaces most of those of the alarms](../../response.md#handover), in the first of these cases:

1. The level is `now`. That's at the same moment as the start of the agent.
2. One of its alarms [needs a person](../../../alarms/definitions.md#the-record), whatever its level. That's at once too, with the reason from the alarm's definition. An agent still starts, or goes on.
3. The incident is `handed-over`.
4. Its time is over, and it's still `open`. The time is a field of the record, set when the incident opens: the shortest one of its alarms, or an hour. A new alarm can bring it forward, and nothing can put it off.

From then on, the steps and the limits of an alarm count, such as shelving and quiet hours. If the incident gets worse after the message, the operator gets another one. The same happens if an alarm that needs a person joins. If the incident opens again, its time starts again too, and the four cases count as for a new one.

**When the time is over, the agents go on** (proposed). They stop after the third step without an effect, or when the operator takes over. At night, nobody may read the message, and users shouldn't have to wait until the morning for a rollback that needs nobody's yes.

### When no agent can go on

In [safe mode](../../../fdir/responses.md#safe-mode), under a restriction, or during an outage of all model providers, the incident is `handed-over` at once. The checks go on. As soon as an agent can start, one does, unless the operator has taken over or three launches in a row have failed.

A busy worker isn't such a case. The launches of an incident go first, and its time goes on.

**A handover nobody reacts to** stays in the [operator's list](../../../work-management/waiting.md#the-list-for-one-person), at the top. After a day, it turns late, and each daily message names it. afakt never takes the missing answer for a yes.

**If the incident gets worse after the handover,** the operator gets another message, and an agent can still contain the damage. After three failed launches in a row, no agent starts, because the next one would probably fail too. Only an answer from the operator starts the count again.
