---
type: RFC Page
title: Workloads and instances
description: The lasting workload, the instance for each boot, who may change them, and what a change of each field does.
x-afakt-id: 01mb1aawx5etg8d5cvzpcg1qcy
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T16:31:28Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads]
sidebar: {order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workloads and instances

## The two objects

| | `Workload` | `WorkloadInstance` |
| --- | --- | --- |
| What it is | The lasting place for a piece of work | One boot: one virtual machine on one worker |
| Lives | Until someone deletes it | Until its virtual machine is gone. It never starts again |
| Holds | Its `spec`, its disks, and the record of its instances | A resolved copy of the spec for this boot, and what happened |
| Tied to a worker | Only while the worker has the newest copy of its disks | For its whole life |
| Callers | Create, read, change, and delete it | Read it |

Both have `metadata`, `spec`, and `status`, and each has a list type. The server keeps the state of both. A workload replaces today's record of a workload, and an instance replaces the row of a start in the [scheduling design](../../engineering/architecture/workloads/scheduling.md). [The schemas](schemas.md) have every field.

A workload has at most one instance that hasn't ended, and each disk belongs to at most one workload. The database enforces both. A worker gets an instance through a reservation there, which gives one slot and one set of disks to one instance.

## The template

A `WorkloadTemplate` is `metadata` and a `spec` of type `WorkloadSpec`. A task, a conversation, and later a job each contain one at `spec.workload.template`, and the server creates a workload from it.

The operator had said earlier that the template's spec is a `WorkloadInstanceSpec`. Since then, only the server creates instances, so **this changes the earlier wording.** A template that described an instance would have fields, such as the instance number, that no caller sets.

The [existing design](../../engineering/architecture/workloads/spec/templates.md) uses "template" for something else: a named part of a spec with versions, which fills in what the caller leaves out. afakt needs two names. That one becomes **workload defaults**, with `--defaults NAME` in place of `--template NAME`.

## Owners

A workload that the server creates for a task or conversation has an **owner** in `metadata.owner`: a type and an ID. The workloads layer knows nothing else about it, and nothing about agents.

**A workload with an owner refuses changes from anybody but the owner's layer.** That covers a change of the spec, a new instance, and a delete. The server answers `workload-owned` and names the owner. Without the rule, a direct change could get around the limits of the profile.

The public API never sets or passes an owner. A layer in the server sets it in process, at creation, and it never changes. A workload without an owner never gets one.

Reading, `exec`, `shell`, and `logs` stay open to whoever has the permission, subject to [exclusive use](../../engineering/architecture/workloads/launchers.md#exclusive-use). Quarantine, egress block, and the emergency stop act on the instance and work on every workload, because they aren't changes of its spec.

## Starting and stopping

Only the server creates an instance, when:

- somebody creates a workload,
- a conversation gets a message and its workload has no instance,
- a task continues after a crash, once by default,
- a change needs a new instance, as [the table](#what-each-change-does) says,
- a start fails before the main process ran, and the workload tries again.

A repeated start on disks that have nothing from an earlier instance gets empty disks, as the [second-start requirement](../../../../../requirements/worker/second-start.yaml) has it. Otherwise it gets the disks as they are.

**Without a crash, an instance ends when:**

| Cause | Which workloads |
| --- | --- |
| Its main containers have ended | All |
| A conversation has no turn and no queued message for its idle delay, 5 minutes by default | Conversations |
| Its time limit, its lease, or its active deadline ends | All |
| A person cancels a task, interrupts a conversation, or deletes the object | All |
| A change needs a new instance | Conversations, after the running turn |
| The emergency stop or a quarantine | All |

**Nothing suspends an instance in the middle of a turn,** because the harness then has an open request to its model. A task runs until it's done. Only a conversation stops when idle, and only between turns. If work has to wait for something long outside, such as CI or an approval, the workflow around the agent waits, and then starts the next task or sends the next message.

A lease limits the life of an instance, and no longer terminates the workload. Otherwise a conversation that somebody leaves for a day would lose its files.

## Phases

A workload no longer has the states `created` and `exited`. The instance has the states of one boot, and the workload has those that last across boots.

| Instance `phase` | Meaning |
| --- | --- |
| `waiting` | No worker has claimed it |
| `provisioning` | A worker prepares the virtual machine and the disks, up to the start of the main containers |
| `running` | The main containers have started |
| `stopping` | afakt ends it |
| `quarantined` | Cut off and paused |
| `succeeded`, `failed` | Ended, and the status has the reason. Final |
| `lost` | Ended without a plan. Final |

| Workload `phase` | Meaning |
| --- | --- |
| `active` | It has an instance that hasn't ended |
| `idle` | No instance. The disks are kept, and the server can create the next one |
| `finished` | A one-off workload whose instance ended, or the workload of an ended task. It gets no more instances. Its disks stay until a delete |
| `blocked` | A person has to decide: the newest disks are on a host that's gone, or a quarantine ended with a destroy |
| `lost` | No copy of its disks exists. Final, unless an operator restores an older copy |
| `terminating`, `terminated` | A delete is under way, or done. The record stays |

**After a quarantine that ends with a destroy, afakt creates no new instance by itself.** The disks hold what made somebody suspect an attacker. The workload is `blocked` until an operator allows the next instance or deletes it.

## One-off workloads

`afakt workload run`, `create`, `exec`, and `shell` stay. A workload that a person creates has no owner and one instance. When its command ends, or a `delete` or lease ends it, the workload is `finished`. `logs`, `diff`, and `wait` still work from what the host stored, and `exec` and `shell` refuse it.

A command that no longer runs can't start again. The existing [ruling on the first process](../../engineering/architecture/workloads/container-init.md) keeps the container's command as PID 1. What that design says about a `start` before the next `exec` now means a new instance, and no command for people asks for one.

`run --rm` deletes the workload, as before. A workload without a command holds with `catatonit` until a `delete` or its lease.

## Counters

| Name | Counts | Goes up |
| --- | --- | --- |
| `generation`, in `metadata` | Versions of a spec | At each change of the spec |
| `number`, in an instance's `spec` | Instances of a workload | At each new instance |
| `disks_version` | The disks of a workload, saved together as one set | At each confirmed save |

Each instance records the first and the last value that it saw. Its `spec.generation` is the spec that it started with, and `status.applied_generation` is the last one that reached it in place. Its `spec.disks_version` is the set that it started from, and `status.saved_disks_version` is the set that it saved last.

**A disk carries the number of the last set that it was in.** When a disk leaves its workload, as a workspace does, it keeps that number. The next workload that takes it numbers its next set above it, so a disk's version never goes down.

**The instance number is the fence.** The server refuses each write and report from an instance that has ended or has a lower number than the current one. That replaces the lease generation. A host that returns with an old virtual machine can't act on the workload.

## What each change does

A change of a workload's spec has one of four results, and the field decides. The caller doesn't choose.

| Result | Meaning |
| --- | --- |
| In place | The running instance changes |
| New instance | The next instance gets it, and keeps all disks |
| New root | The next instance gets it. The root filesystem of the named container is new from the image, and volumes stay |
| Refused | The server refuses the whole change |

| Field | Result |
| --- | --- |
| `resources.vcpus`, `resources.memory` | New instance. A virtual machine can't grow |
| `resources.disks` | Refused, until the second RFC says whether a disk can grow |
| `worker_selector` | New instance. Refused if it would change the CPU architecture, because programs on the disks only run on the same one |
| `priority` | In place |
| `lease`, `active_deadline`, `termination_grace`, `restart_policy` | In place |
| `workspace` | Refused. Another workspace means another workload |
| `llm_profile` | New instance. A different provider is refused while [the ruling](#provider-user-and-security-level) holds |
| `security`, and `addons` of the workload | New instance |
| `default_container` | In place |
| `volumes` | Refused, until the second RFC |
| `run_files`, `files` | New instance, because afakt writes them before the main process starts |
| A container added to `init_containers` or `containers` | New instance |
| A container removed | New root: its root filesystem goes. Volumes stay |
| A container renamed | Refused. The name keys its root filesystem |
| `image` of a container | New root. A tag that resolves to the same digest is no change |
| `command`, `args`, `hold`, `env`, `working_dir`, `tty`, `stdin`, `input` | New instance |
| `user`, `mounts`, `ports`, and a container's `security` and `addons` | New instance |
| `restart_policy`, `resources`, and probes of a container | In place |

If a change has more than one field, the strictest result wins: refused, then new root, new instance, and in place.

**A change that takes rights away acts at once.** Examples are a stricter `security`, a removed add-on, or a removed LLM profile. Where the host enforces the right, such as the model gateway or the network, it changes under the running instance. Where only the guest enforces it, the server ends the instance, and a running turn is `interrupted`. A change that both adds and takes away also acts at once.

**A caller sees a waiting change** in two places. The workload has the condition `RestartRequired`, like KubeVirt's, and `status.pending_changes` lists the fields. `status.observed_generation` is the newest version that the running instance has. An owner's layer acts on the condition. For a one-off workload, the next instance never comes, so the server refuses a change that needs one.

## Provider, user, and security level

In the [existing design](../../engineering/architecture/agents/execution.md#the-agent-profile), another user or security level needs a new workload. That came from workloads whose files didn't survive. Now one instance has one provider, user, and security level, and another one needs a new instance of the same workload, with the same files. A workload with an owner still never serves another task or conversation.

A ruling says one provider for each workload. **That is the operator's ruling and stays until they answer [question 1](index.md#questions).** Until then, the server refuses a change of `llm_profile` to another provider. Another account of the same provider needs only a new instance.

Root is a choice for one launch, as before. [The task or message asks](agents.md#root), and the workload's stored spec doesn't keep it.

## Crashes

An instance that crashes is `lost`, with its reason. **`lost` is final for an instance, and no longer for a workload.** The disks are still on the host, so the next instance can use them.

The [lifecycle design](../../engineering/architecture/workloads/lifecycle.md#lost) says that a `lost` workload is final, because afakt can't tell which work already happened. That's still why no instance repeats a turn. A task's new instance is told to check what's done, and a conversation waits for a person or a program. The page has to say `lost` of the instance.

- **A conversation** waits for a message, and a queued message counts.
- **A task** [continues by itself](agents.md#after-a-crash).
- **While a host doesn't answer, everything waits.** The instance keeps its phase, and the condition `WorkerReachable` is false. Two virtual machines must never write to one disk, and nobody can tell whether the first one still runs.
- **If the host is gone for good,** only the last stored copy is left. A person removes the worker. The instance is `lost`, and the workload is `blocked`. A person picks: continue from the copy, which loses the newer work, or delete.

## Compared with KubeVirt and Kubernetes

[KubeVirt 1.10](https://github.com/kubevirt/kubevirt/blob/v1.10.0/api/openapi-spec/swagger.json) has `VirtualMachine` for the lasting object and `VirtualMachineInstance` for each run. A workload and an instance take that split, `spec`, `status`, conditions, `generation`, `observed_generation`, and `RestartRequired`. The container fields come from the Kubernetes Pod, as the existing design has them.

| Subject | KubeVirt | afakt | Why |
| --- | --- | --- | --- |
| Who makes an instance | Anybody may create a `VirtualMachineInstance` | Only the server | An instance is a record of one boot, and its number is a fence |
| Desired running state | `runStrategy` | None | Nobody starts or stops a workload. The owner's layer asks for instances |
| The template inside the lasting object | `spec.template` holds the instance's spec | `WorkloadSpec` has the fields itself | A template in our design makes a workload, not an instance |
| `apiVersion` and `kind` | In every object | None | A route names the type, and afakt has one version of its API, without conversion |
| Names | `camelCase` | `snake_case` | As in afakt's API today |
| Identity | `uid` | `id`, a TypeID | As in afakt's API today |
| Owners | A list in `ownerReferences` | One in `metadata.owner` | One owner can change a workload |
| Running node | `nodeName` | `status.worker` | afakt calls a node a worker |
| Live migration and hotplug | Yes | No | afakt moves disks between instances, and not memory |
| Instance phases | `Pending`, `Scheduling`, `Running`, and others | `waiting`, `provisioning`, `running`, and others | afakt's words for a worker's claim |

[ax](https://github.com/google/ax) has `Task` with `spec` and `status`, and a session for conversations with inputs one at a time. [Agent Substrate](https://github.com/agent-substrate/substrate/blob/main/docs/concepts/architecture.md) keeps an actor's volumes when its template changes, and ties changes to the root filesystem and memory to the old template. afakt keeps the root filesystem across spec changes, except for a new image, and keeps no memory.

## Jobs

A later `Job` has a `WorkloadTemplate` in its spec and owns the workloads that it creates. `ScheduledJob` creates jobs from a schedule. Both need a new owner type, and nothing else in these objects.
