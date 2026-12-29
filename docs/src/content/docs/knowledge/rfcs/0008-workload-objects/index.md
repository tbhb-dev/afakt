---
type: RFC
title: Objects for workloads, tasks, and conversations
description: Proposes a lasting workload with one instance for each boot, separate types for agent tasks and conversations, and which files survive between boots.
x-afakt-id: 01mb1aatpffa5bshxtwh1az062
x-afakt-label: RFC-0008
x-afakt-rfc-status: approved
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T16:31:28Z"
tags: [workloads, agents, workspaces]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Objects for workloads, tasks, and conversations

## Summary

1. **A workload lasts** as long as its task or conversation, and keeps its disks. You can change its `spec`, and its `status` reports its phase.
2. **Each boot is a `WorkloadInstance`:** a new virtual machine on a freshly chosen worker, which never starts again. Callers read instances. The server creates and changes them.
3. **A change of a workload's spec** either applies to the running instance or waits for the next one, depending on the field.
4. **`AgentTask` and `AgentConversation` are separate types** that share `AgentProfileSpec`. Nobody can change a task's profile. For a conversation, somebody can, and the change may add rights. A change that restarts the harness needs a new instance, also for another provider.
5. **After a break or a crash, the files come back.** That covers each container's root filesystem and every volume on a disk, also on another hypervisor.
6. **An idle conversation gives up its machine in stages.** First its memory waits on the worker, then its disks wait there and on the server, and at last only on the server.
7. **afakt deletes by age** what nobody uses anymore. This RFC designs it as a whole, and the builds come in steps.
8. **The virtual machine is the boundary.** Everything in it counts as hostile, so afakt doesn't protect files in it from the workload.
9. **A task, conversation, or later type exposes the whole template** of its workload, and sets defaults. Partial specs with a name go.
10. **A workload is the unit of execution** for whatever afakt runs without trusting it. It can take [parameters and files](input-output.md) and hand back results and files, with a disk for each side. The fixed folders `/input`, `/context`, and `/output` go.
11. **A workload's spec lists its `credentials`:** afakt adds them to requests that match.
12. **The next step of a workflow starts from a snapshot** of the workload before it.
13. **The project's files are in a [workspace](workspaces.md).** This volume starts empty or from Git, and belongs to its workload until a delete. Prebuilt ones come later.
14. **A spec has only what its caller wrote and the fixed defaults.** The server writes those in once, at creation. What it picks itself, such as an image's digest, goes [into `status`](workloads.md#spec-and-status).

The operator decided these points, and [approved this RFC](#answers-of-the-operator). Where a detail says *proposed*, its build may still change it, and so may a [trial](trials.md). afakt hasn't built any of this yet.

## The objects

| Object | Meaning | Who creates it | Who changes its spec |
| --- | --- | --- | --- |
| `AgentTask` | One piece of work for an agent, which ends in a result | A person, a script, or a workflow | Nobody. Its spec is final |
| `AgentConversation` | A conversation with an agent that takes further messages, days apart | The same | The operator or the conversation's creator |
| `AgentProfile` | A named `AgentProfileSpec` with a harness, a model, restrictions, and the highest security level | A person | Its creator. Existing tasks and conversations keep their version |
| `Workload` | The lasting place that the work runs in: a spec and disks | A person, or the server for a task or conversation | Its owner only, if it has one |
| `WorkloadInstance` | One boot of a workload | Only the server | Only the server |
| `Agent` | The ID, rights, and state that tasks and conversations have in common, inside the server | The server | Only the server |
| `WorkloadTemplate` | Metadata and a `WorkloadSpec`, from which the server creates a workload | Part of another object's spec | With that object |
| `WorkloadSnapshot` | A copy of the lasting disks of a workload at one moment, without its output | A person, a script, or a workflow | Nobody. Its spec is final |

A **launch** keeps the meaning that today's plan gives it: one run of a harness, which the agents layer records. Each launch points to one instance, and an instance runs at most one launch. A caller describes a task or a conversation, the agents layer turns that into a workload, and each instance of the workload boots without the layer below ever learning that an agent works there.

![A person, a script, or a workflow creates an AgentTask or an AgentConversation, or a one-off Workload. For a task or conversation, the server creates one Workload. It creates each WorkloadInstance of a workload, one at a time, and each instance runs at most one launch. A workload keeps its disks, and one of them is the workspace. New workloads can start from a WorkloadSnapshot, which copies those disks.](./creates.d2)

## What survives

A resume from memory continues the same instance, as if there had been no break. The next instance of a workload gets these from the one before:

| What | Resume from memory | Next instance: long break, change, or crash | New image | Host lost | Workload deleted |
| --- | --- | --- | --- | --- | --- |
| Each container's root filesystem, with installed packages, `/tmp`, and `/var/tmp` | The same | The same | New from the image | As in the last stored copy | Gone |
| Volumes on a disk, such as the home folder, `/workspace`, and `/mnt/workload/output` | The same | The same | The same | As in the last stored copy | Gone. A delete can [take a snapshot first](workspaces.md#deletion) |
| `/mnt/workload/input` | The same | New, with the same files | New, with the same files | New, with the same files | Gone |
| Data of an add-on, such as Docker's images | The same | The same, after [a trial](trials.md) | The same | As in the last stored copy | Gone |
| Volumes in memory: `/run`, `/dev/shm` | The same | Empty | Empty | Empty | Gone |
| Processes and memory | The same | Gone | Gone | Gone | Gone |
| [Files that afakt takes fresh](security.md#files-that-a-boot-takes-fresh), such as `af` and the harness | The same | New | New | New | Gone |
| [Output of the containers](workloads.md#output), for `logs` | Goes on | Kept for the old instance. The new one starts its own | The same | What the server had received | Kept for [its own time](storage.md#deletion-by-age) |
| Results, patches, and transcripts on the server, and [stored outputs](input-output.md#stored-as-an-image) for their own time | Kept | Kept | Kept | Kept | Kept until somebody deletes the task or conversation |

After a crash, *the same* means the disks as the crash left them, so they can lack a write that a program didn't sync. If the harness wrote its conversation in that way, you can lose the last turn.

## Pages

| Page | Covers |
| --- | --- |
| [Workloads and instances](workloads.md) | Both objects, the template, who may change what, an idle conversation's stages, phases, counters, the effect of each field's change, and a comparison with KubeVirt |
| [Tasks and conversations](agents.md) | Both types, the agent behind them, the profile, routes, crashes, profile changes, and `continuationPolicy` |
| [Storage](storage.md) | Which disk belongs to whom, stored copies, deletion by age, and what that changes in the workspace designs |
| [Workspaces](workspaces.md) | The volume for the project's files, its sources, the patch, and a delete with a snapshot |
| [Snapshots](snapshots.md) | A copy of all disks of a workload, how a step starts from it, the build workflow's stages, and how the server and workflows get at files |
| [Input and output](input-output.md) | Parameters, results, and files of a workload, when afakt collects them, and how the next workload gets them |
| [Security](security.md) | What's enforced outside the virtual machine, files that a boot takes fresh, saved memory, and rights that a change adds |
| [Schemas](schemas.md) | The JSON Schema files and an example of each object |
| [Dropped and replaced](replaced.md) | Each part of today's design that this removes or moves to later |
| [What changes after approval](changes.md) | The pages, requirements, and terms to update |
| [Trials](trials.md) | What nobody knows yet, and what each unknown blocks |

This RFC says which storage survives and who owns it. A second one defines the fields for disks, volumes, mounts, and config maps, and says what agents get in place of `/context`. Until then, today's fields stay. Another RFC defines the entries of `credentials`, and how the proxy uses them.

`Job` and `ScheduledJob` come later, and this RFC doesn't design them. Both fit these objects, because each creates workloads from a `WorkloadTemplate` and is their owner.

Out of scope: a person's own sandbox that stops and starts, and secrets as environment variables or files.

## Approved requirements that this changes

**This RFC changes these requirements,** which say the opposite today. The [whole list](changes.md#requirements) also has the ones that only get other words.

| Requirement | Today | With this RFC |
| --- | --- | --- |
| [`accepted-launch`](../../../../../requirements/server/accepted-launch.yaml) | The answer to a new agent has the ID of its launch | A new task's answer still has it. A conversation gets its first launch with its first message, and that answer has the ID |
| [`ended-workload-is-lost`](../../../../../requirements/worker/ended-workload-is-lost.yaml) | A workload whose machine crashes is `lost` | Only the instance is. The files come back, as the operator decided |
| [`start-keeps-files`](../../../../../requirements/command-line-tool/workload-commands/start-command/start-keeps-files.yaml) | A person can start a stopped workload again | Removed. The operator decided that a one-off workload gets no further instance. `stop` still frees the memory and keeps the files |
| [`files-of-this-launch`](../../../../../requirements/worker/files-of-this-launch.yaml) | Before a launch in an earlier workspace, the worker replaces the caller's files in `/input` and `/context` | The part about `/input` goes. Each workload has an input disk of its own, so nothing from another one is there. The part about `/context` stays until the second RFC |
| [`agent-goes-on`](../../../../../requirements/server/agent-goes-on.yaml) | After a usage limit, the agent goes on when the provider answers again | It goes on at once with another account from its list, and waits only if none is free |
| [`delete-keeps-workspace`](../../../../../requirements/command-line-tool/workload-commands/delete-command/delete-keeps-workspace.yaml) | Deleting a workload leaves its workspace | Removed. The delete takes the workspace too, and can take a snapshot first |
| [`copy-repository-in`](../../../../../requirements/command-line-tool/workload-commands/copy-repository-in.yaml) | The workload gets the chosen commit without earlier ones | It gets the commit with its history, as the [sources of a workspace](workspaces.md#sources) say |
| [`time-limit`](../../../../../requirements/supervisor/time-limit.yaml) | A workload's time to live counts from its first claim | It counts for each instance, without the time that it's suspended. The files stay, as today |

## Answers of the operator

The operator approved this RFC with four answers:

1. **The [times for deletion](storage.md#deletion-by-age) hold to start with.** A finished workload keeps its files for 7 days, and an idle conversation for 30. Each one is a setting, so real use can correct it.
2. **After afakt has deleted a conversation's files by age, it refuses new messages and says why.** People can still read the transcript, and start a new conversation.
3. **A conversation moves if its worker has no free slot.** The worker gives up the memory and stores the disks, and any worker can go on. Waiting could take hours.
4. **Reviewers start from a [snapshot](snapshots.md).** Each one gets a copy of `/workspace`, so more than one can work at once. A finished task doesn't leave its workspace to anybody.
