---
type: Architecture
title: Send workflow
description: How afakt's own changes get to the forge once each, with the states and moves of the workflow, its limits, faults, and records.
x-afakt-id: 01mb0a2by5e5699eb62de0tv47
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Send, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Send workflow

This workflow takes the [list of changes to send](index.md#the-whole-in-one-picture) and brings the forge up to date, one change after the other. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [integration service](index.md#who-starts-what), for each integration |
| ID | `send/INTEGRATION`, with the ID of the integration's record |
| Ends | When somebody removes the integration |
| Starts | Nothing |

It sends only the kinds of records that the integration [syncs in this direction](../integrations.md#what-afakt-syncs). The [overview](index.md#who-calls-the-forge) has the calls that belong to other workflows, such as afakt's check on a head.

## States

![Send starts in waiting. When a change is due and afakt isn't in safe mode, comparing looks at both sides. An older version on the forge leads to sending. After that, it's waiting again, whether the forge took the change, refused it, or didn't answer. Comparing leads back to waiting when there's nothing to send, or when it can't go out now. A refusal of the credentials leads from comparing and sending to locked-out, and also from waiting if another workflow got it. New credentials lead from locked-out to waiting.](./send.d2)

| State | What happens |
| --- | --- |
| `waiting` | No entry of the list is due, or afakt is in safe mode |
| `comparing` | afakt reads the record outside, and works out what differs from its own |
| `sending` | One call changes the record outside, or creates it |
| `locked-out` | The forge has refused the credentials |

The end isn't in the diagram, because the removal of the integration can follow any state.

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The integration is there | `waiting` | Reads the list |
| `waiting` | An entry is due, and afakt isn't in safe mode | `comparing` | Takes the [first in the order](#order-and-limits) |
| `waiting` | Another workflow got a refusal of the credentials | `locked-out` | Doesn't call the forge |
| `comparing` | The forge has an older version of afakt's, or none | `sending` | Sends only the newest version, and leaves out older ones |
| `comparing` | Both sides are the same | `waiting` | Takes the entry off the list |
| `comparing` | Somebody changed the record outside, and afakt hasn't read that yet | `waiting` | Puts the record on the list to read. The entry waits until Read has stored it |
| `comparing` | The text [must not go out](#before-a-text-goes-out) | `waiting` | Marks the entry as `refused`, and tells the operator |
| `comparing` | The forge doesn't answer, or allows no more calls | `waiting` | Goes on at the time that the forge gave, or else asks every minute whether it may |
| `sending` | The forge has taken the change | `waiting` | Stores the link and the version. The entry goes, unless afakt's record has changed again |
| `sending` | The forge refuses this change, for example because somebody has locked the issue | `waiting` | Marks the entry as `refused`, with the reason. If the forge has the last word, Read gets its version |
| `sending` | There's no answer, or no more calls | `waiting` | Gives the entry a later time. The next try begins with `comparing`, and so finds a change that did arrive |
| `comparing` or `sending` | The forge refuses the credentials | `locked-out` | Writes the time to the integration |
| `locked-out` | The operator has set new credentials | `waiting` | Goes on with the list |
| Any | Somebody removed the integration | The end | Finishes the change that's under way |

**A `refused` entry doesn't come up again by itself.** It's due once the record changes, or when a person sends it again. Until then, the integration shows it with its reason.

## Each change once

Sometimes the forge takes a change, but its answer never arrives. The server can also end right after a call. A second try must not create a second issue.

1. Each issue and comment from afakt contains afakt's ID for the record, in a part of the text that GitHub doesn't show.
2. Before a try to create one, `CompareOutside` lists the issues or comments since the first try and looks for that ID. It doesn't use the forge's search, because a search can lag behind.
3. Only a record by afakt's own account counts. Somebody else could copy the ID into a text of theirs.

Changes to a record that's already there don't need this. They set the whole text or the state, and can go out twice.

## Order and limits

Questions come first, because a person has to see them. Then come the states of issues, such as one that opens again, then texts, and then comments. The comments on one record keep their order, and wait until the record itself is there.

**One call at a time, and at most one in a second.** GitHub [asks for that](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api) when a program makes a lot of changes. It also stays below [80 new issues and comments in a minute](../../../../../../../constraints/github-content-limit.yaml). GitHub allows about 500 in an hour as well. If it refuses more, Send waits as long as the answer says. Without a time there, it waits a minute, and twice as long after each further refusal, up to an hour.

## Before a text goes out

- **A text with a secret doesn't go out.** The same program as [before a commit](../../work-management/workflows/build.md#before-the-commit) looks through every text. Agents write questions and comments, and a public repository shows them to everybody.
- **Neither does a stranger's text under afakt's name.** It's only where it came from.
- **Safe mode holds everything back.** `CompareOutside` reads the switch right before it says yes to a call.

## When somebody keeps changing it back

afakt has the last word about an issue, so an edit without permission [gets the old version back](read.md#edits-that-need-a-right). A bot on the forge could undo that each time, without an end. After the third time in an hour for the same record, Send marks the entry as `refused`, and afakt asks the operator (proposed). That doesn't change the record in afakt. After the answer, the count starts again.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `NextToSend` | Reads the integration, the list, and safe mode | It only reads |
| `CompareOutside` | Reads the record on the forge, or looks for afakt's ID there. It checks the text, and says what to send | It only reads |
| `SendChange` | Makes one call to the forge | It first looks for the result of an earlier try, as for [each change](#each-change-once) |
| `StoreSent` | Stores the link and the version, and takes the entry off the list, in one transaction | They're there already |
| `SetAside`, `NoteRefusal` | The same as [for Read](read.md#activities) | |
| `RefuseEntry` | Marks an entry as `refused`, and tells the operator if they have to act | It has the mark already |

## Waits

| It waits for | Ends with | Limit |
| --- | --- | --- |
| An entry | A wake after a new one | None |
| Read, after a change outside | A wake once afakt has the change | None. The entry is due again after 10 minutes anyway |
| More calls | A timer, with the time from the forge | None |
| The forge, when it's down | A look every minute | [1 hour, and then the operator hears about it](../../work-management/faults.md#open-questions) |
| The end of safe mode | A wake after it | None. The operator ends it |
| New credentials | A wake after the change | None. The alarm goes off at once |

## Pause, stop, and failure

- **During a pause of an item or a pull,** it goes on. Texts and states aren't work.
- **After a stop of everything,** it finishes the call that's under way. The other entries stay on the list until the operator ends safe mode, and then start with `comparing`.
- **After a removal of the integration,** the issues and comments remain on the forge.
- **After a failure,** the next run finds the entry that was under way, and looks for its result first.

## Records

It writes the links to external records, each with the last version that it sent. The state of its entries comes from here too. The records themselves belong to others, and it never changes one.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A text contains a secret | Everybody can read it on the forge | The check before each call | Keep the text back, and tell the operator the kind of secret | 4 × 2 = 8, critical |
| The server ends after the call, and before it has stored the link | The same issue would appear twice | afakt's ID in the issues and comments since the first try | Store the link, and don't create anything | 1 × 2 = 2 |
| Somebody edits the record between the look and the call | The forge no longer shows their edit | The history on the forge, which Read gets after the event | Treat the edit as a request, as if it had come later | 1 × 1 = 1 |
| A bot and afakt keep undoing each other's change | Calls and messages without an end | The third time in an hour | Stop, and ask the operator | 1 × 2 = 2 |
| After an outage, more waits than the forge accepts | Some changes arrive hours later | The age of the oldest entry | Send in the [order](#order-and-limits), and show the age | 1 × 2 = 2 |

## Open questions

1. **Does every work item get an issue?** The proposal is a setting of the integration, and it's off at first. An item that began as an issue syncs with that one in any case.
2. **Does afakt put findings on the forge as comments too?** The proposal is no. Its check links to them, and a second copy could be out of date.
