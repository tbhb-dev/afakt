---
type: RFC
title: Workload placement
description: Proposed that a workload says what it needs, and that the server picks a worker for it, as Kubernetes does for pods.
x-afakt-id: 01mazgtpnkeavtr7vz9kkrb7vw
x-afakt-label: RFC-0005
x-afakt-rfc-status: retired
x-afakt-rfc-outcome: completed
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T23:47:33Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-28T23:47:33Z"
tags: [workloads, agents, server]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload placement

The operator approved this proposal. The design is now in the architecture, and only those pages get updates:

| Part of the proposal | Page |
| --- | --- |
| How a workload gets its worker, what happens in a failure, the order of work, and the options set aside | [Workload scheduling](../../../engineering/architecture/workloads/scheduling.md) |
| The operations for code that runs workloads | [What workloads offer to launchers](../../../engineering/architecture/workloads/launchers.md) |
| How an agent gets its workload, and how a workflow starts an agent | [Agent execution](../../../engineering/architecture/agents/execution.md#launches-in-the-servers-database) |

## Decided questions

The operator has decided these:

| Question | Decision |
| --- | --- |
| Can a caller still ask for one worker by its name? | No. A label on that worker does the same, and the spec still says what the workload needs instead of where it goes |
| Can small workloads delay a large one forever? | At first, yes, because the simple order comes first. If it happens, the scheduler keeps a worker free for the workload at the head of the list |
| Does a computer keep some memory for its owner? | Yes. Each worker offers its memory less a reserve, and its configuration can change that. The right amount needs a measurement |
| When does afakt give up on a started workload whose worker is silent? | Only a person can end it. Until the worker comes back, the workload shows as unreachable, because a closed laptop looks the same as a broken one |
| Should an agent go on when the workflow that started it ends with an error? | Yes. Otherwise, a mistake in a workflow could cost hours of an agent's work. When somebody cancels the workflow, its agent stops |
| Is there a request for a launch beside the launch itself? | No. A caller creates an agent, and the agent has launches |
