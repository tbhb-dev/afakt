---
type: Architecture
title: Merges in the pull workflow
description: How the forge merges a pull, the conditions for that, configuration files, and checks that were wrong.
x-afakt-id: 01mb12wmjgfevsfpwh5k0krmjj
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Merges, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Merges in the pull workflow

This page says when a pull in the [pull workflow](index.md) can merge, and who does it.

## Merges by the forge

afakt doesn't pick the moment of a merge. Each pull gets the forge's own [automatic merge](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/incorporating-changes-from-a-pull-request/automatically-merging-a-pull-request) when it's created, or a stranger's pull when somebody accepts it. The rest follows from the rules of the target branch. With a merge queue, the pull [goes into the queue](https://docs.github.com/en/pull-requests/collaborating-with-pull-requests/incorporating-changes-from-a-pull-request/merging-a-pull-request-with-a-merge-queue) once it meets them.

**afakt's part is one check on the head.** Branch rules have to require it, and accept it only from afakt's own app. In the [model](../../reviews.md#on-a-forge), this check stands for the verdict. It could also stand for afakt's other conditions (proposed):

### Conditions for the merge

| Condition | Until it holds, the check is |
| --- | --- |
| The newest verdict is `approved`, for this head and the current items and plan, and no finding that blocks is open | `failed` after `changes-requested`, and otherwise `running` |
| Each blocker is `merged` or `closed` | `running` |
| No question from a reviewer of the pull is open | `running` |
| No pause covers the pull, unless it's a [pull of an attempt](index.md#pulls-of-an-attempt). afakt isn't in safe mode | `running` |
| The operator has said yes to the [risk](../../origins.md#risk-of-an-improvement) of this head, if the [origin](../../origins.md#rights-of-each-origin) of its item calls for that | `running` |
| The target branch passes its checks, or this pull [repairs it](../../reviews.md#checks) | `running` |
| For a separate pull with [configuration files](#targets-of-configuration-files): the operator has said yes to the effect of this head, if that's up to them | `running` |
| For the same pulls: no [hold](../../../change-management/environments.md#holds) covers a target. If the pull is for an incident, it waits only until afakt [has saved the logs](../../../incident-management/workflows/incident/steps.md#evidence-before-a-step) | `running` |
| For the same pulls, as the last condition: the pull has each of its targets | `running` |

The text of the check says which condition is missing. For the queue's own commit, afakt reports the check once it passes for each pull in it.

- **A new head can't merge by itself,** because afakt's check isn't there yet. That protects it as well as a request with the ID of the head would.
- **GitHub sometimes switches automatic merging off.** Examples are a push from an account without write access, or another target branch. On each read, the workflow compares the setting and switches it on again.
- **Each attempt still gets a [merge](../../pulls.md#merges) record.** It begins when the forge puts the pull into the queue. Without a queue, it begins with the merge.
- **After each merge, `CompareMerge` looks for what was missing.** Somebody may have merged by hand, or the forge was faster than afakt. If so, the operator gets a message. If the approval was missing, the head [still gets its review](index.md#moves).

### Targets of configuration files

A program such as Argo CD can apply [configuration files](../../../change-management/environments.md#configuration-files) as soon as they've merged. For that reason, a [separate pull](../../../change-management/workflows/targets.md#pulls-with-configuration-files) has three more conditions before the merge (proposed). A pull of an attempt doesn't have them, because its attempt has the permission and the targets already.

1. **The operator's yes.** A check on the head lists what the program would add, replace, and delete. From that list, afakt works out [who has to decide](../../../change-management/workflows/change/permission.md#who-has-to-decide), as for the steps of a change. If it's the operator, they get a question after the approval. Their yes counts for this head only.
2. **Holds.** The pull waits while a hold covers one of its targets. If it's for an incident, it waits only for the saved logs. A hold that begins before the merge also takes the check back.
3. **The targets.** Once everything else holds, `TakeTargets` checks all conditions again and gives the pull each of its targets or none, in one transaction. The pull [waits for its turn](../../../change-management/environments.md#changes-to-the-same-target) like a change. Only after that does afakt's check pass.

**The pull has the targets only while afakt's check passes.** If a condition isn't met any more, or a change for an incident needs a target, the workflow takes back the check and takes the pull out of the queue. Then it reads the forge. A pull that hasn't merged gives its targets up, through `FreeTargets`. As long as the forge doesn't answer, it keeps them.

**A pull that's `closed` has no targets,** even if its workflow isn't running at that moment. After a merge, they [pass to the change](../../../change-management/workflows/targets.md#who-has-a-target).

### A check that was wrong

Sometimes a check fails because of a mistake in the check itself, and the target branch has the correction already. The pull still has the old files, so repeating the check can't help.

Because of that, the workflow looks at the target branch. If the same check has failed there and passes now, it merges the target branch into the pull. No agent has to do that, and it doesn't count as a fix. Other open pulls where this check failed get the same from their own workflows. The new head needs its checks and a review again, but this reviewer only has to see that the pull's own change is still the same.
