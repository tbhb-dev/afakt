---
type: Architecture
title: Read workflow
description: How afakt brings a change on the forge into its own records, with the states and moves of the workflow, its order, the rights that an edit needs, its activities, faults, and records.
x-afakt-id: 01mb0a2by5f4d8t6xcbm4pfq4e
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Read, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Read workflow

This workflow reads outside records one after the other, and changes afakt's own where they differ. It never relies on what an event said. Everything here is a proposal.

| | |
| --- | --- |
| Started by | The [integration service](index.md#who-starts-what), for each integration |
| ID | `read/INTEGRATION`, with the ID of the integration's record |
| Ends | When somebody removes the integration |
| Starts | Nothing. The [work service](index.md#wakes-after-a-change-on-the-forge) wakes whatever waits for a changed record |

## States

![Read starts in waiting. When a record is due, reading gets it from the forge, and storing changes afakt's records. After that, it's waiting again, also if storing had to set the entry aside. Without an answer, or if only this record fails, reading goes back to waiting. If the forge refuses the credentials, reading leads to locked-out, and so does waiting when another workflow got that refusal. New credentials lead from locked-out to waiting.](./read.d2)

| State | What happens |
| --- | --- |
| `waiting` | The list doesn't have an entry that's due, the calls have run out, or the forge doesn't answer |
| `reading` | The adapter gets one record. Its history and the accounts behind it come along |
| `storing` | afakt compares it with its own record, and changes that |
| `locked-out` | The forge has refused the credentials |

The end isn't in the diagram, because the removal of the integration can follow any state.

## Moves

| From | When | To | What the workflow does |
| --- | --- | --- | --- |
| Start | The integration is there | `waiting` | Reads the list |
| `waiting` | An entry is due, and there's a call for it | `reading` | Takes the [first in the order](#order-and-share) |
| `waiting` | Another workflow got a refusal of the credentials | `locked-out` | Doesn't call the forge |
| `reading` | The forge has answered | `storing` | Hands over a reference to the answer, because text from outside [doesn't go into the history](../../workloads/launchers.md#content-stays-out-of-workflows) |
| `reading` | The forge doesn't have the record | `storing` | Reads the repository too, and counts the record as gone only if that works |
| `reading` | The forge doesn't answer, or allows no more calls | `waiting` | Stops for all entries. It goes on at the time that the forge gave, or else asks every minute whether it may. The entry keeps its place, and this doesn't count as a failure of it |
| `reading` or `storing` | [Only this record fails](index.md#time-limits) | `waiting` | Sets the entry aside for 10 minutes, and goes on with the next. After the third failure in a row, the integration shows it, and it's due again only after a new event or the next comparison |
| `reading` | The forge refuses the credentials | `locked-out` | Writes the time to the integration |
| `storing` | afakt has the change | `waiting` | Takes the entry off the list, unless a new event has renewed it during the read |
| `storing` | It belongs to a record that afakt doesn't have yet, such as the issue of a comment | `waiting` | Puts that one on the list, and notes in this entry that it waits for it. This entry isn't due before afakt has the other record |
| `storing` | The forge no longer has the record | `waiting` | Marks the record as gone, if afakt has one. The entry goes, and so do those that wait for it |
| `locked-out` | The operator has set new credentials | `waiting` | Goes on with the list |
| Any | Somebody removed the integration | The end | Finishes its entry |

**A renewed entry stays.** Suppose that somebody pushes while afakt reads the pull. The event for that push gives the entry a new time, so Read gets the pull once more and doesn't miss the last change.

## Order and share

The entries that work waits for come first. A pull and everything on it lead the list. Branches follow, then issues, and comments come last. Among equals, the oldest leads.

**Reads after events have a [share of the calls](../../github-webhooks/receiving.md#calls-to-github),** since strangers can cause them. When it's used up, these entries wait for the next hour. Entries from the comparison don't count toward the share. If the comparison finds a record that's already waiting, the entry no longer counts either. Nobody outside can then hold a change back beyond the next comparison.

**Only the more important kinds go onto a long list.** Above 1,000 entries, the integration service leaves out events about issues and comments, and counts them. The comparison finds those changes later.

## What becomes of a record

`StoreRecord` compares three versions: the one on the forge, afakt's own, and the last that both sides had in common.

| Situation | What afakt does |
| --- | --- |
| The forge's version is the last one that afakt has seen or sent | Nothing. That's how it recognizes its own changes |
| The forge has the last word, for example about a pull | afakt's record becomes the same as the forge's |
| afakt has the last word, as for a work item | The edit is a [request](#edits-that-need-a-right) |
| Both sides changed, and afakt has the last word | afakt's version stays, for the parts that both changed. The one outside gets it back through the list of changes to send |
| afakt doesn't know the record | It makes one that has a link and its [source](../../work-management/index.md#parts-of-every-record) |
| The forge [no longer has the record](../integrations.md#external-records) | The link says so. An open pull ends as `closed`, and a work item or a question goes on without its issue |

**All that belongs together changes in one transaction.** A pull changes together with its head, and with the reviews and checks of that head. Workflows then never see a new verdict next to an old head. The [change events](../../events/delivery.md#from-a-change-to-the-stream) commit there too.

**A pull in the merge queue needs a second look.** GitHub makes the [tested commit](../../work-management/pulls.md#merges) after the pull has entered the queue. Until Read has seen it, the entry stays and is due again after 30 seconds. afakt has to report its check on that commit, so the merge can't happen without it.

## Merges of configuration files

A pull can contain [configuration files](../../change-management/environments.md#configuration-files), which a program such as Argo CD applies after the merge. Such a merge alters a target, so afakt needs a change for it. Who writes that change depends on the pull:

| The merged pull | What `StoreRecord` does |
| --- | --- |
| Belongs to an attempt, as a step or as part of a way back | Records only the merge. The change is there already, and a second one would be about the same step |
| Doesn't belong to an attempt, whoever opened it | Records the merge, and writes an `open` change in the same transaction. Its only step is to apply that commit |
| Has no configuration files | Records the merge |

- **The link between an attempt and its pull decides.** If the attempt hasn't stored it yet, Read looks at the source branch, whose name contains the attempt's ID (proposed). That counts only for a pull by afakt's own account from the same repository, because others can copy a name.
- **An attempt that's over still has its pulls.** A late merge of one doesn't lead to a second change either.
- **The merge is the cause of the change.** Before Read writes one, it looks for a change with that cause. A second read, or one after a lost webhook, finds it.
- **Read doesn't judge or start anything.** The work service sees the open change and does what comes next. In safe mode, nothing starts before the end of it.

## Edits that need a right

**The account decides, by its number.** The integration says which person it belongs to. The work service checks in afakt what that person may do, as for an edit in the web UI.

| Edit on the forge | If the person may do that | Otherwise |
| --- | --- | --- |
| Another title or text for an issue | The item gets a new version | The issue gets the old text back |
| Closing an issue as finished | The item becomes `done` if [its conditions](../../work-management/work-items.md#conditions-for-done) hold. If not, the issue opens again, with a comment that says what's missing | The issue opens again |
| Closing an issue as not planned | afakt drops the item, unless it still has an open child or pull | The issue opens again |
| Opening an issue again | The item opens again too | The issue closes again |
| A comment on a question's issue | It becomes an answer, if [the right person](#approvals) wrote it | Only a comment, without an effect |
| A review of a pull | Its verdict counts | afakt shows the verdict and doesn't count it |

Read never writes to the forge. What has to go back is a new entry on the list of changes to send.

### Strangers

An account that belongs to nobody in the project is a stranger's. What it writes comes in as text that [waits for a person](../integrations.md#edits-from-outside), and no agent gets it before that. Until then, the stranger can still edit or close their issue, and afakt follows. The table above applies only after the acceptance.

**A person accepts the version that they saw** (proposed). Otherwise, somebody could put orders for an agent into a text right before the click. Does afakt know of a newer version by then? It refuses the acceptance, and shows the person the new text. An edit that afakt reads only afterward goes back, as after every other edit by a stranger to an accepted issue.

### Approvals

Nobody gets around an approval by editing on the forge:

- **A changed text is a new version.** The approval belongs to the old one, and the item goes [back to a review](../../work-management/workflows/work-item.md#moves). That's the same for an edit in afakt.
- **A verdict is about one commit,** and never about a later head. For an approval, afakt also has to know which versions of the items and the plan [the reviewer saw](../../work-management/reviews.md#verdicts).
- **When somebody dismisses a review on GitHub,** an approval stops counting. After `changes-requested`, the findings are still open, because only [a reviewer closes them](../../work-management/reviews.md#verdicts) (proposed).
- **An answer needs the right author, and nobody else may have edited it.** On GitHub, others with write access can change a comment, and its [API says who did](https://docs.github.com/en/graphql/reference/interfaces). An edited answer counts only if each editor is the person that the question is for.
- **What comes from afakt's own account never counts as a person's.** Agents write under it.

## Activities

| Activity | What it does | If it runs twice |
| --- | --- | --- |
| `NextToRead` | Reads the integration and its list, and works out the next entry and the rest of the share | It only reads |
| `ReadRecord` | Gets one record from the forge, and stores the answer for `StoreRecord`. For a merged pull, the names of its files come along | It only reads there, and the newer answer counts |
| `StoreRecord` | Compares the versions, and changes afakt's records and the link. It also adds what has to go back, and takes the entry off the list. A [merge of configuration files](#merges-of-configuration-files) can add a new change. It's one transaction | The versions are the same already |
| `CheckRepository` | Reads the repository once, to tell a fault of one record from an outage | It only reads |
| `SetAside` | Gives an entry a later time, and adds one to its failures | The time is there already |
| `NoteRefusal` | Writes the time of the refusal to the integration | The time is there already |

## Waits

| It waits for | Ends with | Limit |
| --- | --- | --- |
| An entry | A wake after a new one | None |
| The next entry that it had set aside | A timer | 10 minutes |
| An entry that has failed three times in a row | A wake after a new event or a comparison has renewed it | None. The integration shows the entry |
| An entry that waits for another record | The step that stores or drops that record | None |
| More calls | A timer, with the time from the forge | None. The [comparison](compare.md) has calls of its own |
| The forge, when it's down | A look every minute | [1 hour, and then the operator hears about it](../../work-management/faults.md#open-questions) |
| New credentials | A wake after the change | None. The alarm goes off at once |

## Pause, stop, and failure

It goes on during a pause and in safe mode, as [the overview](index.md#pauses-stops-and-cancellation) says. If the workflow fails, the next wake starts it again. The list then has every entry whose record isn't stored yet, and a second read of the same record doesn't change anything.

## Records

It writes the parts that have come from the forge: pulls, heads, merges, checks, branches, reviews with their verdicts, comments, answers, and links to external records. The change after a [merge of configuration files](#merges-of-configuration-files) comes from here too, unless an attempt has one already. For an edit of a work item, it goes through the same function as a person's request. It never writes a check of afakt's, a plan, or a verification, and it doesn't approve anything.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A stranger's text gets to an agent | The agent follows somebody else's orders | The [requirement for such text](../../../../../../../requirements/server/work-service/text-from-strangers.yaml), with its tests | Hold it back until a person has accepted that version | 4 × 2 = 8, critical |
| A verdict counts for an account that may not judge | Code merges without a real approval | The account behind each verdict, by its number | Show it, and don't count it | 3 × 2 = 6, critical |
| A read is older than what afakt has stored already | A new head disappears, or a merged pull is open again | The forge's time of change, in both versions | Keep the newer one, and read again | 3 × 1 = 3 |
| Read doesn't notice that a merged pull belongs to an attempt | A second change is about the same step, and waits for the target that the attempt has | A look for the attempt behind the link or the source branch | Leave out the change if there's an attempt | 2 × 1 = 2 |
| Strangers use up the share with comments | Changes to pulls arrive only with the comparison | The entries that wait for the share | None. The comparison adds them without the share | 1 × 2 = 2 |
| GitHub sends something that the adapter can't read | One record stays out of date | An error with the field's name, and without its value | Set the entry aside, and report it | 2 × 2 = 4 |

## Open questions

1. **Does a dismissed refusal still hold up a pull?** The proposal is yes. Otherwise, everybody with write access could remove findings without a reviewer. The person who wrote them, or the operator, can approve instead.
2. **Does afakt take back an answer that somebody else has edited later?** The proposal is no. It keeps the text that the person wrote, and shows the edit.
