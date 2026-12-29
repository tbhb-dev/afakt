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
sidebar: {order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Schemas

The site doesn't publish JSON files. Open them in the repository, where the folder of this RFC has one `schema` folder with the definitions and one `examples` folder with an object for each.

Both follow the style of `api/server/v1`: objects are closed, and strings and numbers have limits. Each definition and field has a description. A later build can move them into `api/` almost unchanged.

| File | Definitions |
| --- | --- |
| `schema/workload.json` | `ObjectMeta`, `ObjectRef`, `Condition`, `Workload`, `WorkloadSpec`, `WorkloadWorkspace`, `WorkspaceStatus`, `WorkloadInput`, `WorkloadOutput`, `OutputStatus`, `WorkloadStatus`, `Container`, `WorkloadInstance`, `WorkloadInstanceSpec`, `WorkloadInstanceStatus`, `WorkloadTemplate`, `WorkloadSnapshot`, `WorkloadSnapshotSpec`, `WorkloadSnapshotStatus`, `WorkloadList`, `WorkloadInstanceList`, `WorkloadSnapshotList` |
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

The server also checks rules that the schemas can't express:

- A creation has one of `agent.profile` and `agent.spec`, never both.
- `agent.llmProfile` is in the profile's `llmProfiles`, and each of those is for the profile's harness.
- A workload template of a task or conversation has no `llmProfile`.
- A workload's spec can't have both `fromSnapshot` and `workspace`.
- Each workload in `input.workloads` has stored output, and no two entries have the same folder.
- No other volume has the name `workspace`, or a mount at or below `/mnt/workload`.
- Callers can't set `status`, `id`, `generation`, `owner`, or `parent`.
- A workload's spec changes only as [the table of fields](../../../engineering/architecture/workloads/instances.md#effect-of-a-change) allows.

## Names and values

The names follow [the conventions of the Kubernetes API](https://github.com/kubernetes/community/blob/48e09ee386966b817f332c6299ff524be475b277/contributors/devel/sig-architecture/api-conventions.md):

- **Fields are in `camelCase`,** and an initialism has the same case throughout: `workloadID` and `appID`, but `llmProfile` at the start of a name.
- **A value from a fixed list starts with a capital letter,** such as `Never`, `OnFailure`, and `TimedOut`. An initialism is in capitals, as in `ACP`. This also goes for types, phases, reasons, and the codes of errors.
- **Names from elsewhere don't change.** Examples are the harnesses `claude`, `codex`, and `agy`, the names of programs, and the architectures `amd64` and `arm64`.
- **The prefix of an ID stays in lowercase,** as in `agent_task_01mb…`, because it's a part of the ID and no value of a list.

`api/` on `main` still has other names, and changes to these.
