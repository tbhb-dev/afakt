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
sidebar: {order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Schemas

The files are in this RFC's folder in the repository, and follow the style of `api/server/v1`: closed objects, bounded strings and numbers, `snake_case` names, and a description on each definition and field. Nothing goes into `api/` until somebody builds it.

| File | Definitions |
| --- | --- |
| `schema/workload.json` | `ObjectMeta`, `ObjectRef`, `Condition`, `Workload`, `WorkloadSpec`, `WorkloadStatus`, `Container`, `WorkloadInstance`, `WorkloadInstanceSpec`, `WorkloadInstanceStatus`, `WorkloadTemplate`, `WorkloadList`, `WorkloadInstanceList` |
| `schema/agents.json` | `AgentProfile`, `AgentProfileSpec`, `AgentTask`, `AgentTaskSpec`, `AgentTaskStatus`, `AgentConversation`, `AgentConversationSpec`, `AgentConversationStatus`, `AgentMessage`, and the lists |

Each file in `examples/` is one object of one definition:

| Example | Definition |
| --- | --- |
| `examples/workload.json` | `Workload` |
| `examples/workload-instance.json` | `WorkloadInstance` |
| `examples/workload-template.json` | `WorkloadTemplate` |
| `examples/workload-list.json` | `WorkloadList` |
| `examples/workload-instance-list.json` | `WorkloadInstanceList` |
| `examples/agent-profile.json` | `AgentProfile` |
| `examples/agent-task.json` | `AgentTask` |
| `examples/agent-conversation.json` | `AgentConversation` |
| `examples/agent-message.json` | `AgentMessage` |
| `examples/agent-task-list.json` | `AgentTaskList` |
| `examples/agent-conversation-list.json` | `AgentConversationList` |

The fields for disks, volumes, mounts, `files`, `run_files`, probes, and the security setting of a spec are open objects here. The second RFC and the existing pages define them. A `Workspace` has no schema yet, for the same reason.

What the schemas can't say, the server checks:

- A creation has exactly one of `agent.profile` and `agent.spec`.
- A caller sets no `status`, `id`, `generation`, `owner`, or `parent`.
- A workload's spec changes only as [the table of fields](workloads.md#what-each-change-does) allows.
