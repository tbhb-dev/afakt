---
type: Architecture
title: Reviews and checks
description: How afakt records judgments and test results. Covers reviews and their verdicts, who may review, checks, and when a result is out of date.
x-afakt-id: 01maxde7ycehdbxcq2a1cc06rp
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T04:20:00Z"
tags: [afakt, work-management, reviews, architecture]
sidebar: {order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Reviews and checks

A **review** is the request to judge one version of something, such as the head of a pull. It ends with a **verdict**, which says what the reviewer concluded. Programs give results too. One of those is a **check**, such as a test in CI.

Verdicts and checks belong to one version of what they're about. When that changes, they remain in the history but no longer count.

This page is a proposal, except for the [settled points](index.md#settled-points).

## Reviews

| Subject | Question for the reviewer | Version |
| --- | --- | --- |
| [Work item](work-items.md) | Would this fulfill the [intent](work-items.md#intent)? | The version of its text |
| [Plan](work-items.md#plan) | Does it reach the criteria, and is there a simpler way? | The versions of the plan and the item |
| [Pull](pulls.md) | Does the change do what the work item and the plan say? | The [head](pulls.md#heads), and the versions of the items and the plan |

A review exists before anybody has judged anything. afakt opens one as soon as a version needs it, and the subject then waits for the verdict.

| Part | Meaning | Number |
| --- | --- | --- |
| Subject | What to judge, in one version | 1 |
| Reviewer | The person or the [launch](launches.md) that has to judge | 1, or none until somebody takes it |
| State | `open`, `finished`, or `withdrawn` | 1 |
| Answers | Why findings of the last verdict are wrong, if somebody says so. Each has its finding and its author | Any |
| Verdict | What the reviewer concluded | 0 or 1 |

A review is `finished` once it has its verdict. If the subject changes before that, afakt withdraws the review and opens another one for the new version. If a verdict still arrives for the old one, afakt keeps it, but it doesn't count.

## Verdicts

| Part | Meaning | Number |
| --- | --- | --- |
| Result | `approved` or `changes-requested` | 1 |
| Findings | What's wrong, where, and why it matters. Each has an ID, so that a fix can refer to it | Any, and at least one with `changes-requested` |
| Author | The person or the launch that judged | 1 |
| Time | When they gave it | 1 |

**Only a verdict lets work go on.** If a launch ends without one, the review is still open.

**Nobody edits a verdict.** Another one takes a new review of the same version.

**After `changes-requested`, either a new version comes or an answer to each finding.** Sometimes a finding is wrong. Then whoever did the work says why, and afakt opens a new review of the same version with these answers. The reviewer gets the findings and the answers. An approval there has to say for each finding why it no longer stands. It doesn't need the same agent, because the launch that wrote the findings may be over. If a person wrote them, only that person or the operator can approve.

**A changed work item needs new verdicts.** Somebody approved the plan and the code for the old criteria. After a change there, both wait for a review again, even without a new commit.

**A verdict counts only if the reviewer may judge work in this project.** On a public repository, anybody can write a review. For an approval from a forge, afakt also has to know which versions of the work items and the plan the reviewer saw.

**A reviewer never judges their own work.** For an agent, the reviewer is another agent, on a provider that didn't help write that version, as [Providers](../agents/identity.md#providers) says. Its launch and session differ too. The forge can't enforce this, because it only compares accounts, and all agents can share one. afakt checks it from its own records.

**Verdicts can come from outside too.** Agents and people give them in afakt, and an [integration](../project-management/integrations.md#events-from-outside) brings in those from a forge. On a forge, both happen in one step. afakt makes the same two records from it, so whatever waits for a verdict doesn't need to know where it came from. A review on the forge without a verdict becomes a [comment](index.md#parts-of-every-record).

**On the forge, a verdict from afakt is a check.** GitHub [refuses an approval](../../../../../../constraints/github-own-pull-request.yaml) by the account that opened the pull, and afakt opens the pulls of its agents. A second account only for approvals would be one more to protect. A check fits better anyway, because it belongs to one head. A rule for the target branch can require it before a merge. If the approval stops counting, for example after a changed criterion, afakt resets the check. A merge queue tests a commit of its own, so afakt reports the check there too, once each pull in it has its approval.

## Checks

A check has a name, a state, and the commit that it ran on. It's `running`, `passed`, `failed`, or `skipped`. The commit is the head of a pull, or the one that the queue tested for a [merge](pulls.md#merges).

An approval can't overrule a failed check. Each merge keeps the verdicts and checks that allowed it, so that anybody can see later why the code got in.

## Open questions

1. **How often does a version need an approval?** The proposal is once, with a setting for projects that want more.
2. **Does a new head always need a new review?** The proposal is yes. A head that only merges the target branch could be an exception, if afakt can show that the pull's own change is still the same.
3. **Which checks does a merge need?** The proposal is to follow the forge's own rules for the target branch.
4. **How does afakt know what a reviewer on a forge saw?** The proposal is to take the versions that the forge showed when they gave the verdict.
