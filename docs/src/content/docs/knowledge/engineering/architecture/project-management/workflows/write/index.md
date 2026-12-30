---
type: Architecture
title: Write workflow
description: How afakt brings its own changes to a forge, with the states and moves of the workflow.
x-afakt-id: 01mb0a2by5e5699eb62de0tv47
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Write workflow

This workflow takes the [list of changes to send](../index.md#the-whole-in-one-picture) and brings the forge up to date, one change after the other. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [integration service](../index.md#who-starts-what), for each integration |
| ID | `write/INTEGRATION`, with the ID of the integration's record |
| Ends | When somebody removes the integration |
| Starts | Nothing |

It sends only the kinds of records that the integration [syncs in this direction](../../integrations.md#what-afakt-syncs). The [common rules](../common-rules.md#who-calls-the-forge) list the calls that belong to other workflows, such as afakt's check on a head, a new pull, or a step at the target of a change.

These pages have the rest:

- [Sending](sending.md)
- [Activities and waits](activities.md)
- [Faults](faults.md)

## States

![Write starts in waiting. When a change is due and afakt isn't in safe mode, comparing looks at both sides. An older version on the forge leads to writing. After that, it's waiting again, whether the forge took the change, refused it, or didn't answer, or safe mode began before the call. Comparing leads back to waiting when there's nothing to write, or when it can't go out now. A refusal of the credentials leads from comparing and writing to locked-out, and also from waiting if another workflow got it. Once the port has removed the mark of the refusal, locked-out leads to waiting.](./states.d2)

| State | What happens |
| --- | --- |
| `waiting` | No entry of the list is due, afakt is in safe mode, the calls have run out, or the forge doesn't answer |
| `comparing` | afakt reads the record outside, and works out what differs from its own |
| `writing` | One call changes the record outside, or creates it |
| `locked-out` | The forge has refused the credentials |

The end isn't in the diagram, because the removal of the integration can follow any state.

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The integration is there | `waiting` | Reads the list |
| `waiting` | An entry is due, there's a call for it, and afakt isn't in safe mode | `comparing` | Takes the [first in the order](sending.md#order-and-limits) |
| `waiting` | Another workflow got a refusal of the credentials | `locked-out` | Doesn't call the forge |
| `comparing` | The forge has an older version of afakt's, or none | `writing` | Writes only the newest version, and leaves out older ones |
| `comparing` | Both sides are the same | `waiting` | Takes the entry off the list |
| `comparing` | Somebody changed the record outside, and afakt hasn't read that yet | `waiting` | Puts the record on the list to read. The entry waits until Read has stored it |
| `comparing` | The text [must not go out](sending.md#before-a-text-goes-out) | `waiting` | Marks the entry as `refused`, and tells the operator |
| `comparing` or `writing` | The forge doesn't answer, or allows no more calls | `waiting` | Stops for all entries. It goes on at the time that the forge gave, or else asks every minute whether it may. The entry keeps its place, and this doesn't count as a failure of it |
| `comparing` or `writing` | [Only this record fails](../common-rules.md#time-limits) | `waiting` | Sets the entry aside for 10 minutes, and goes on with the next. After the third failure in a row, the integration shows it, and it's due again only after a change to the record or the next comparison |
| `writing` | Safe mode has begun before the call | `waiting` | Leaves the entry on the list, and doesn't call the forge |
| `writing` | The forge has taken the change | `waiting` | Stores the link and the version. The entry goes, unless afakt's record has changed again |
| `writing` | The forge refuses this change, for example because somebody has locked the issue | `waiting` | Marks the entry as `refused`, with the reason. If the forge has the last word, Read gets its version |
| `comparing` or `writing` | The forge refuses the credentials | `locked-out` | Nothing more, because the port [has marked](../../integration-service/calls.md#errors) the connection or the installation |
| `locked-out` | The port has removed the mark, with or without new credentials, and the integration service has woken the workflow | `waiting` | Goes on with the list |
| Any | Somebody removed the integration | The end | Finishes the call that's under way |

**After an outage, each entry begins with `comparing` again.** That finds a change that did arrive, although its answer never came.

**A `refused` entry doesn't come up again by itself.** It's due once the record changes, or when a person sends it again. The comparison leaves it alone. Until then, the integration shows it with its reason.

## Open questions

1. **Does every work item get an issue?** The proposal is a setting of the integration, and it's off at first. An item that began as an issue syncs with that one in any case.
2. **Does afakt put findings on the forge as comments too?** The proposal is no. Its check links to them, and a second copy could be out of date.
