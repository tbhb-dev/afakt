---
type: Architecture
title: Version history
description: How afakt keeps each change to a record of project management and work management, and gives an old state back. Covers revisions, versions, long texts, and limits.
x-afakt-id: 01mb23qdw3et4vbcex7gqx30zh
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T23:52:00Z"
tags: [afakt, work-management, architecture]
sidebar: {order: 7.5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Version history

afakt keeps every change to a record of [project management](../project-management/index.md) and work management. You can list the changes and read a record as any of them left it. You can also compare two states. Every such record having a history is one of the [settled points](index.md#settled-points). How it works is a proposal.

The [audit log](../audit/index.md) is something else. It says who did what, and never has the content of a record.

## Revisions

Each change to a record is a **revision**, with a number that goes up by one. Revision 1 is the record as it began.

| Part of a revision | Meaning |
| --- | --- |
| Record and number | Which record changed, and its number after the change |
| Author | The operator, an agent, an outside account, or the server itself |
| Time | When it happened, and when afakt stored it |
| Reason | Why, if somebody said so |
| Changes | Each part that changed, with its whole new value, or a reference to it for a [text](#texts) |

**The revisions from 1 to a number add up to the record at that number.** Revision 1 has every part that has a value, also the ones that never change, such as the number of a pull. Later revisions have what changed. A list, such as the blockers, is there as a whole list. An empty value says that the change cleared the part. It never means that afakt didn't keep the value.

What afakt works out from other records, such as what a work item [waits for](waiting.md), isn't a part, so no revision has it.

**A revision never changes, and you can't delete one.**

**The history has only what afakt has seen.** Suppose that somebody edits a pull on GitHub, and then edits it again before afakt reads it. afakt never learns of the first edit.

## Which records

Some records have a history of their own. Everything else is a part. It's in the history of its owner, and a change to it gives the owner a new revision. That's also true for a part with an ID, such as a [criterion](work-items.md#criteria): a [verification](requirements.md) can point at it, but its history is the history of its work item.

| Page | With a history of its own | In the history of the owner |
| --- | --- | --- |
| [Projects](../project-management/index.md) and [products](../project-management/products.md) | Projects and products | The limits and rights of [loops](origins.md#limits-for-improvements) |
| [Integrations](../project-management/integrations.md) | Integrations, forge connections, installations, outside accounts, and external records | What an integration syncs, and in which direction |
| [Pulls](pulls.md) | Repositories, branches, pulls, heads, and merges | The blockers and pauses of a pull |
| [Work items](work-items.md) | Work items and plans | The criteria, blockers, and pauses of an item |
| [Builds](workflows/build/index.md) | Builds | |
| [Reviews and checks](reviews.md) | Reviews, verdicts, findings, and checks | The answers to findings |
| [Questions](questions.md) | Questions and answers | The choices |
| [Requirements](requirements.md) | Verifications and validations | |
| [Agents](agents.md) | The link of each launch to its record | |
| [Every record](index.md#parts-of-every-record) | Comments | |

Some links have no ID, such as the one between a pull and a work item. Adding or removing such a link changes both records.

The records of [changes](../change-management/changes.md), [releases](../release-management/releases.md), [incidents](../incident-management/incidents.md), and [problems](../problem-management/problems.md) follow the same rules. Git has the history of needs, constraints, requirements, systems, faults, and alarms, because these are files in a repository. afakt doesn't copy it.

## Versions and verdicts

[Reviews](reviews.md) use the word **version** for less than a revision. It's the content that somebody judges, such as the intent, description, and criteria of a work item. A version has the number of the revision that last changed that content.

This matters for a pause or a comment. Each gives a record a new revision but not a new version. The [verdicts](reviews.md#verdicts) still count. To see what a reviewer judged, read the record at the number of the version. Each criterion has a version of its own: the number of the item's revision that last changed it. To see an old criterion, read the item at that number. Pulls are different. Their verdicts belong to a [head](pulls.md#heads), which is a commit.

## Texts

The description of a pull can reach 256 KiB. On a public repository, any stranger can open a pull and then edit it for weeks. Without a limit, one of them could fill the disk. Even a short text can contain a credential. These rules cover both:

- **afakt keeps every text that somebody writes outside the revision,** which has only a reference to it. That includes a title, a comment, and the reason. Equal texts can share one copy, which stays as long as any record needs it.
- **The old texts of one record can take up 10 MiB together.** Above that, afakt removes the oldest one first. It never removes the current text, or one that a verdict, a build, or a merge relied on.
- **The revision stays.** It still shows who made the change and when. Reading it then says that afakt no longer keeps the text, and never shows an empty one.
- **The operator can remove any old text,** for example one with a credential in it. It's then gone from every old revision that had it. A record that has the same text now keeps it until somebody writes a new one. afakt records who removed it, and when. To remove a current text, write a new one first.

## Reading

Whoever can read a record can read its history. An agent can read a stranger's text in an old revision only after someone accepts that text, as for [edits from outside](../project-management/integrations.md#edits-from-outside). The API has it below the record, and `afakt` next to the command that shows the record. Their names follow with the routes and commands.

| Action | What it gives |
| --- | --- |
| List | Each revision of a record, newest first, with its author, time, reason, and the names of the changed parts, one page at a time |
| Read | The record right after one revision |
| Compare | Each part that differs between two revisions, with both values |

Later, the web UI shows the same, as a list beside each record. There's no button that restores an old revision. To get an old text back, write it again.

## Open questions

1. **How long do old texts stay?** The proposal is as long as the record, within the limit.
2. **Do revisions need a limit too?** Somebody who edits a pull every second adds a revision every second, although each one is small. The proposal is to wait until that happens.
3. **What happens to the old texts of a comment that somebody deleted?** The proposal is to keep them, until the operator removes them.
