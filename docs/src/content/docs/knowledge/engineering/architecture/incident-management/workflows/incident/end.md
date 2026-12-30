---
type: Architecture
title: The end of an incident in the incident workflow
description: How afakt checks whether an incident is over, what follows once the product works again, and other ways to end one.
x-afakt-id: 01mb12wmmwfsgbfg0tgpgfgbts
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T08:23:03Z"
tags: [afakt, incident-management, workflows, architecture]
sidebar: {label: The end, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The end of an incident in the incident workflow

This page says how an incident in the [incident workflow](index.md) comes to its end.

## Checks for the end

**Only results count, and never what a responder says.** `SetRestored` reads the results and changes the state in one transaction. Each check has to have passed after the end of the last step, and after the newest signal joined. A check without a result hasn't passed.

| Check | Who gives the result |
| --- | --- |
| The end of an alarm, or a check of an environment | A program. These run all the time |
| Something that no program can check | A new agent for `Verify` |
| The effect from a report | A new agent for `reproduce`, with the release that people get now |

Agents check after each step, or once all checks by programs pass without one. They do it again at the end of the time to watch. For that, afakt never takes a responder of this incident, or an agent that wrote one of its changes.

## After the product works again

`respond` gets one more launch, for the summary. It also says what's still temporary. Like every launch of the responder, it says whether it knows the cause. `StoreResponse` and `AddCase` turn that into records:

| What's left | Record | When |
| --- | --- | --- |
| A hold on new releases, if the incident ended by going back to an earlier one | A [hold](../../../change-management/environments.md#holds) on the environment, until the first release with the repair | `SetRestored` writes it, in the transaction that ends the incident's own hold. No release gets through before it. The launch for the summary adds the [work item for the repair](steps.md#one-work-item-for-the-repair), if there's none yet. It can also be one that takes the bad pull out again |
| A clear cause | The work item for the repair, a `Defect`, which needs an approval by somebody other than the responder | From the launch for the summary, if there isn't one yet |
| An unknown cause | A [problem](../../../problem-management/problems.md) with this incident as a case | `AddCase`, right after `SetRestored`. It doesn't wait for the launch for the summary |
| A `Defect` without an approval, or no `Defect` at all | A problem too, if there's none yet | `AddCase`, at the end of the time to watch |
| Another temporary step | A change or a work item that ends it | From the same launch |
| A missing alarm, check, or step | A work item | From the same launch |

- **Only `AddCase` makes an incident a case of a problem.** This call belongs to problem management. It finds the problem with the same key, or opens one.
- **The cause is unknown until a responder has named it in a result.** Only that counts when the product works again. A work item for the repair says nothing about the cause, and neither does a `Defect`. If a failure comes back although its cause has a `Defect`, the cause counts as unknown too (proposed).
- **At the start, this workflow only reads that problem.** The responder gets its workarounds. After the checks, `RecordWorkaround` writes to the problem which one a step used, and what it did. It also adds a new workaround from the responder, after `AddCase` if there's no problem before that. Without any problem, it stays in the result of the launch.
- **The time to watch is a day in which every check had results.** Hours without any, such as while the server was down, don't count.
- **`CloseIncident` checks all conditions in one transaction.** The approval of the `Defect` has to be for its current version. If somebody has edited or dropped it since, it doesn't count. Each containment also needs an approval, or has to be undone.
- **In the five cases that are always `now`,** the incident is `closing` until the operator closes it.

### The hold while it's open

`JoinOrOpen` puts a hold on each environment of the incident, and `OpenAgain` puts it back. It lets the incident's own changes through, each one as soon as `SaveEvidence` [is through with its logs](steps.md#evidence-before-a-step). `SetRestored`, `DismissIncident`, and `CloseIncident` end it, always together with the state.

## Not an incident

`DismissIncident` checks these conditions in one transaction. If one is missing, nothing moves, and the result counts as a failed launch while a check still fails:

1. The end condition holds now. No check that looks at the place where users get the product has failed since the incident began.
2. No step has left anything in place.
3. It isn't one of the five cases.

If users had trouble that's over by now, that was an incident. It becomes `restored`, and not `dismissed`.

### Ended by the operator

The operator can always close or dismiss an incident, also while it's `open` (proposed). An example is a check that's broken and never gives a result. They give a reason, and it stays on the record with the conditions that were missing.

**The cleanup stays in both cases.** In the same transaction, `CloseIncident` or `DismissIncident` writes a work item for each temporary step without an end. A containment without an approved review counts as one. If the incident went back to an earlier release, the [hold on new releases](#after-the-product-works-again) follows here too.
