---
type: Architecture
title: Workloads and instances
description: The lasting workload, the instance for each boot, who may change them, and what a change of each field does.
x-afakt-id: 01mb1aawx5etg8d5cvzpcg1qcy
x-afakt-architecture-status: draft
x-afakt-relations:
  derived-from: [../../../rfcs/archived/0008-workload-objects/index.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T16:31:28Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 1.5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workloads and instances

## The types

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

A **launch** is one run of a harness, which the agents layer records. Each launch points to one instance, and an instance runs at most one launch. A caller describes a task or a conversation, the agents layer turns that into a workload, and each instance of the workload boots without the layer below ever learning that an agent works there.

![A person, a script, or a workflow creates an AgentTask or an AgentConversation, or a one-off Workload. For a task or conversation, the server creates one Workload. It creates each WorkloadInstance of a workload, one at a time, and each instance runs at most one launch. A workload keeps its disks, and one of them is the workspace. New workloads can start from a WorkloadSnapshot, which copies those disks.](./creates.d2)

## Workload and instance

| | `Workload` | `WorkloadInstance` |
| --- | --- | --- |
| Meaning | The lasting place for a piece of work | One boot: one virtual machine on one worker |
| Lives | Until somebody deletes it, or [its retention time](storage.md#deletion-by-age) runs out | Until its virtual machine is gone. afakt never boots it again |
| Has | A `spec`, disks, and the record of its instances | An unchanged copy of the workload's spec, and what happened |
| Tied to a worker | Only while that worker has the newest copy of its disks | From its claim to its end |
| Callers | Create, read, change, and delete it | Read it |

Both have `metadata`, `spec`, and `status`, and each has a list type. The server keeps the state of both, and [the scheduler](scheduling.md) gives each instance its worker. For every field, see the [schemas](../../../rfcs/archived/0008-workload-objects/schemas.md), which stay with the RFC until a build moves them into `api/`. [Rules and limits](spec/rules.md) has the rest.

The database allows at most one instance of a workload that hasn't ended, and a [suspended](#idle-conversations) one counts. It also allows at most one workload for each disk. To give a worker an instance, it records a reservation, which assigns one slot and one set of disks.

## What survives

A resume from memory continues the same instance, as if there had been no break. The next instance of a workload gets these from the one before:

| What | Resume from memory | Next instance: long break, change, or crash | New image | Host lost | Workload deleted |
| --- | --- | --- | --- | --- | --- |
| Each container's root filesystem, with installed packages, `/tmp`, and `/var/tmp` | The same | The same | New from the image | As in the last stored copy | Gone |
| Volumes on a disk, such as the home folder, `/workspace`, and `/mnt/workload/output` | The same | The same | The same | As in the last stored copy | Gone. A delete can [take a snapshot first](../workspaces/volume.md#deletion) |
| `/mnt/workload/input` | The same | New, with the same files | New, with the same files | New, with the same files | Gone |
| Data of an add-on, such as Docker's images | The same | The same, after [a trial](instance-trials.md) | The same | As in the last stored copy | Gone |
| Volumes in memory: `/run`, `/dev/shm` | The same | Empty | Empty | Empty | Gone |
| Processes and memory | The same | Gone | Gone | Gone | Gone |
| [Files that afakt takes fresh](kept-files.md#files-that-a-boot-takes-fresh), such as `af` and the harness | The same | New | New | New | Gone |
| [Output of the containers](#output), for `logs` | Goes on | Kept for the old instance. The new one starts its own | The same | What the server had received | Kept for [its own time](storage.md#deletion-by-age) |
| Results, patches, and transcripts on the server, and [stored outputs](input-output.md#stored-as-an-image) for their own time | Kept | Kept | Kept | Kept | Kept until somebody deletes the task or conversation |

After a crash, *the same* means the disks as the crash left them, so they can lack a write that a program didn't sync. If the harness wrote its conversation in that way, you can lose the last turn.

## The template

The server creates a workload from a `WorkloadTemplate`, which is `metadata` and a `spec` of type `WorkloadSpec`. Tasks and conversations have one at `spec.workload.template`, and later so do jobs.

**Each of those types exposes the whole template,** so a caller can set any field of a workload, also [`credentials`](../../../rfcs/0009-credential-brokering/rules.md). Whoever writes an entry needs the right to use its secret, so an agent can't write one. For every other field there's a default. Some defaults depend on the type and its settings, so a task with the harness `codex` gets the image for Codex. If a value contradicts the type, such as any `llmProfile` for a task, the server refuses it.

| Field left out | One-off workload | Task or conversation |
| --- | --- | --- |
| `containers` | One, named `main`. Without a command, it waits for `exec` and `shell` | One, named `main`, which runs the harness |
| `image` | The server's default image | The default image for the harness |
| `security` | `Standard` | The profile's `default`, and `Strict` without one |
| `restartPolicy` | `Never` | `Never` |
| `llmProfile` | None, so no access to models | Always left out. [The server picks one](../agents/tasks-and-conversations.md#llm-profiles) for each instance |
| `credentials` | None, so afakt doesn't add a credential | The same |

afakt doesn't store templates under a name. A person who wants to use the same settings again keeps them in a file.

## Spec and status

**A stored spec has what its caller wrote, with the fixed defaults.** The server writes a default into it once, when somebody creates the object. A later version of afakt with another default doesn't change that object. The server adds nothing else to a caller's spec.

That includes the template of a task or conversation. Some defaults depend on the agent, such as the image for its harness. Only the `Workload` that the server creates from the template has those.

**What the server picks or computes goes into `status`:**

| Pick | Where | How long it holds |
| --- | --- | --- |
| The digest behind an image's tag | `status.images` of the workload | Until somebody changes `image`. The next instance uses the same digest, even if the tag has moved |
| The output that an input without a `digest` gets | `status.input` of the workload | As long as the workload exists |
| The version of a named profile | `status.agent.profile` of the task or conversation | Until somebody [changes `agent`](../agents/tasks-and-conversations.md#changes-of-a-conversations-profile) |
| Each container's security settings after all steps, and the versions of its add-ons | `status` of the instance | One boot |

A caller can also choose any of the first three in the spec. For an image, the reference then has the digest. An input takes a `digest`, and a profile a `generation`.

## Owners

Each workload that the server creates for a task or conversation has an **owner** in `metadata.owner`: a type and an ID. The workloads layer knows nothing else about it, and nothing about agents. **A workload with an owner refuses changes from anybody but the owner's layer.** That covers a change of the spec, a new instance, and a delete. Such a request gets `WorkloadOwned`, with the owner's type and ID. Without the rule, a direct change could get around the limits of the profile. The public API has no way to set or pass one. Only a layer in the server sets it, at creation and in process, and it never changes afterward. A workload without an owner never gets one.

Whoever has the permission can read, `exec`, and `shell`, subject to [exclusive use](launchers.md#exclusive-use). Quarantine, egress block, and the emergency stop act on the instance, so they work on every workload. They aren't changes of its spec.

## Starting and stopping

Only the server creates an instance, when:

- somebody creates a workload,
- a conversation gets a message and its workload has no instance,
- a task continues after a crash, once by default,
- an account reaches its limit during a launch, and the work goes on with [another one from the agent's list](../agents/tasks-and-conversations.md#llm-profiles) at once. If none is free, or the task or conversation asked for one account, it goes on after the limit has passed,
- a change needs a new instance, as [the table](#effect-of-a-change) says,
- an instance fails before its main process runs, and the workload tries again.

The next instance on disks that have nothing from an earlier instance gets empty disks, as the [second-start requirement](../../../../../../requirements/worker/second-start.yaml) has it. With [`fromSnapshot`](snapshots.md#starting-from-one), it gets a fresh copy instead. Otherwise the disks don't change.

**Without a crash, an instance ends when:**

| Cause | Which workloads |
| --- | --- |
| Its main containers have ended | All |
| A conversation is idle for so long that its [saved memory](#idle-conversations) expires | Conversations |
| Its time limit passes, or its lease or active deadline runs out | All |
| Somebody cancels, stops, or deletes the work | All |
| A change needs a new instance | Conversations, after the running turn |
| The emergency stop or a quarantine hits it | All |

**afakt never suspends an instance in the middle of a turn,** because at that moment the harness has an open request to its model. A task runs until it's done. Only a conversation stops when idle, and only between turns. Some work has to wait a long time for something outside, such as CI or an approval. Then the workflow around the agent waits, and starts the next task or sends the next message when the answer is there.

A lease limits an instance, and not the workload. Otherwise a conversation that somebody leaves for a day would lose its files. **Neither its lease nor its active deadline counts the time in which an instance is `Suspended`.** Each new instance of a conversation gets its own lease, so a conversation can go on for months, although none of its instances can. The lease of a [quarantined and paused](containment.md) instance goes on. At its end, the supervisor destroys the machine and keeps the forensic data.

## Idle conversations

A break in a conversation can take a minute or a month. **The longer it takes, the less afakt keeps ready.** Each time is a [setting of the server](storage.md#deletion-by-age).

| Stage | Starts | What afakt keeps | What the next message does |
| --- | --- | --- | --- |
| Running | At the end of a turn | The running virtual machine | Starts a turn |
| Suspended | After `idleTimeout`, 5 minutes by default | Its memory and disks on the worker | Resumes the same instance, with its processes |
| Stored, with a copy on the worker | 1 hour later | Its disks. The worker and the server each have a copy | Starts a new instance. The scheduler prefers that worker, unless it has no free slot or [another waiting launch fits only there](../../../../../../requirements/server/spare-the-only-mac.yaml) |
| Stored | 24 hours later, or earlier if the worker needs the room | Its disks on the server | Starts a new instance on any worker that fits |

**Suspending.** This only happens between turns, when no message waits.

1. The guest pauses the programs in all containers. It then makes the patch of the workspace and collects the files that leave the workload, as at the end of an instance. The worker sends both to the server.
2. The guest writes everything to its disks and freezes their file systems. That way, the disks also work without the memory.
3. The worker pauses the virtual machine and saves its memory to an encrypted file. The key belongs to this one file.
4. The process of the virtual machine ends, and its slot is free. The instance is `Suspended`.

The patch comes before the freeze, since nobody can make it once the guest is gone. It matches the frozen disks, because the paused programs can't change a file before the freeze. It becomes the result of the launch if the instance never runs again. After a resume, the next suspension or the end of the instance makes a new patch that replaces it.

**Resuming from memory.** The server reserves a slot on the same worker. That worker restores the memory and deletes the file. Then the guest gets the right time and thaws its file systems. After that, the paused programs go on. Its connections to the worker start again. The number of the instance stays, and so do its volumes in memory and its processes.

**Saved memory works once, on its worker, with the disks as they were at the save.** Sometimes the worker has to delete it without a resume:

- after its time has run out,
- when a message arrives and the worker has no free slot,
- for a change that needs a new instance,
- after a change of the worker's hypervisor or processor,
- after an update of afakt on the worker, because the guest, the supervisor, and the proxy come from the same release,
- if the restore fails.

That ends the instance with `Succeeded` and the reason `Idle`. Its worker stores the frozen disks as one set, from which the next instance starts. With no free slot, the message has to wait for that copy, and then any worker that fits can take it.

**This order has a price.** Only one worker has the newest disks during the first hour of a break. Losing that worker takes the conversation back to [its last stored copy](#crashes). Storing the disks at each suspension would avoid that, but it copies them again for every short break.

**The build can come in steps.** First, a conversation goes from running straight to stored. Second, the worker keeps its copy for a while. Saved memory comes last, for each hypervisor once [its trial](instance-trials.md) passes.

## Phases

The phases of an instance are those of one boot, and the workload has those that last across boots. In both, a phase says where the object is, and a reason beside it says why, which lets a program act on the phase while a person reads the reason.

| Instance `phase` | Meaning |
| --- | --- |
| `Waiting` | No worker has claimed it |
| `Provisioning` | A worker prepares the virtual machine and the disks, up to the start of the main containers |
| `Running` | The main containers have started |
| `Suspended` | The worker has saved its memory, and the virtual machine doesn't run. It can go back to `Running` |
| `Stopping` | afakt ends it |
| `Quarantined` | Cut off and paused |
| `Succeeded`, `Failed` | Ended, and the status has the reason. Final |
| `Lost` | Ended without a plan. Final |

| Workload `phase` | Meaning |
| --- | --- |
| `Active` | It has an instance that waits, runs, or stops |
| `Idle` | It has no instance, or a suspended one. afakt keeps the disks, and the next message continues. A new conversation starts here, before its first instance |
| `Finished` | A one-off workload whose instance ended, or the workload of an ended task. It gets no more instances, and [keeps its disks for a while](storage.md#deletion-by-age) |
| `Blocked` | A person has to decide, because the newest disks are on a host that's gone, or a quarantine ended with a destroy |
| `Lost` | No copy of its disks exists. Final, unless an operator restores an older copy |
| `Terminating`, `Terminated` | A delete is under way, or done. The reason says whether somebody asked for it or its time ran out. The record remains |

**After a quarantine that ends with a destroy, the server waits for an operator** before it creates another instance. Something on these disks made somebody suspect an attacker. The workload is `Blocked` until an operator allows the next instance or deletes it.

## One-off workloads

`afakt workload run`, `create`, `exec`, `shell`, and `stop` keep working. A workload that a person creates has no owner. Only one instance runs its command, and an instance that failed before its main process ran can lead to another one. The end of its command, a `stop`, or its lease makes the workload `Finished`, which frees its memory and keeps its files. From what the host stored, `logs`, `diff`, and `wait` still work. `exec` and `shell` refuse it, and so does everything else that needs a new instance.

**An ended command can't start again,** because the container's command is [its PID 1](container-init.md). To run it once more, create another workload.

`run --rm` deletes the workload, as before. A workload without a command waits with `catatonit` until a `stop`, a `delete`, or the end of its lease.

## Output

This section is about what the containers print. [Input and output](input-output.md) covers files and results.

For each instance, the server keeps the output of its containers apart, with the same limit for each. `logs` shows the newest instance, and `--instance NUMBER` an earlier one (proposed).

The server keeps the output of an ended instance for [a time of its own](storage.md#deletion-by-age), also after a delete of the workload.

For the agent's own words, read the transcript of the task or conversation.

## Counters

| Name | Counts | Goes up |
| --- | --- | --- |
| `generation`, in `metadata` | Versions of a spec | At each change of the spec |
| `number`, in an instance's `spec` | Instances of a workload | At each new instance |
| `disksVersion` | The disks of a workload, saved together as one set | At each confirmed save |

Each instance records the first and the last value that it saw. Its `spec.generation` is the spec that it started with, and `status.appliedGeneration` is the last one that changed it in place. Its `spec.disksVersion` is the set that it started from, and `status.savedDisksVersion` is the set that it saved last.

**Each disk keeps the number of the last set that included it.** **The instance number is the fence.** The server refuses each write and report from an instance that has ended or has a lower number than the current one. A host that returns with an old virtual machine can't act on the workload. Resuming a suspended instance doesn't change its number, because it's the same boot.

## Effect of a change

Which one applies depends on the field, and the caller has no choice in it.

| Result | Meaning |
| --- | --- |
| In place | The running instance changes |
| New instance | The next instance gets it, and keeps all disks |
| New root | In the next instance, that container's root filesystem starts again from the image, and volumes remain |
| Refused | The server refuses the change |

| Field | Result |
| --- | --- |
| `resources.vcpus`, `resources.memory` | New instance. A virtual machine can't grow |
| `resources.disks` | Refused, until the RFC on volumes says whether a disk can grow |
| `workerSelector` | New instance. Refused if it would change the CPU architecture, because programs on the disks only run on the same one |
| `priority` | In place |
| `lease`, `activeDeadline`, `terminationGrace`, `restartPolicy` | In place |
| `workspace`, `fromSnapshot`, `input` | Refused. Other files to start from mean another workload |
| `llmProfile` | Refused, because a one-off workload never gets a new instance. A task's or conversation's workload doesn't have this field |
| `security` and `addons` of the workload | New instance |
| `defaultContainer` | In place |
| `volumes` | Refused, until the RFC on volumes |
| `output.enabled`, `output.maxSizeBytes` | Refused, because each comes with a disk |
| `output.required`, `output.resultsSchema` | In place, from the next turn |
| `retention` | In place |
| `files` | New instance, because afakt writes them before the main process starts |
| `credentials`: a new or wider entry, including a change of its secret | New instance. A program that already runs never gains access |
| `credentials`: one entry less, or fewer rights for one | In place. Requests that run with it end |
| A new entry in `initContainers` or `containers` | New instance |
| A removed container | New root, which drops that container's root filesystem and keeps volumes |
| A renamed container | Refused. The name identifies its root filesystem |
| `image` of a container | New root. The server looks up the digest again. With the same one, nothing changes |
| `command`, `args`, `hold`, `env`, `workingDir`, `tty`, `stdin`, `stdinContent` | New instance |
| `user`, `mounts`, `ports`, and a container's `security` and `addons` | New instance |
| `restartPolicy`, `resources`, and probes of a container | In place |

A change of more than one field gets the strictest of their results. From the strictest, the order is a refusal, a new root, a new instance, and a change in place.

**A change that takes rights away acts at once.** Examples are a stricter `security`, a removed add-on, a removed credential, or a removed LLM profile. Where the host enforces the right, such as the model gateway, the workload proxy, or the network, it changes under the running instance. For an entry of `credentials`, that comes with the [step for withdrawal](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps). Until then, a running workload keeps the value. Where only the guest applies it, the server ends the instance, and a running turn becomes `Interrupted`. A change that both adds and takes away also takes away at once.

**A suspended instance** takes a change in place when it runs again. For a change that needs a new instance, the worker deletes the saved memory and stores the disks. The next message then starts that instance.

**A caller sees a waiting change** in two places. The workload has the condition `RestartRequired`, like KubeVirt's, and `status.pendingChanges` lists the fields. `status.observedGeneration` is the newest version that the running instance has. An owner's layer acts on the condition. A one-off workload never gets a next instance. For such a workload, the server refuses a change that needs one.

## Provider, user, and security level

Each instance has one provider, user, and security level. Another one needs a new instance of the same workload, with the same files. A workload with an owner still never serves another task or conversation.

Root is a choice for one launch, as before. [The task or message requests it](../agents/tasks-and-conversations.md#root), and the workload's stored spec doesn't keep it.

## Crashes

An instance that crashes is `Lost`, with its reason. **`Lost` is final for an instance, and not for its workload.** Its disks are still on the host, and the next instance gets these files as the crash left them.

After a crash, afakt can't tell which work already happened. What keeps the next instance from repeating a turn? A task's new instance gets a prompt to check what's done, and a conversation waits.

- **A conversation** waits for a message, and a queued message counts.
- **A task** [continues by itself](../agents/tasks-and-conversations.md#after-a-crash).
- **While a host doesn't answer, everything waits.** The instance keeps its phase, and the condition `WorkerReachable` is false. A disk must never have a second writer, and nobody can tell whether the first machine still runs.
- **If the host never comes back,** only the last stored copy is left. A long turn can then lose hours of work in files. The transcript is on the server already. A person removes the worker. The instance becomes `Lost`, and the workload `Blocked`. That person then either continues from the copy, which loses the newer work, or deletes the workload. How to tell afakt to continue isn't designed yet.

## Compared with KubeVirt and Kubernetes

[KubeVirt 1.10](https://github.com/kubevirt/kubevirt/blob/b0c8f3da95be1137d2285198b89a1e2323ec9278/api/openapi-spec/swagger.json) has `VirtualMachine` for the lasting object and `VirtualMachineInstance` for each run. A workload and an instance take that split, `spec`, `status`, conditions, `generation`, `observedGeneration`, and `RestartRequired`. The container fields come from the Kubernetes Pod. Not everything fits.

| Subject | KubeVirt | afakt | Why |
| --- | --- | --- | --- |
| Who makes an instance | Anybody may create a `VirtualMachineInstance` | Only the server | An instance is a record of one boot, and its number is a fence |
| Desired running state | `runStrategy` | None | Callers don't start a workload, and can only stop a one-off one. The owner's layer requests instances |
| The template inside the lasting object | `spec.template` has the instance's spec | `WorkloadSpec` has the fields itself | afakt's template makes a workload |
| `apiVersion` and `kind` | In every object | None | The route gives the type, and afakt has one version of its API, without conversion |
| Names and values | `camelCase`, and `CamelCase` for values | [The same](../08-crosscutting-concepts.md#naming) | One style that people know already. The database keeps `snake_case` for its names |
| Identity | `uid` | `id`, a TypeID | Like every other object of afakt |
| Owners | A list in `ownerReferences` | One in `metadata.owner` | Only one party may change a workload |
| Running node | `nodeName` | `status.worker` | afakt calls a node a worker |
| Live migration and resources added to a running machine | Yes | No | afakt moves disks between workers. Saved memory stays on the worker that wrote it |
| Instance phases | `Pending`, `Scheduling`, `Running`, and others | `Waiting`, `Provisioning`, `Running`, and others | afakt's words for a worker's claim |

[ax](https://github.com/google/ax/blob/5cd7bedf514587ad14c00cbd50e0aeefb95412bc/pkg/apis/v1alpha1/task.proto) has `Task` with `spec` and `status`, and [sessions](https://github.com/google/ax/blob/5cd7bedf514587ad14c00cbd50e0aeefb95412bc/pkg/apis/v1alpha1/agent_service.proto) that take one input at a time. [Agent Substrate](https://github.com/agent-substrate/substrate/blob/e25999d9378a3ea22b66ef61b6bc9bb90c92c818/docs/concepts/architecture.md) keeps an actor's volumes when its template changes, and ties the root filesystem and memory to the old template. afakt keeps the root filesystem across spec changes, except for a new image. It keeps memory only for a short break on the same worker.

## Jobs

A later `Job` has a `WorkloadTemplate` in its spec and is the owner of the workloads that it creates. `ScheduledJob` creates jobs from a schedule. Both need a new owner type in these objects.
