---
type: Architecture
title: Faults of the build workflow
description: What a pause, a cancellation, or a failure does to a build, and the faults of the build workflow with their scores.
x-afakt-id: 01mb12wmjbfrybfmr0f38fchfg
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T03:49:00Z"
tags: [afakt, work-management, workflows, architecture]
sidebar: {label: Faults, order: 9}
x-afakt-relations:
  describes:
    - ../../../../../../../../requirements/server/work-service/build-cancelled-while-working.yaml
    - ../../../../../../../../requirements/server/work-service/build-retry-finds-pull.yaml
    - ../../../../../../../../requirements/server/work-service/build-secret-in-any-commit.yaml
    - ../../../../../../../../requirements/server/work-service/build-stale-workspace.yaml
    - ../../../../../../../../requirements/server/work-service/build-strangers-pull.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Faults of the build workflow

This page says what stops the [build workflow](index.md) and what can go wrong in it.

## Pause, cancel, and failure

These cases add to the [common rules](../common-rules.md#pauses-stops-and-cancellation):

- **During a pause,** a build that runs already can finish and push its head. Nobody reviews it, and it can't merge before the pause is over.
- **After a cancellation while the agent works,** the build waits until the agent has stopped. It keeps the patch with the launch and pushes nothing.
- **After one during the push,** it finishes the step that it's in and records the result. A pull without a record would be worse than a needless one. The pull workflow then closes a pull that has items if they're all over. If it has none, afakt [pauses](../../waiting.md#pauses) the pull in the name of whoever cancelled the build. Otherwise, it would get its review and merge.
- **If the build itself fails,** its agent finishes. The patch stays with the launch, and a person can still use it. The next build waits for the end of that launch and then goes to the same maker. Without a work item, there's no next build. The work service then writes the result into the build's record.

## Faults

| Fault | Effect | What shows it | Response | Score |
| --- | --- | --- | --- | --- |
| A commit or a report contains a secret | It could get out with the push | The [checks before the push](maker.md#before-the-push) | Push nothing, and tell the operator. The maker gets the output of the check. A report ends the build as `Failed` | 4 × 2 = 8, critical |
| The launch ends without its result, because its worker never came back | Hours of work are missing | The fault [An agent run's result is incomplete](../../../../faults/agent-result-incomplete.md) | End as `Failed`. The next build gives [the same maker](../agents.md#after-a-failed-launch) the work again. After a person's request without a work item, nothing starts by itself | 4 × 1 = 4, critical |
| The maker's workspace is behind the start commit | Its commit takes back somebody else's change | `CheckResult` compares the workspace's commit with the start commit | End as `Failed`, before the push | 3 × 2 = 6, critical |
| The build fails after `CreateAgent` and before the record has the ID | The next build doesn't find the maker, and creates a second one | The [work key](../../agents.md#open-questions) of the first launch, while that one is open | Wait for the end of that launch | 1 × 1 = 1 |
| The forge's answer to the push or to the new pull never arrives | A second pull for the same work | The search for the source branch, before every try | Go on with the pull that's there | 1 × 2 = 2 |
| The pull is open, but the server ends before it has a record | The pull belongs to no build and no item | `StoreHead` runs again after the restart. Without the workflow, the comparison with the forge finds the pull | Record it with the build that has this source branch, and with that build's item | 2 × 2 = 4 |
| The search finds somebody else's pull with the same branch name | A stranger's code counts as the agent's | The pull has to come from afakt's own account, and from the same repository | Refuse it, and end as `Failed` | 3 × 2 = 6, critical |
| The forge refuses the push | The work waits | [Refused credentials](../../faults.md#integration-service) | Keep the commit, and push it once the forge accepts the credentials | 2 × 2 = 4 |
| The agent says that it's finished, but there's no commit, answer, or short report | The work still needs its result, and nobody notices | `CheckResult` | Give the maker the reason, as for any [failed output](../../../workloads/input-output.md#output) | 1 × 3 = 3 |
