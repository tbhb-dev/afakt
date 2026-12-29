---
type: Architecture
title: Gaps in the model behind the problem management workflows
description: What the problem workflow still needs from the problem model and from work management.
x-afakt-id: 01mb12wmv0ffea8qw817xeene9
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:21:00Z"
tags: [afakt, problem-management, workflows, architecture]
sidebar: {label: Gaps in the model, order: 12}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Gaps in the model behind the problem management workflows

This page says what the [workflows of problem management](index.md) still need from other designs.

## Gaps in the model

The workflows need more than the [problem model](../index.md) has today. Each is a proposal, and its reason is here or on the page.

| Gap | Proposal |
| --- | --- |
| When do two failures look the same? | They have the same product and kind, and the same name of what failed. For an incident, that's the alarm or the check of the environment that opened it, even if others join. It's the test for a check, and the kind of work with the reason for a launch or a merge. Time and place don't count. Together, these three are the key of a failure |
| How does afakt keep the logs and measurements of a failure, for how long, and how do secrets come out of them? | That's left to a design of its own, later. Until then, an investigation gets [what's still there](problem/investigation.md#the-start-of-an-investigation) |
| May an investigation say more than the causes? | Yes. There are [three more results](problem/investigation.md#results-of-an-investigation), such as an older problem with the same cause |
| Can one case lead to one investigation after another? | No. A [reason counts once](problem/investigation.md#the-start-of-an-investigation) |
| Which investigations count toward the [third](problem/investigation.md#the-third-investigation)? | All since the operator's last answer, and not only those without an approved explanation. A cause that's still unknown costs as much |
| What counts as a [chance for the failure](problem/fixes.md#the-watch-or-a-test)? | The proof in the explanation says it. The reviewer then judges it before there's a fix |
| Who sets the severity? | A program, from the cases. An agent can raise it. To lower it takes the operator. Otherwise, an agent could lower it to [accept the problem itself](problem/fixes.md#acceptance) |
| Does a severe problem end after 90 days without a case? | Not by itself. With a severity of 3 or 4, the operator [gets a question](problem/index.md#moves), because `dropped` would otherwise be a way around their yes |
| Does an acceptance hold if the severity rises to 3 or 4? | No. The problem opens again, and the operator [gets a question](problem/fixes.md#acceptance). Otherwise, a severe problem could stay accepted with only an agent's yes |
| Can a problem be over [while a fix is open](problem/fixes.md#open-fixes)? | Not while the fix is for a cause in the newest approved explanation. A duplicate can, because its fixes move. If the older problem is `accepted`, they don't open it |

### Gaps in work management

| Gap | Proposal |
| --- | --- |
| How do reviews keep to [the turn](problem/investigation.md#the-turn)? | `MayStart` gets one more condition. If the launch is about a problem, that problem has the turn |
| Does a fix with a high risk need the operator? | Yes. An item from a problem [doesn't need a yes](../../work-management/origins.md#rights-of-each-origin) if the product then does again what it did before. A fix needs one all the same if it alters rights, reviews, checks, or limits, or if nobody can undo it by going back to the commit before. These are the facts that make the [risk](../../work-management/origins.md#risk-of-an-improvement) of an improvement `high` |
| What are the [other items](problem/fixes.md#from-the-explanation-to-the-fixes) from an explanation, such as a new alarm? | Improvements. The same risks and limits apply, because they make the product do something new |
| Which waits are missing? | The turn and the room for a fix, each with a limit of 1 day. A fix that's `done` but not in use everywhere gets 7 days, and the watch 90 |
| What does the [reviewer of an explanation](../../work-management/workflows/review/reviewers.md#inputs-for-the-reviewer) get? | First every case with the data that's still there, and then the explanation with the earlier findings. The order is only an instruction, because both come in the same launch |
