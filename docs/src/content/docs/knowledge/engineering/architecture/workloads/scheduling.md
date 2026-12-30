---
type: Architecture
title: Workload scheduling
description: How the server chooses a worker for a workload. Covers the needs in a spec, the room on a worker, the waiting list, a pass of the scheduler, the placement states of an instance, the claim, and what happens when a worker or the server fails.
x-afakt-id: 01mazybekmfvbtcf4yjrabn0j4
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T04:10:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-29T04:10:00Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 2.5}
x-afakt-relations:
  describes:
    - ../../../../../../requirements/server/change-launch-priority.yaml
    - ../../../../../../requirements/server/drop-waiting-launch.yaml
    - ../../../../../../requirements/server/launch-order.yaml
    - ../../../../../../requirements/server/no-worker-fits.yaml
    - ../../../../../../requirements/server/nothing-starts.yaml
    - ../../../../../../requirements/server/silent-worker.yaml
    - ../../../../../../requirements/server/spare-the-only-mac.yaml
    - ../../../../../../requirements/server/waiting-launch.yaml
    - ../../../../../../requirements/server/worker-that-fits.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workload scheduling

Nobody names a worker. A workload's spec says what it needs, and one scheduler in the server chooses a worker for it, much as Kubernetes does for a pod. That goes for every workload, and nothing tells the scheduler whether an agent runs in one.

On `main`, workers report to the server, and `afakt worker` can list, label, `cordon`, `uncordon`, and `remove` them. The server doesn't choose a worker yet. You still give one in each launch, and the launch waits for that worker even when another is free. `unschedulable` doesn't stop such a launch. The server keeps rows for starts, their states, and stored content, but no worker takes a start from it yet. `remove` doesn't look at a worker's workloads, and a worker that returns doesn't destroy its old virtual machines.

## The parts

![A caller sends a workload spec to the API server, which refuses it if no worker could ever run it. Otherwise, the workload dispatcher starts. Another workflow, such as the agent dispatcher, can start it as a child and gets the result back. The dispatcher puts the workload on the waiting list. Workers report what they have to the server. From the list and the reports, the scheduler writes a reservation. After that, the dispatcher starts the workload runner on the task queue of the chosen worker. The worker claims the reservation before it boots the workload. At the end, it reports how the workload ended, and the dispatcher passes that on.](./scheduling.d2)

| Part | Where | What it does |
| --- | --- | --- |
| List of workers | Server's database | Keeps an object for each worker, with its labels, size, conditions, and last report |
| Instances | Server's database | Has one row for each [instance](instances.md#workload-and-instance) of a workload. It says what the instance waits for, and later how it ended. The reservation is in it too |
| Scheduler | Server | Chooses a worker for each instance that waits |
| [Workload dispatcher](../../../terms/workload-dispatcher.md) | Workflow in the server | Follows one instance from the waiting list to its end |
| [Workload runner](../../../terms/workload-runner.md) | Workflow on the worker | Claims the reservation, and follows the workload until its end. The worker's program boots it and cleans up |

The dispatcher and the runner are workflows in different programs. `afakt-server` has a Temporal worker of its own, for the workload dispatcher and every other workflow that doesn't run a workload itself. An [`afakt-worker`](../../../terms/afakt-worker.md) only serves the workload runner, on a task queue that belongs to its computer. Waiting always happens in the server, because there's no worker until the scheduler has chosen one.

[What workloads offer to launchers](launchers.md) has the operations for code that starts workloads, such as the agents layer.

## Needs of a workload

The needs are part of the [workload spec](spec/index.md), which has the structure and the names of a Kubernetes pod:

| Field | Meaning | Without it |
| --- | --- | --- |
| `workerSelector` | Labels that the worker must have, like `nodeSelector` of a pod | Any worker fits |
| `priority` | `Low`, `Normal`, or `Urgent`. It can change until the instance has a worker | `Normal` |
| `resources` | `vcpus` and `memory`, the size that the guest gets | The server's configuration decides |

```yaml
resources: {vcpus: 4, memory: 8GiB}
workerSelector: {os: macos, architecture: arm64, network: home}
priority: Normal
containers:
  - name: main
    image: ghcr.io/example/tools:1
    command: [make, test]
```

- **The selector describes the worker's computer,** not the system in the guest, which is always Linux. A worker needs each of its labels.
- **The images count too.** At the creation, the server looks up each image once, including the one for the workspace. It records the digest of the image's index and the architectures that it offers. Only an architecture that every image has is possible, and the server adds that need itself. With the reservation, the row gets the digests for the worker's architecture. Later instances keep that architecture, because the disks already have files for it.
- **A workload whose newest disks are only on one worker needs that worker.** The server adds this by itself, and a caller can't. [Stored copies](storage.md#stored-copies) says when another worker can take it, and which one the scheduler prefers.
- **The size is final before the search.** A default can't come from the worker, because the choice of the worker depends on it.

On the command line, the options are `--worker-selector NAME=VALUE` and `--priority`.

### Size of the guest and room on the worker

A virtual machine takes more memory from its computer than its guest sees, for example for the hypervisor and the supervisor. The spec has only the size of the guest, and the server adds the rest, as [KubeVirt does](https://kubevirt.io/user-guide/compute/resources_requests_and_limits/):

- **Memory:** a workload reserves its `memory` and the worker's `workload_overhead`. The worker reports that amount, because it depends on the hypervisor. It needs a measurement. With 28 GiB for workloads and an overhead of 512 MiB, the largest possible guest has 27.5 GiB.
- **Processors:** each virtual CPU reserves one processor of the worker. Builds that share processors slow each other down. Agents often only wait for a model, so this is stricter than necessary, and a measurement can show how much sharing works.
- **Disk space:** nothing reserves it. The worker checks it before the claim.
- **One number instead of two.** Kubernetes and KubeVirt have a request and a limit, so a pod can use more than it reserved. A virtual machine in afakt has a [fixed size](../../../../../../requirements/supervisor/workload-fixed-size.yaml), so what it reserves is also the most that it can use.

## Workers

The server keeps an object for each worker, shaped like a [Kubernetes node](https://kubernetes.io/docs/concepts/architecture/nodes/):

```json
{
  "id": "worker_ID",
  "name": "studio",
  "labels": {"os": "macos", "architecture": "arm64", "hypervisor": "vz", "network": "home"},
  "spec": {"unschedulable": false},
  "status": {
    "capacity": {"cpus": 12, "memory": "64GiB", "workloads": 1},
    "allocatable": {"cpus": 12, "memory": "56GiB", "workloads": 1},
    "workloadOverhead": {"memory": "512MiB"},
    "conditions": [{"type": "Ready", "status": "True"}],
    "version": "0.9.0",
    "reportedAt": "2026-12-28T21:14:10Z"
  }
}
```

| Part | Who sets it | Contents |
| --- | --- | --- |
| `id` | The worker, at its first start | Stays the same through restarts and a change of the name. It's in the worker's own folder, beside the workloads |
| `labels` | The worker sets `os`, `architecture`, and `hypervisor`. A person adds others on the server, and can't change those three | What `workerSelector` compares with |
| `spec` | A person | `unschedulable` stops new workloads on this worker, and leaves the running ones alone |
| `status.capacity` | The worker | What the computer has. `workloads` is the largest number at a time, like `pods` of a node |
| `status.allocatable` | The worker | The capacity less a reserve for the computer's owner. The reserve is in the worker's configuration |
| `status.workloadOverhead` | The worker | What each workload takes besides its guest's memory. The number in the example is a placeholder |
| `status.conditions` | The worker, and the server when reports stop or a claim doesn't come | `Ready` is `True`, `False` with a reason, or `Unknown` after 30 seconds without a report. The server works it out at each read. The time of the last change can come later, when a screen needs it |

On `main`, the names are still `workload_overhead` and `reported_at`, and the condition values are `true`, `false`, and `unknown`.

### Reports

**A worker registers itself with its first report,** which it sends when it can take work. The server answers after 10 seconds at the latest, and the worker then sends the next one. If there's a new instance to stop, the answer comes at once. An idle worker sends one small request every 10 seconds. After a report that fails, it waits 10 seconds before the next one.

The report has the worker's part of the object. It also has an entry for each instance on this worker, from its preparation until the server has confirmed its end.

- **Reports have an order.** Each has a number for the current run of the worker's program, which goes up at every start, and a number within that run. The server ignores a report that's older than the last one it took.
- **A worker only gets work with the server's own version.** With another one, `Ready` is `False` with the reason `VersionMismatch`. After an update of the server, new instances wait until a worker has the update too. Running workloads go on. A [later step](#order-of-work) also accepts the version before. Such a worker then needs at least the first version whose runner claims before it boots. Otherwise, it could boot a workload that has meanwhile gone to another computer.
- **Only the server that holds the lock of the database takes reports.** Otherwise, two servers could disagree about a worker. Behind a connection pooler, a server only gets the lock if it also has the direct address of the database. Without that address, it has no workers. On `main`, it already refuses model requests then.
- **An unknown workload blocks new ones.** If a report has a workload without a current reservation, the answer tells the worker to stop it. The server places nothing on that worker until it's gone. A workload whose end the server has confirmed doesn't count here.
- **Each entry says how far its instance is:** `preparing` with the progress, `starting` after the claim, `running` once the main process has started, or `ending`. Once the main process has started, each later entry and the message with the end also have the time of that. The supervisor keeps it in the workload's folder, so a restarted worker still knows it. The server writes the time into the row with whatever arrives first, and `WaitRunning` waits for that.
- **A newer report replaces the open one.** If something changes on the worker, it doesn't wait for the answer. The older report then gets an empty answer.
- **Each answer lists every instance that the worker has to stop,** until the worker has reported its end. That way, the next answer makes up for a lost one. The server only answers at once if the worker doesn't know of a stop yet. For that, it numbers the claims and stops of each worker in one sequence. An answer has the newest number, and the worker's next report repeats it.

**The report is an HTTP request on `link.sock`.** The computer of a worker already has this socket of the server for model requests, on another computer through SSH. Servers on macOS and Linux open it even without the LLM gateway. When the [worker link](../../../terms/worker-link.md) exists, the same requests go through that, and the worker proves its identity with its certificate. Until then, the server believes the ID in the report, as it believes a workload's ID today.

### Commands for workers

People change their part on the server, so nobody has to sign in to the worker's computer for a label:

```sh
afakt worker list
afakt worker label studio network=home
afakt worker cordon studio
afakt worker uncordon studio
afakt worker remove studio
```

Except for `remove`, these are the words of `kubectl`.

**One workload on a silent worker can end alone.** `afakt workload delete --force NAME` ends its instance as [`Lost`](lifecycle.md#lost) and frees the room. Its output is `OutputLost`, and the workload is `Terminated`. Nothing else about the worker changes. The command only works for a workload that shows as unreachable. After its return, the worker finds that instance in the answer to its first report. It destroys the virtual machine and deletes the disks.

**`remove` is for a computer that doesn't come back.** If the server still has workloads on it, the command only lists them and ends with an error. That includes finished ones, because their disks are there. With `--force`, it goes on: each instance there that hasn't ended becomes [`Lost`](lifecycle.md#lost), and its room is free. [Crashes](instances.md#crashes) says what becomes of the workloads. The server keeps the worker's ID as removed, and the name is free again.

If the computer does come back, the answer to its first report says that somebody has removed it. Its worker then destroys the virtual machines from before, but keeps their disks. After that, it makes itself a new ID and registers as a new worker, without its cordon and the labels that people had given it. A name can't belong to two workers at once. The server refuses a report with a name in use, both from a new worker and from a registered one that wants to change its name.

## A spec that fits nowhere

Before the server accepts a spec, it compares the needs with every registered worker, including the [overhead](#size-of-the-guest-and-room-on-the-worker). Workers that are off, busy, or closed to new workloads count too. If none could ever run it, the server refuses it with `NoWorkerFits` and doesn't create anything. The error says what's missing:

```text
No worker has the label os=macos. The registered workers have os=linux and os=windows.
```

If somebody removes a worker later and a waiting workload then fits nowhere, its instance fails with the same reason.

## The placement states of an instance

Each [instance](instances.md#workload-and-instance) of a workload has a row of its own. Only this row says whether the instance waits, runs, or has ended. Until it has ended, the workload can't get another.

The row has the instance's ID and number, and what it runs with: an unchanged copy of the workload's spec, and whether a launcher uses the workload alone. These values are final. Every wait, stop, and read of an output refers to the ID of the instance, so nobody can mistake a later instance for this one.

![An instance begins as held or waiting, and a hold moves it between the two. The scheduler moves it from waiting to reserved, and a claim from there to claimed. A withdrawal moves it from reserved to withdrawn, and the workload dispatcher from there back to waiting, or to held if there's a hold. From each state, it can end.](./start-states.d2)

| State | Meaning | Takes room |
| --- | --- | --- |
| `held` | A launcher holds it back. The scheduler skips it | No |
| `waiting` | It's on the waiting list | No |
| `reserved` | A worker has room for it, under a number | Yes |
| `withdrawn` | The worker didn't take it, and its runner may still exist | No |
| `claimed` | The worker has taken it. From here on, the virtual machine may exist | Yes, except while the instance is [`Suspended`](instances.md#idle-conversations) |
| `ended` | Nothing of it runs anymore, and the row says how it ended. Final | No |

These are the states of its placement. The instance's [`phase`](instances.md#phases) is `Waiting` in the first four, and `Succeeded`, `Failed`, or `Lost` once it has ended.

One transaction makes each change, and it checks the state before it writes:

| From | To | Who | Only if | Who learns of it |
| --- | --- | --- | --- | --- |
| Nothing | `held` or `waiting` | Server, with the instance's ID and its copy of the spec | The workload has no other instance that hasn't ended. A repeated call finds the row that's there | Workload dispatcher, which starts now |
| `held` | `waiting` | Launcher, with the release of its last [hold](launchers.md#a-hold) | It isn't stopped | Scheduler |
| `waiting` | `held` | Launcher | It isn't stopped | Scheduler |
| `waiting` | `reserved` | Scheduler | It isn't stopped, and the worker still has the room. The reservation's number is one higher than the last of this workload | `AwaitPlacement` |
| `reserved` | `withdrawn` | Server, the worker that can't take it, or a launcher through a hold | The number is the current one | `AwaitClaim`, and the worker through the next answer |
| `withdrawn` | `waiting`, or `held` if it has a hold | Workload dispatcher, once this number has no runner that's still open | It isn't stopped | Scheduler |
| `reserved` | `claimed` | Worker | It isn't stopped. The number is the current one, and it belongs to this worker | `AwaitClaim` |
| `reserved` | `ended` | Server, after the worker has sent a reason that [no worker can get past](#a-worker-that-cant-take-a-workload) | The number is the current one | `AwaitClaim` |
| `claimed` | `ended` | See [the end](#the-end-of-an-instance) | The number is the current one | `AwaitEnd` |
| Any other | `ended` | Server | Somebody stopped it, or no registered worker fits anymore | The activity that waits at that moment |

- **A stop is a mark in the row,** and it never goes away. Every change in the table checks it, so a late activity can't put a stopped instance back on the list. If the instance isn't `claimed` yet, it ends at once, and the dispatcher terminates a runner that already exists. Otherwise, the worker learns of it through the answer to its report, and stops the workload first. An API call, a cancelled workflow, and the lease all use this one way.
- **The age stays.** An instance keeps the time of its creation through a hold, a withdrawal, and a change of its priority.
- **The row outlasts its reservation.** After the end, it still has the worker, the number, and the times.
- **The lease's `ttl` starts with the instance's claim,** so waiting doesn't use it up. A withdrawal comes before a claim and doesn't start it. Each new instance gets [its own lease](instances.md#idle-conversations). A workload with `--local` never waits, and its `ttl` counts from the creation.

For people, the instance's phase is `Waiting` until the claim. Its [condition `Placed`](model.md#status) is `False` with a reason meanwhile, like `PodScheduled` in Kubernetes. They also see since when it waits, and how much is ahead of it. After the reservation, `view` also has the worker, the number, and the time of the last report. The count of what's ahead has only the workloads that would get a worker first that it could use too.

## A pass of the scheduler

The scheduler makes a pass when an instance begins to wait, room becomes free, or a report changes something, and also every five seconds. One pass:

1. **Order.** It takes all instances in `waiting`, by priority, and by age within the same priority.
2. **Filter.** For the first one, a worker fits if it has every label and enough room. It also has to be `Ready`. Workers that are `unschedulable`, or [left out for this instance](#a-worker-that-cant-take-a-workload), don't count.
3. **Rank.** For each worker, it counts the other waiting instances that fit this one and no other worker with room now. It takes the worker with the lowest count, which [keeps the only free Mac](../../../../../../requirements/server/spare-the-only-mac.yaml) for work that needs a Mac. If more than one has the lowest count, the one with the [newest disks](storage.md#stored-copies) gets the instance.
4. **Break a tie.** The next criterion is the room that would remain. For each worker, it computes the free share of the processors and of the memory after this instance, and compares the smaller of the two. If they're still equal, it takes the first name in the alphabet.
5. **Reserve.** It changes the row to `reserved` and goes on with the next instance.

An instance that doesn't fit now stays on the list with the reason. The pass goes on with the next one, so it doesn't hold up others that fit. In theory, small workloads can delay a large one forever this way. If that happens, the scheduler can keep a worker free for the first one on the list.

**Room** is what's `allocatable` on the worker, less the size and the overhead of each instance there that's `reserved` or `claimed`, and not `Suspended`. At first, `workloads` is 1, which means one at a time. Programs of the computer's owner don't reserve anything. Until workers report [free memory and disk space](#order-of-work), only the reserve in `allocatable` accounts for them.

**The same room can't go to two instances, and one instance can't get two workers.** Even a second server on the database doesn't change that. A server [refuses to start beside another one](../../../../../../requirements/server/one-server-per-database.yaml), but behind a connection pooler it can't always tell. For that case, the transaction of step 5 takes a lock in the database, and checks both the row and the room again before it writes.

## From the reservation to the start

1. The workload dispatcher waits in the activity `AwaitPlacement`. It ends with the worker and the number of the reservation. A hold or a stop can be faster than the next step, so it can also end with `withdrawn` or `ended`.
2. On the task queue of that worker, the dispatcher starts the workload runner with this number. A worker polls the queue `workloads/WORKER_ID`, with its ID as its Temporal identity.
3. The worker prepares the instance. It gets what it needs from `GET /v1/starts/{id}/preparation` and `GET /v1/starts/{id}/input` on `link.sock`. It checks the disk space and downloads the images that it doesn't have. Its reports have the instance as `preparing` meanwhile, with the progress.
4. It writes the number into the workload's folder and claims it with `POST /v1/starts/{id}/claim`. Only after the answer does it create the virtual machine. The deadline of the instance comes from the receipt in that answer.
5. Meanwhile, the dispatcher waits in `AwaitClaim`. That ends when the instance is `claimed`, `withdrawn`, or already `ended`.
6. After a claim, the dispatcher waits in `AwaitEnd` for the end of the instance, and returns that to its caller.

**After a withdrawal, the dispatcher first makes sure that the runner has ended.** It terminates it, which Temporal does without the worker. A runner that never started, or that has already ended, is fine too. Only then does it change the row back to `waiting`, or to `held` if a launcher has set a hold. The caller only sees that the workload still waits, because the dispatcher handles the second try by itself.

**After a claim, the runner no longer decides anything about the workload.** That's up to the worker's program, from the boot to the cleanup. The dispatcher starts it with the parent close policy `ABANDON`. If the runner or the dispatcher fails, the workload goes on. The program also sends the end, and the runner only waits for that. Because it works from the folders of its workloads, it doesn't need a runner. To end the workload before that, somebody has to stop it, which the worker learns from the answer to a report.

### Restart of a worker

**The main process starts at most once for each instance.** Before the first command of an instance runs, its supervisor writes a marker with the number into the workload's folder. After the marker come the guest's `container.create`, the time when the main process started, and the exit status, in this order. Without the start time, the main process counts as not started. The instance ends with the reason `NotStarted`, and the workload may run elsewhere. After a restart, the worker goes through the folders of all workloads before it sends a report. It adopts running supervisors right away. Anything slow, such as preparing a workload again, comes after the first report:

| What the worker finds for a number | What it does |
| --- | --- |
| The number, but no answer to the claim | Sends the claim again, and gets the same answer |
| A supervisor that runs | Adopts it, as in [Supervision](supervision.md#adoption) |
| A record of the end that the server hasn't confirmed | Reports that end |
| Only the number and the answer to the claim | Makes sure that the old virtual machine is gone, and prepares the workload again under the same number |
| The number and the marker, without a start time | Reports the end with the reason `NotStarted` |
| A start time, without an exit status | Reports `Lost`, and never starts it again under this number |

If the preparation after a claim fails three times, the instance ends as `Failed` with the last reason. Once the server has confirmed an end, the worker notes that in the folder. Its reports then leave out this instance, even if the workload keeps its files.

If the worker can't read the folders of its workloads, its list may lack an instance, so `Ready` is `False` with the reason `WorkloadFoldersUnread`. The folders of managed workloads are beside those of local ones. Until the worker adopts their supervisors, a managed workload still ends with its worker program.

**A long wait doesn't fill the history in Temporal.** `AwaitPlacement`, `AwaitClaim`, and `AwaitEnd` send heartbeats while they wait in the server, and after a restart they read the current state from the row. Neither the heartbeats nor these retries add to the workflow's history, so a day of waiting has only the start and the end of an activity. A withdrawal does add to it. After 100 of them, the dispatcher starts over with an empty history, at a moment without an open child workflow.

### Who starts each workflow

| Workflow | ID | Started by |
| --- | --- | --- |
| Workload dispatcher | `workload-start/START` | The caller's workflow as a child, the API server, or the [server's check](#failures) |
| Workload runner | `workload-runner/START/NUMBER` | The workload dispatcher as a child |

`START` is the ID of the instance, and `NUMBER` that of the reservation. At most one dispatcher is open for an instance. Its reuse policy, `ALLOW_DUPLICATE_FAILED_ONLY`, permits another one after the last has failed or somebody has terminated it. A runner's ID never comes back.

**A caller depends on the row, and not on its child.** If the server's check was faster, the caller's child can't start, because another dispatcher already has its ID. `StartWorkload` and the operation for a new instance then return the same IDs as always. A hold stays, and the caller goes on to its `Release` like after any other call. Only `Wait` waits for the end. It uses `AwaitEnd` if the child belongs to somebody else, or has failed and got a successor.

### Updates

The dispatchers keep nothing that isn't in the row. When a new version of the server starts, it terminates the open dispatchers and starts new ones, which go on from there. Their code can change without regard to older histories. Runners and workloads aren't affected.

Workflows that start workloads have steps of their own in their history. CI replays recorded histories against each build, so a change that breaks one shows before its release. afakt has [no version checks for older histories](../../../../../../rules/engineering/changes.yaml). Instead, the update ends the open runs of that workflow (proposed), and the release notes tell people about it. Agents and workloads that they started go on.

### A worker that can't take a workload

A preparation in step 3 can fail. Then the worker doesn't claim, and sends the reason to `POST /v1/starts/{id}/refusal`. There are different kinds:

- **It can never work,** for example because the registry says that the image doesn't exist. In one transaction, the server ends the instance as `Failed` with this reason and frees the room. Another worker couldn't boot it either. A repeated message with the reason gets the same answer. [Workload lifecycle](lifecycle.md#states) says what becomes of the workload and its disks. The worker only sends the reason, and the choice between the two kinds is the server's.
- **It doesn't work here now,** because the disk is full, the registry doesn't answer, or an image exists only in the cache of another worker. Then the server withdraws the reservation and leaves this worker out for this instance. Another worker that fits gets it in the next pass.

The server lets the worker back in after a minute. If the same worker fails again for this instance, the time doubles, up to 10 minutes. Without this rule, a worker with a full disk could win every pass, because it has the most room on paper.

A worker that's left out still counts as registered, so the instance doesn't fail with `NoWorkerFits`. If that goes on for every worker with room for more than three minutes, [the alarm for a stuck queue](../../../../../../requirements/server/nothing-starts.yaml) says why, because a person has to do something about it.

## The end of an instance

**One message from the worker reports the end and gives the room back.** Its contents are the number of the reservation, the time when the main process started, how much output the server should have, whether some is missing, and the outcome. That's the exit code, or the reason why there's none. Beside the outcome are the references to [the patch](../workspaces/contents.md#the-patch-in-the-first-part) or [the archive of the files](../workspaces/contents.md#the-archive-of-the-files), which the worker has already sent to the content store. A missing one has its reason there, such as the size or a transfer that broke off. If the time is missing, the main process never started. In one transaction, the server writes this and changes the row to `ended`. Until an answer comes, the worker repeats the message. It also stops at a final refusal: `not-found`, `outcome-not-accepted`, or `end-not-accepted`. A repeated one gets the same answer and doesn't change anything, also if the server has already ended the instance by itself. With separate messages, a crash between them could free the room and forget the result, and nobody would know whether to run the workload again.

**Until the worker has confirmed the cleanup, it keeps the room.** If it knows the outcome but can't confirm the end of the virtual machine, it sends the outcome alone. The row keeps it, and people can already see it. The instance remains `claimed` until the second message.

In these cases, the server frees the room by itself and writes an end:

| Case | End of the instance |
| --- | --- |
| A report no longer has the instance, although the worker has claimed it | `Lost`, unless the outcome came before |
| A person removes the worker with its workloads, or ends one that's unreachable | `Lost`, with the reason `Unconfirmed`. Its virtual machine may still run until the worker comes back, and `view` says so |

For the first case, the server has to know that the report is newer than the claim. The [number that the report repeats](#reports) tells it: the report counts for all claims up to this one. An instance is in the report from its preparation until the server has confirmed its end, whether it has a supervisor or not. A report can overtake the message with the end, but it still has the instance then.

## Failures

| What happens | What afakt does |
| --- | --- |
| The worker stops reporting before the claim | The server withdraws the reservation after 30 seconds, and the workload waits again. If the worker comes back, its claim has an old number, and the server refuses it |
| The worker reports, but the instance isn't among those that it's preparing after two minutes | The same, because the worker may have lost its connection to Temporal. The server also sets its `Ready` to `False` with the reason `NotPolling`. Temporal knows when each worker last asked its queue for work. Once that's later than the withdrawal, `Ready` is `True` again |
| The preparation doesn't get further for two minutes | The server withdraws the reservation, and leaves the worker out for this instance. The next answer tells the worker to stop the preparation |
| The worker stops reporting after the claim | The workload stays there and keeps its room. After a minute, it shows as unreachable, and so does [its launch](../agents/spec/states.md#states) if it runs an agent. The server never starts a second copy. A person can [end the workload or remove the worker](#commands-for-workers) |
| The worker restarts | It first goes through [the folders of its workloads](#restart-of-a-worker), and only then sends a report. Until that report, the server places nothing new on it |
| The message with the end doesn't arrive | The worker repeats it, and the instance stays in its reports until the server answers |
| The server restarts | The instances and the workers are in the database, and Temporal has the workflows. The scheduler makes a pass at the start |
| The server ends between writing the row and starting the workflow, or the workflow fails | Every minute, and when it starts, the server looks for instances without an open workload dispatcher. It starts a new one, which goes on from the row |
| Every worker that fits is off | The workload waits, and shows that as the reason. That isn't an alarm, because nothing could start |
| A worker that fits has room, and still nothing starts | After three minutes, the alarm for a stuck queue says what the queue waits for |

A workload with `--local` doesn't go through the server, so the scheduler doesn't know it. Unlike workloads, machines in a [warm pool](lifecycle.md#warm-pool) don't take room. The worker gives them up when a workload needs their memory.

### Data that has to stay

**This design counts on data that stays after a restart:** the server's database and the history in Temporal, and also the standard input and output of workloads in the object store of NATS JetStream. By default, these are in files on every system. With an external Temporal, NATS, or PostgreSQL, that service keeps the data.

**A server without a folder needs PostgreSQL.** With neither, it doesn't start. That way, a workflow never refers to a row that's gone. Without a folder, a built-in Temporal has its data only in memory. A built-in NATS uses a temporary folder, and the next start makes a new one. A restart then has further effects:

| What was there before the restart | What happens to it |
| --- | --- |
| Waiting and running workloads | They go on. Their rows are in PostgreSQL, and the server starts a new workload dispatcher for each |
| Standard input and output of workloads | They're gone. A workload that waits with standard input can't start anymore, and ends with an error |
| Workflows that started workloads | They're gone, and don't continue |
| Workers | They stay registered, with the labels that people set |

## Order of work

| Step | Contents | Needs |
| --- | --- | --- |
| 1. Workers | The table of workers, their reports on `link.sock`, and the commands of `afakt worker`. The server opens the socket on Linux too, and without the LLM gateway. A worker on Linux reports too, but isn't `Ready` until step 2. The entries for instances, and with them the stops, also come in step 2 | Nothing |
| 2. Split | [New workflows](#the-split) for workloads and agents replace the one of `main` | 1 |
| 3. Placement | The waiting list, the scheduler, and the exclusion of a worker. The field for the worker goes from the request | 1 and 2 |
| 4. More than one workload on a worker | A higher number of `workloads`, and [what that needs](#more-than-one-workload-on-a-worker) | 3 |
| 5. Agents from workflows | [A workflow starts an agent](../agents/execution.md#agents-in-a-workflow) and uses its result | 3, and also the prepared workspace, the patch, [the output](input-output.md#output), and stored results |
| 6. Free memory | Workers also report the memory and disk space that are free, with the conditions `MemoryPressure` and `DiskPressure`. The scheduler compares with that | 3, and a trial of how to measure it on macOS, Linux, and Windows |
| 7. Workers of the version before | The server also gives work to workers that are one release behind, so an update doesn't hold up new starts. It's open how the server knows that release. Either the build of the release sets it, or the server remembers which version it ran before | 2, and a trial of both ways |

**The old path ends with step 2,** and its code goes. There's no migration for open launches of the old kind. Because their workloads have no reservation, each worker learns from an answer to stop them. Anybody with an older Temporal file starts with a new one.

Steps 4 and 5 don't depend on each other. Nor does 7.

**Only step 6 completes an approved requirement.** [`worker-that-fits`](../../../../../../requirements/server/worker-that-fits.yaml) also covers a worker whose memory is full because of other programs. Until then, the scheduler knows only what workloads have reserved, and a full disk shows at the worker's check.

### The split

Step 2 works on macOS and Linux from the start, and comes in this order:

1. **[Everything goes into files.](#data-that-has-to-stay)** The embedded Temporal and the database do that on every system. The embedded NATS already turns on JetStream, for the [stream of external events](../events/delivery.md).
2. **The tables for workloads and instances,** and the store for standard input and output.
3. **The workload dispatcher and the workload runner,** with the claim, and the Temporal worker in the server. A plain workload without an agent proves this part.
4. **A workload keeps running through a restart of its worker.** That needs the marker, the search through the folders, and the adoption with an output that continues. The supervisor enforces `activeDeadline` by itself. On Linux, it gets [a systemd unit of its own](supervision.md).
5. **The tables for [tasks and conversations](../agents/tasks-and-conversations.md) and their launches,** their routes, and the agent dispatcher.

**Until step 3, the caller names the worker,** and `AwaitPlacement` makes the reservation. It tries every five seconds, in the same transaction that the scheduler uses later. Its checks are the same too. For example, a worker that isn't `Ready` or doesn't have the room gets nothing. While an older instance that's ready waits for the same worker, a newer one has to wait too. Otherwise, small workloads could keep passing a large one.

**A workload can start in one commit of a repository.** The spec has the folder and the commit, as the request on `main` has them. The worker gets the commit from the server with the ID of the instance, once it has claimed that instance. [The first part of workspaces](../workspaces/contents.md#the-first-part) also ends such an instance with a patch (proposed).

Step 2 has the start, the hold, the standard input, the stored output, the deadline, the stop, and the waits. Other [operations for launchers](launchers.md#operations) come when somebody needs them. The first of them is `files`, for the [settings of a harness](../agents/spec/steps.md).

### More than one workload on a worker

The number `workloads` is a setting of the worker, and it stays 1 without one. Before somebody raises it on a computer, this has to be true:

- **Somebody has measured the overhead** with the hypervisor of that computer while a build runs. Otherwise, the reservations promise memory that isn't there.
- **The worker's own limit is gone.** On `main`, a named worker takes one task at a time and holds one lock file until its workload ends. Step 2 removes the lock file, because a restarted worker has to connect while its workload still runs. The number of workloads from the settings replaces the rest.
- **The disk check counts every workload.** Today, it asks for 10 GiB of free space each time one starts. It has to add what the running ones may still write.
- **A test shows that workloads don't get in each other's way.** It runs a pair of them on one worker and kills one. Then it restarts the worker, and the other still has to end with its result.

On a computer that somebody also works on, the number can stay at 1 until step 6.

## Tests that have to pass

- **A lint rule** refuses an import of the agents layer in code of the workloads layer, and in the code of `afakt-worker`.
- **The scheduler is a function** from the instances and the workers to new reservations. Tests with random input check that it never reserves more than a worker offers, that every need matches, and that a workload that could start isn't left behind.
- **The placement states of an instance** get a test with random orders, repetitions, and losses of every message in the table. No order may start a main process twice, or lose an outcome that a worker has reported. An instance that has ended may not keep its room.
- **A plain workload on a worker,** for example one that only prints a line, runs and doesn't use code for agents.
- **A busy worker beside a free one:** the next workload starts on the free one.
- **One Mac and one Linux computer:** a workload that needs macOS waits for the Mac. One that runs anywhere goes to the Linux computer meanwhile.
- **The worker with the most memory has a full disk:** the workload starts on the other one.
- **A worker stops between the reservation and the claim:** the workload runs once, on another worker. After its return, the first worker boots nothing.
- **A worker loses only its connection to Temporal** and still reports: after one missed claim, the workload starts on another worker. The first one gets work again once it's connected.
- **A report overtakes the message with the end:** the outcome is still the one that the worker reported, and never `Lost`.
- **A process that ends at once:** the message with the end arrives before any report with `running`, and `WaitRunning` still says that the process ran.
- **A download takes 10 minutes:** the instance keeps its reservation. If the download hangs, another worker gets the instance.
- **A stop at each point** between the reservation and the end: nothing of the workload runs afterwards, even if the worker misses an answer.
- **Somebody terminates a dispatcher:** the caller still gets the result of the same instance.
- **An unreachable workload that a person ends:** after its return, the worker destroys only this virtual machine and deletes its disks. Its ID and labels are still the same.
- **A worker with another version than the server** doesn't get a workload, and gets one after its update.
- **A removed worker comes back** while its virtual machine still runs: the worker destroys the machine but keeps its disks, and registers anew.
- **A second scheduler on the same database:** the same room never goes to two workloads, and no workload goes to two workers.
- **A restart of the worker** at each point between the claim and the end: the main process starts at most once, and its outcome arrives. Its room is free afterwards.
- **A restart of the server** while workloads wait: they start in the same order as without it.

These tests run with [files](#data-that-has-to-stay), not in memory.

## Compared with Kubernetes

| Kubernetes or KubeVirt | afakt |
| --- | --- |
| Node, with labels, `unschedulable`, `capacity`, `allocatable`, and conditions | [Worker](#workers) |
| Pod spec, with `nodeSelector` | Workload spec, with `workerSelector` |
| [Scheduling gate](https://kubernetes.io/docs/concepts/scheduling-eviction/pod-scheduling-readiness/) | [Hold](launchers.md#a-hold), which can also come while the workload waits |
| Filter, rank, and reserve in the [scheduler](https://kubernetes.io/docs/concepts/scheduling-eviction/scheduling-framework/) | [A pass of the scheduler](#a-pass-of-the-scheduler) |
| Another try after a delay for a pod that couldn't start | [Leaving a worker out](#a-worker-that-cant-take-a-workload) for some time |
| Memory of the guest and overhead of the virtual machine (KubeVirt) | [Size of the guest and room on the worker](#size-of-the-guest-and-room-on-the-worker) |

afakt departs from them on purpose here:

- **afakt refuses what no worker could ever run.** In Kubernetes, such a pod waits.
- **afakt never stops a workload to make room,** because that would lose the work in it.
- **afakt doesn't start a second copy because a worker is silent.** The first may still be working. An automatic second copy can come once the server can prove that the first has lost its access.

## Options set aside

| Option | Why not |
| --- | --- |
| A task queue for each capability, which every matching worker polls | Temporal gives a task to whichever worker asks first. It can't compare workers, keep the only Mac free, or refuse what fits nowhere |
| Priorities in a Temporal task queue | They order the tasks of one queue, but this order has to cover all workers |
| The resource-based worker tuning of Temporal | A worker stops asking for work when its own computer is full. That protects a computer, but it doesn't choose one |
| The scheduler as one endless workflow | It would need the whole list and all reports in its history. The database already has them |
| Kubernetes itself | Its nodes run on Linux and Windows, not on macOS, and workers stay [outside a cluster](../../../rfcs/0004-server-on-kubernetes/workers.md) |
| Building the worker link first | It needs certificates and a network port. Placement can start on the connection that exists |
