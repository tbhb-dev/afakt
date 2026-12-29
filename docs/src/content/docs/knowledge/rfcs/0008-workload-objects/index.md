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

1. **A workload lasts.** It lives as long as its task or conversation, and keeps its disks. Its `spec` can change, and its `status` says where it is.
2. **Each boot is a `WorkloadInstance`.** It's a new virtual machine on a freshly chosen worker, and it never starts again. Only the server creates and changes instances. Callers read them.
3. **A change of a workload's spec** either changes the running instance, or waits for the next one. The changed field decides which.
4. **`AgentTask` and `AgentConversation` are separate types** that share `AgentProfileSpec`. A task's profile is frozen. A conversation's profile can change, and a change may add rights.
5. **After an idle stop or a crash, the files come back.** That covers each container's root filesystem and every volume on a disk. Volumes in memory start empty.

The operator decided these five points. **The other statements in these pages are proposals** unless they describe what exists today. afakt has built none of this yet.

## The objects

| Object | What it is | Who creates it | Who changes its spec |
| --- | --- | --- | --- |
| `AgentTask` | One piece of work for an agent, with a result at its end | A person, a script, or a workflow | Nobody. Its spec is final |
| `AgentConversation` | A conversation with an agent that takes further messages, days apart | The same | The operator or the conversation's creator |
| `AgentProfile` | A named `AgentProfileSpec`: harness, model, restrictions, and the highest security level | A person | Its owner. A change doesn't reach tasks and conversations that exist |
| `Workload` | The lasting place that the work runs in, with its spec and disks | A person, or the server for a task or conversation | Its owner only, if it has one |
| `WorkloadInstance` | One boot of a workload | Only the server | Only the server |
| `WorkloadTemplate` | Metadata and a `WorkloadSpec`, from which the server creates a workload | Part of another object's spec | With that object |
| `Workspace` | The project's files on one disk, with their source and patch | With a workload, or by name | Has no spec that a workload changes |

A **launch** stays what it is today in the plan: one run of a harness, recorded by the agents layer. Each launch points to one instance, and an instance runs at most one launch.

![A person, a script, or a workflow creates an AgentTask or an AgentConversation, or a one-off Workload. For a task or conversation, the server creates one Workload. It creates each WorkloadInstance of a workload, one at a time, and each instance runs at most one launch. A workload has disks, and can hold a workspace disk that leaves it later.](./creates.d2)

## What survives

The next instance of a workload gets these from the one before:

| What | Next instance: idle stop, change, or crash | New image | Host gone for good | Workload deleted |
| --- | --- | --- | --- | --- |
| Each container's root filesystem, with installed packages, `/tmp`, and `/var/tmp` | The same | New from the image | As in the last stored copy | Gone |
| Volumes on a disk: the home folder, `/workspace`, `/output`, and others | The same | The same | As in the last stored copy | Gone. A workspace can stay |
| Data of an add-on, such as Docker's images | The same, after [a trial](trials.md) | The same | As in the last stored copy | Gone |
| Volumes in memory: `/run`, `/dev/shm` | Empty | Empty | Empty | Gone |
| Processes and memory | Gone | Gone | Gone | Gone |
| [Files that afakt takes fresh](security.md#files-that-a-boot-takes-fresh), such as `af`, the harness, and `/input` | New | New | New | Gone |
| Records on the server: results, patches, and transcripts | Kept | Kept | Kept | Kept until the task or conversation is deleted |

"The same" after a crash means the disks as the crash left them. A write that no program synced can be missing. If the harness wrote its conversation in that way, the last turn can be lost.

## Pages

| Page | Covers |
| --- | --- |
| [Workloads and instances](workloads.md) | The two objects, the template, who may change what, phases, counters, what each field's change does, and how these compare with KubeVirt |
| [Tasks and conversations](agents.md) | The two types, the profile, the names below them, routes, crashes, and profile changes |
| [Storage](storage.md) | Which disk belongs to whom, stored copies, the workspace, and what changes in the workspace designs and their first builds |
| [Security](security.md) | The files that a boot takes fresh, the home folder that now survives, and rights that a change adds |
| [Schemas](schemas.md) | The JSON Schema files and an example of each object |
| [Dropped and replaced](replaced.md) | Each part of today's design that this removes or moves to later |
| [What changes after approval](changes.md) | The pages, requirements, and terms to update |
| [Trials](trials.md) | What nobody knows yet, and what each unknown blocks |

This RFC says which storage survives and who owns it. A second RFC defines the fields for disks, volumes, mounts, and config maps. Until then, they stay as the designs have them today.

`Job` and `ScheduledJob` come later. Each creates workloads from a `WorkloadTemplate` and owns them, so these objects already fit them. This RFC doesn't design them.

afakt doesn't get a person's own sandbox that stops and starts, and no secrets as environment variables or files.

## Questions

| # | Question | Recommendation |
| --- | --- | --- |
| 1 | A ruling says that an agent has one provider for each workload. Is it one for each instance instead? | One for each instance. A conversation then keeps its disks when its account or provider changes. Until there's an answer, the ruling holds, and [another provider needs another workload](workloads.md#provider-user-and-security-level) |
| 2 | An earlier ruling ties a workload to one hypervisor. Stored disks are plain ext4. May an instance use another hypervisor? | Not yet. Keep the ruling, and decide again after [the trials](trials.md) pass for a pair of hypervisors |
| 3 | [`WorkloadTemplate`](workloads.md#the-template) has a `WorkloadSpec`, and not a `WorkloadInstanceSpec` as decided earlier. Agreed? | Yes, because only the server creates instances now |
| 4 | The name "template" already stands for a named part of a spec with versions. Which one gets another name? | The older one becomes **workload defaults** |
| 5 | Do we need an `Agent` object beside `AgentTask` and `AgentConversation`? | No. Each task and each conversation is one agent, with its own ID and rights |
| 6 | Root can change the files that enforce a restriction, and those changes now survive. [What happens then?](security.md#what-the-mounts-dont-cover) | For a profile with restrictions, the server refuses root, the `privileged` preset, the Docker add-on, and a setting without `no_new_privileges` |
| 7 | Does a one-off workload get another instance after its command ends? | No. `exec` and `shell` refuse it, and a new workload starts the next piece of work |
| 8 | Does anything delete a workload by time? | No. A lease ends an instance. Only a delete removes disks. A retention time can come later, with numbers on disk use |
