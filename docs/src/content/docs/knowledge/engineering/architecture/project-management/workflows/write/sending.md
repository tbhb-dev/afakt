---
type: Architecture
title: Sending in the write workflow
description: How each change goes out once, in which order and how fast, and what afakt checks before a text leaves.
x-afakt-id: 01mb12wmpgez881f9y85jjxjfy
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T07:08:38Z"
tags: [afakt, project-management, integrations, workflows, architecture]
sidebar: {label: Sending, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Sending in the write workflow

This page says how the [write workflow](index.md) gets a change to the forge.

## Each change once

Sometimes the forge takes a change, but its answer never arrives. The server can also end right after a call. A second try must not create a second issue.

1. Each issue and comment from afakt contains afakt's ID for the record, in a part of the text that GitHub doesn't show.
2. Right before the first call, `WriteChange` stores the time in the entry. Each later try first lists the issues or comments since then and looks for that ID. It doesn't use the forge's search, because a search can lag behind.
3. Only a record by afakt's own account counts. Somebody else could copy the ID into a text of theirs.

**The repeat of a check has no text for an ID.** `CompareOutside` looks whether the forge has run that check again on the same commit since the failure. If it has, there's nothing to write. A `refused` repeat [counts as a second failure](../../../work-management/workflows/index.md#a-failed-check-on-a-target-branch) for the work service.

Changes to a record that's already there don't need this. They set the whole text or the state, and can go out twice.

## Order and limits

Questions come first, because a person has to see them. Repeats of checks follow, because merges wait for them. Then come the states of issues, such as one that opens again, then texts, and then comments. The comments on one record keep their order, and wait until the record itself is there. If Write sets one of them aside, the later ones on that record wait with it. A `refused` one doesn't hold them up.

**One call at a time, and at most one in a second.** GitHub [asks for that](https://docs.github.com/en/rest/using-the-rest-api/best-practices-for-using-the-rest-api) when a program makes a lot of changes. The [limiter](../../integration-service/calls.md#the-limiter) keeps to it, and stays below [80 new issues and comments in a minute](../../../../../../../../constraints/github-content-limit.yaml). GitHub allows about 500 in an hour as well. If it refuses more, the port doesn't call again before the time in the answer. Without a time there, it waits a minute, and twice as long after each further refusal, up to an hour. Write keeps that time.

## Before a text goes out

- **A text with a secret doesn't go out.** The same program as [before a commit](../../../work-management/workflows/build/maker.md#before-the-commit) looks through every text. Agents write questions and comments, and a public repository shows them to everybody.
- **Neither does a stranger's text under afakt's name.** It's only where it came from.
- **Safe mode holds everything back.** `WriteChange` reads the switch right before each call, and also before another try. Even a stop right after `comparing` then keeps the text in afakt.

## When somebody keeps changing it back

afakt has the last word about an issue, so an edit without permission [gets the old version back](../read/storing.md#edits-that-need-a-right). A bot on the forge could undo that each time, without an end. After the third time in an hour for the same record, Write marks the entry as `refused`, and afakt asks the operator (proposed). That doesn't change the record in afakt. After the answer, the count starts again.
