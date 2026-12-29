---
type: RFC
title: Objects for workloads, tasks, and conversations
description: Proposes a lasting workload with one instance for each boot, separate types for agent tasks and conversations, and which files survive between boots.
x-afakt-id: 01mb1aatpffa5bshxtwh1az062
x-afakt-label: RFC-0008
x-afakt-rfc-status: draft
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
4. **`AgentTask` and `AgentConversation` are separate types** that share `AgentProfileSpec`. Nobody can change a task's profile. For a conversation, somebody can, and the change may add rights.
5. **After an idle stop or a crash, the files come back.** That covers each container's root filesystem and every volume on a disk. Volumes in memory start empty.
6. **No folder is special to a workload.** `/input`, `/context`, and `/output` are no longer part of its layer. If agents need such a folder, their layer puts an ordinary volume into the spec.
7. **A workload's spec lists its `credentials`:** the ones that afakt adds to matching requests on their way out.

The operator decided these points. **Everything else in these pages is a proposal,** except where it describes what exists today. afakt hasn't built any of this yet.

## The objects

| Object | Meaning | Who creates it | Who changes its spec |
| --- | --- | --- | --- |
| `AgentTask` | One piece of work for an agent, which ends in a result | A person, a script, or a workflow | Nobody. Its spec is final |
| `AgentConversation` | A conversation with an agent that takes further messages, days apart | The same | The operator or the conversation's creator |
| `AgentProfile` | A named `AgentProfileSpec` with a harness, a model, restrictions, and the highest security level | A person | Its creator. Existing tasks and conversations keep their copy |
| `Workload` | The lasting place that the work runs in: a spec and disks | A person, or the server for a task or conversation | Its owner only, if it has one |
| `WorkloadInstance` | One boot of a workload | Only the server | Only the server |
| `WorkloadTemplate` | Metadata and a `WorkloadSpec`, from which the server creates a workload | Part of another object's spec | With that object |
| `Workspace` | The project's files on one disk, and the record of their source and patch | The server, with a new workload | A workload can't change it |

A **launch** keeps the meaning that today's plan gives it: one run of a harness, which the agents layer records. Each launch points to one instance, and an instance runs at most one launch. A caller describes a task or a conversation, the agents layer turns that into a workload, and each instance of the workload boots without the layer below ever learning that an agent works there.

![A person, a script, or a workflow creates an AgentTask or an AgentConversation, or a one-off Workload. For a task or conversation, the server creates one Workload. It creates each WorkloadInstance of a workload, one at a time, and each instance runs at most one launch. A workload has disks, and can hold a workspace disk that leaves it later.](./creates.d2)

## What survives

The next instance of a workload gets these from the one before:

| What | Next instance: idle stop, change, or crash | New image | Host lost | Workload deleted |
| --- | --- | --- | --- | --- |
| Each container's root filesystem, with installed packages, `/tmp`, and `/var/tmp` | The same | New from the image | As in the last stored copy | Gone |
| Volumes on a disk, such as the home folder and `/workspace` | The same | The same | As in the last stored copy | Gone. A workspace can stay |
| Data of an add-on, such as Docker's images | The same, after [a trial](trials.md) | The same | As in the last stored copy | Gone |
| Volumes in memory: `/run`, `/dev/shm` | Empty | Empty | Empty | Gone |
| Processes and memory | Gone | Gone | Gone | Gone |
| [Files that afakt takes fresh](security.md#files-that-a-boot-takes-fresh), such as `af` and the harness | New | New | New | Gone |
| [Output of the containers](workloads.md#output), for `logs` | Kept for the old instance. The new one starts its own | The same | What the server had received | Gone |
| Results, patches, and transcripts on the server | Kept | Kept | Kept | Kept until somebody deletes the task or conversation |

After a crash, *the same* means the disks as the crash left them, so they can lack a write that a program didn't sync. If the harness wrote its conversation in that way, you can lose the last turn.

## Pages

| Page | Covers |
| --- | --- |
| [Workloads and instances](workloads.md) | Both objects, the template, who may change what, phases, counters, the effect of each field's change, and a comparison with KubeVirt |
| [Tasks and conversations](agents.md) | Both types, the profile, the names below them, routes, crashes, and profile changes |
| [Storage](storage.md) | Which disk belongs to whom, stored copies, the workspace, and what changes in the workspace designs and their first builds |
| [Security](security.md) | The files that a boot takes fresh, the home folder that afakt now keeps, and rights that a change adds |
| [Schemas](schemas.md) | The JSON Schema files and an example of each object |
| [Dropped and replaced](replaced.md) | Each part of today's design that this removes or moves to later |
| [What changes after approval](changes.md) | The pages, requirements, and terms to update |
| [Trials](trials.md) | What nobody knows yet, and what each unknown blocks |

Short of time? Read the questions first.

This RFC says which storage survives and who owns it. A second RFC defines the fields for disks, volumes, mounts, and config maps. Until then, they stay as the designs have them today. It also says what agents get in place of `/input`, `/context`, and `/output`. Another RFC defines the entries of `credentials`, and how the proxy uses them.

`Job` and `ScheduledJob` come later, and this RFC doesn't design them. Both fit these objects, because each creates workloads from a `WorkloadTemplate` and is their owner.

Out of scope: a person's own sandbox that stops and starts, and secrets as environment variables or files.

## Questions

| # | Question | Recommendation |
| --- | --- | --- |
| 1 | A ruling says that an agent has one provider for each workload. Is it one for each instance instead? | One for each instance. A conversation then keeps its disks when its account or provider changes. Until there's an answer, the ruling holds, and [another provider needs another workload](workloads.md#provider-user-and-security-level) |
| 2 | An earlier ruling ties a workload to one hypervisor. Stored disks are plain ext4. May an instance use another hypervisor? | No, for now. Keep the ruling, and decide again after [the trials](trials.md) pass for a pair of hypervisors |
| 3 | [`WorkloadTemplate`](workloads.md#the-template) has a `WorkloadSpec`, and not a `WorkloadInstanceSpec` as decided earlier. Agreed? | Yes, because only the server creates instances now |
| 4 | The name *template* already stands for a named part of a spec with versions. Which one gets another name? | The older one becomes **workload defaults** |
| 5 | Does afakt need an `Agent` object beside `AgentTask` and `AgentConversation`? | No. Each task and each conversation is one agent, which has its own ID and rights |
| 6 | Root can change the programs that enforce a restriction, and the next boot now keeps those changes. [What then?](security.md#programs-from-the-kept-layer) | For a profile with restrictions, the server refuses root, the `privileged` preset, the Docker add-on, and a setting without `no_new_privileges` |
| 7 | Does a one-off workload get another instance after its command ends? | No. `exec` and `shell` refuse it, and a new workload starts the next piece of work |
| 8 | Does anything delete a workload by time? | No. A lease ends an instance. Only a delete removes disks and the output of its instances. A retention time can come later, with numbers on disk use |
