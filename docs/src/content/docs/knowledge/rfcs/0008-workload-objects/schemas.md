---
type: RFC Page
title: Schemas
description: The JSON Schema files for the proposed objects, and an example of each.
x-afakt-id: 01mb1ag97qeabbhaffq7e5bptd
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T16:31:28Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, agents]
sidebar: {order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Schemas

The site doesn't publish JSON files. Open them in the repository, where the folder of this RFC has one `schema` folder with the definitions and one `examples` folder with an object for each. Both follow the style of `api/server/v1`. That means closed objects, bounded strings and numbers, and a description on each definition and field, so a later build can move them into `api/` almost unchanged. The names of fields are in `camelCase`, and `api/` still has `snake_case` today. An abbreviation counts as a word, as in `workloadId`. Values don't change, such as the type `agent_task` or a reason in kebab case.

| File | Definitions |
| --- | --- |
| `schema/workload.json` | `ObjectMeta`, `ObjectRef`, `Condition`, `Workload`, `WorkloadSpec`, `WorkspaceRef`, `WorkloadInput`, `WorkloadOutput`, `OutputStatus`, `WorkloadStatus`, `Container`, `WorkloadInstance`, `WorkloadInstanceSpec`, `WorkloadInstanceStatus`, `WorkloadTemplate`, `WorkloadSnapshot`, `WorkloadSnapshotSpec`, `WorkloadSnapshotStatus`, `WorkloadList`, `WorkloadInstanceList`, `WorkloadSnapshotList` |
| `schema/agents.json` | `AgentProfile`, `AgentProfileSpec`, `AgentTask`, `AgentTaskSpec`, `AgentTaskStatus`, `AgentConversation`, `AgentConversationSpec`, `AgentConversationStatus`, `AgentStatus`, `AgentMessage`, and the lists |

An example validates against the definition in its row.

| Example | Definition |
| --- | --- |
| `examples/workload.json` | `Workload` |
| `examples/workload-instance.json` | `WorkloadInstance` |
| `examples/workload-template.json` | `WorkloadTemplate` |
| `examples/workload-list.json` | `WorkloadList` |
| `examples/workload-instance-list.json` | `WorkloadInstanceList` |
| `examples/workload-snapshot.json` | `WorkloadSnapshot` |
| `examples/workload-snapshot-list.json` | `WorkloadSnapshotList` |
| `examples/agent-profile.json` | `AgentProfile` |
| `examples/agent-task.json` | `AgentTask` |
| `examples/agent-conversation.json` | `AgentConversation` |
| `examples/agent-message.json` | `AgentMessage` |
| `examples/agent-task-list.json` | `AgentTaskList` |
| `examples/agent-conversation-list.json` | `AgentConversationList` |

Some fields are open objects here: disks, volumes, mounts, `files`, `credentials`, probes, and the security setting of a spec. Most of them wait for the second RFC or the one on credentials, and existing pages define the rest. `parameters`, `results`, and `resultsSchema` remain open objects, because the caller decides on their contents.

`Workspace` has no schema yet, for the same reason.

The server also checks rules that the schemas can't express:

- A creation has one of `agent.profile` and `agent.spec`, never both.
- A workload's spec can't have both `fromSnapshot` and `workspace`.
- Each workload in `input.workloads` has stored output, and no two entries have the same folder.
- No other volume has a mount at or below `/mnt/workload`.
- Callers can't set `status`, `id`, `generation`, `owner`, or `parent`.
- A workload's spec changes only as [the table of fields](workloads.md#effect-of-a-change) allows.
