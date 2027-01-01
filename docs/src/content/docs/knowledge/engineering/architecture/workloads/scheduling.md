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
x-afakt-paths:
  - api/workloads/v1/
  - internal/httpapi/workloads/
  - internal/httpapi/worker/
  - internal/modules/workloads/internal/app/instance_reserve.go
  - internal/modules/workloads/internal/app/instance_claim.go
  - internal/modules/workloads/internal/app/worker_report.go
  - internal/adapter/outbound/store/records/claim.go
  - internal/adapter/outbound/store/records/starts.go
  - internal/adapter/outbound/store/records/worker.go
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

On `main`, workers report to the server, and `afakt worker` can list, label, `cordon`, `uncordon`, and `remove` them. The server doesn't choose a worker yet. You still give one in each launch, and the launch waits for that worker even when another is free. `unschedulable` doesn't stop such a launch. The server keeps rows for instances, their states, and stored content, but no worker takes an instance from it yet. `remove` doesn't look at a worker's workloads, and a worker that returns doesn't destroy its old virtual machines.

## The parts

![After a caller submits the spec, the server records the workload and its instance. From worker reports, the scheduler chooses a worker and records a reservation. A report answer delivers that reservation, which the worker claims before boot. The worker reports the end to the server. Lifecycle tracking reads the database.](./scheduling.d2)

| Part | Where | What it does |
| --- | --- | --- |
| List of workers | Server's database | Keeps an object for each worker, with its labels, size, conditions, and last report |
| Instances | Server's database | Has one row for each [instance](instances.md#workload-and-instance) of a workload. It says what the instance waits for, and later how it ended. The reservation is in it too |
| Scheduler | Server | Orders the waiting instances and reserves room on workers |
| [Worker](../../../terms/afakt-worker.md) | Workload host | Gets reservations in report answers. It prepares and claims them before starting supervisors, then reports each outcome |
| [Workload workflow](../../../terms/workload-workflow.md) | Server's Temporal worker | Follows the workload from creation to deletion. Placement comes from the instance row |

Every workload goes through the server and a worker, including when both run on one computer. The server's own Temporal worker runs every workflow. `afakt-worker` gets its work through [reports](#reports) to the server.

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

- **The selector describes the host,** not the system in the guest, which is always Linux. A worker needs each of its labels.
- **The images count too.** At the creation, the server looks up each image once, including the one for the workspace. It records the digest of the image's index and the architectures that it offers. Only an architecture that every image has is possible, and the server adds that need itself. With the reservation, the row gets the digests for the worker's architecture. Later instances keep that architecture, because the disks already have files for it.
- **A workload whose newest disks are only on one worker needs that worker.** The server adds this by itself, and a caller can't. [Stored copies](storage.md#stored-copies) says when another worker can take it, and which one the scheduler prefers.
- **The size is final before the search.** A default can't come from the worker, because the choice of the worker depends on it.

On the command line, the options are `--worker-selector NAME=VALUE` and `--priority`.

### Size of the guest and room on the worker

A virtual machine takes more memory from its host than its guest sees, for example for the hypervisor and the supervisor. The spec has only the size of the guest, and the server adds the rest, as [KubeVirt does](https://kubevirt.io/user-guide/compute/resources_requests_and_limits/):

- **Memory:** a workload reserves its `memory` and the worker's `workloadOverhead`. The worker reports that amount, because it depends on the hypervisor. It needs a measurement. With 28 GiB for workloads and an overhead of 512 MiB, the largest possible guest has 27.5 GiB.
- **Processors:** each virtual CPU reserves one processor of the worker. Builds that share processors slow each other down. Agents often only wait for a model, so this is stricter than necessary, and a measurement can show how much sharing works.
- **Disk space:** nothing reserves it. Below 10 GiB free, the worker reports that it can take no new workloads. It checks the disk again before the claim.
- **One number instead of two.** Kubernetes and KubeVirt have a request and a limit, so a pod can use more than it reserved. A virtual machine in afakt has a [fixed size](../../../../../../requirements/supervisor/workload-fixed-size.yaml), so what it reserves is also the most that it can use.

## Workers

The server keeps an object for each worker, shaped like a [Kubernetes node](https://kubernetes.io/docs/concepts/architecture/nodes/):

```json
{
  "id": "worker_ID",
  "name": "worker-example",
  "labels": {"os": "macos", "architecture": "arm64", "hypervisor": "vz", "network": "home"},
  "spec": {"unschedulable": false},
  "status": {
    "capacity": {"cpus": 12, "memory": "64GiB", "workloads": 1},
    "allocatable": {"cpus": 12, "memory": "56GiB", "workloads": 1},
    "workloadOverhead": {"memory": "512MiB"},
    "conditions": [{"type": "Ready", "status": "True"}],
    "version": "0.9.0",
    "reportedAt": "2030-01-01T00:00:00Z"
  }
}
```

| Part | Who sets it | Contents |
| --- | --- | --- |
| `id` | The server, at the [join](../../../rfcs/0023-spiffe-identities/joining.md). Today's `afakt worker` makes its own at its first start | Stays the same through restarts, a change of the name, and a leave and another join with the same lasting key. It's in the worker's own folder, beside the workloads |
| `labels` | The worker sets `os`, `architecture`, and `hypervisor`. A person adds others on the server, and can't change those three | What `workerSelector` compares with |
| `spec` | A person | `unschedulable` stops new workloads on this worker, and leaves the running ones alone |
| `status.capacity` | The worker | What the host has. `workloads` is the largest number at a time, like `pods` of a node |
| `status.allocatable` | The worker | The capacity less a reserve for the computer's owner. The reserve is in the worker's configuration |
| `status.workloadOverhead` | The worker | What each workload takes besides its guest's memory. The number in the example is a placeholder |
| `status.conditions` | The worker, and the server when reports stop | `Ready` is `True`, `False` with a reason, or `Unknown` after 30 seconds without a report. The server works it out at each read. The time of the last change can come later, when a screen needs it |

On `main`, the condition values are still `true`, `false`, and `unknown`.

### Reports

**A join creates the worker, and a report only updates it.** The server makes the worker's ID at the join, and takes it from the certificate at every request after that, so no message has it. Today's `afakt worker` still registers with its first report, and names itself in each one. Each report includes the worker's part of the object and an entry for each instance from preparation until the server confirms its end. Within 10 seconds the server answers, and the worker sends another report. After a failed request, it waits 10 seconds to retry.

- **Reports have an order.** Each has a number for the current run of the worker's program, which goes up at every start, and a number within that run. The server ignores a report that's older than the last one it took. A report or a claim of a lower run than the newest gets `RunSuperseded`, so that of two programs of one worker, only the newer gets work.
- **A worker only gets work with the server's own version.** With another one, `Ready` is `False` with the reason `VersionMismatch`. After an update of the server, new instances wait until a worker has the update too. Running workloads go on.
- **Only the server that holds the lock of the database takes reports.** Behind a connection pooler, a server only gets the lock if it also has the direct address of the database. Without that address, it has no workers. On `main`, it already refuses model requests then.
- **Each entry says how far its instance is.** It reports `preparing` with progress, `starting` after the claim, `running` once the main process has started, or `ending`. Once the main process has started, each later entry and the end message carry its start time. The supervisor keeps it on disk. The server writes it to the row with whichever message arrives first, and `WaitRunning` waits for that.
- **A newer report replaces the open one.** The worker can send a new report as soon as its state changes. It discards the answer to the superseded report.

Each current report gets two full lists:

| List | Contents |
| --- | --- |
| `reservations` | The worker's unclaimed reservations |
| `stops` | Instances and reservation numbers to stop. An entry leaves `stops` once a complete report that covers the `control` number of that stop no longer lists the instance with that number, or once the worker has reported its end |

Claimed instances appear only in `stops` and only when they must stop. The worker stops only what that list specifies.

**The worker's `control` number covers claims and both lists.** On a list change or a claim, the server advances the number and sends the answer at once. Reports with an older number get the current answer without waiting.

After a restart, the first answer includes both lists in full. Later reports repeat the latest number the worker saw. Replies older than that number are stale.

**An unknown instance blocks new work.** A report entry without an open claim or current reservation for its number goes on `stops`. Until the worker clears it, the scheduler gives that worker nothing new.

Completeness also matters. When a complete report covers a claim but leaves out that instance, the server can [record its loss](#the-end-of-an-instance).

**The report is an HTTP request on the [worker-server connection](../../../terms/worker-server-connection.md),** which uses mutual Transport Layer Security (TLS). The worker proves its identity with its certificate. After a renewal of its certificate, the worker cuts off a report that's still open and sends it again with the new one. Today's `afakt worker` sends its reports on `link.sock`, the server's socket for model requests, through SSH if the server runs elsewhere. There, the server believes the ID in the report, as it believes a workload's ID today.

### Commands for workers

People change their part on the server, so nobody has to sign in to the host for a label:

```sh
afakt worker list
afakt worker label worker-example network=home
afakt worker cordon worker-example
afakt worker uncordon worker-example
afakt worker remove worker-example
```

Except for `remove`, these are the words of `kubectl`.

**One workload on a silent worker can end alone.** `afakt workload delete --force NAME` ends its instance as [`Lost`](lifecycle.md#lost) and frees the room. Its output is `OutputLost`, and the workload is `Terminated`. Nothing else about the worker changes. The command only works for a workload that shows as unreachable. After its return, the worker finds that instance in the answer to its first report. It destroys the virtual machine and deletes the disks.

**`remove` is for a host that doesn't come back.** If the server still has workloads on it, the command only lists them and ends with an error. That includes finished ones, because their disks are there. With `--force`, it goes on: each instance there that hasn't ended becomes [`Lost`](lifecycle.md#lost), and its room is free. [Crashes](instances.md#crashes) says what becomes of the workloads. The server keeps the worker's ID as removed, and the name is free again.

If the host comes back, the server refuses each of its requests with `WorkerRemoved`. The worker then destroys its virtual machines and keeps their disks. It forgets its server but keeps its lasting key. Then it waits for `afakt worker join`. With a new token, it [joins again](../../../rfcs/0023-spiffe-identities/joining.md#after-a-join) under a new ID, without its cordon and the labels that people had given it. A name can't belong to two workers at once. For that reason, the server refuses a join with a name in use.

Today's `afakt worker` instead learns of the removal from the answer to its report. It makes itself a new ID and registers again.

## A spec that fits nowhere

Before the server accepts a spec, it compares the needs with every registered worker, including the [overhead](#size-of-the-guest-and-room-on-the-worker). Workers that are off, busy, or closed to new workloads count too. If none could ever run it, the server refuses it with `NoWorkerFits` and doesn't create anything. The error says what's missing:

```text
No worker has the label os=macos. The registered workers have os=linux and os=windows.
```

If somebody removes a worker later and a waiting workload then fits nowhere, its instance fails with the same reason.

## The placement states of an instance

Each [instance](instances.md#workload-and-instance) has one row. A transaction checks that row before changing placement and checks the workload's other instances before creating a new one. Workflows read the same row.

Along with the instance's ID and number, the row keeps a fixed copy of the spec and whether a launcher uses the workload alone. Launchers use the instance ID to wait, stop, or read output for that instance.

![An instance moves from held or waiting through reservation to claim before boot. After a refusal or missed claim, the scheduler can reserve the withdrawn instance again. Every state can end.](./start-states.d2)

| State | Meaning | Takes room |
| --- | --- | --- |
| `held` | A launcher holds it back. The scheduler skips it | No |
| `waiting` | It's on the waiting list | No |
| `reserved` | A worker has room for it, under a number | Yes |
| `withdrawn` | The worker gave back the reservation or missed its claim. The instance is eligible on the next pass. Any retry time belongs to a worker left out for this instance, not to the instance itself | No |
| `claimed` | The claim permits the worker to boot its virtual machine | Yes, except while the instance is [`Suspended`](instances.md#idle-conversations) |
| `ended` | Nothing of it runs anymore, and the row says how it ended. Final | No |

For the first four placement states, the instance's [`phase`](instances.md#phases) is `Waiting`. Once the instance ends, its phase is `Succeeded`, `Failed`, or `Lost`.

One transaction makes each change and checks the state before it writes:

| From | To | Who | Only if |
| --- | --- | --- | --- |
| No instance | `held` or `waiting` | Server, with the instance's ID and its copy of the spec | The workload has no other instance that hasn't ended. A repeated call finds the row that's there |
| `held` | `waiting` | Launcher, with the release of its last [hold](launchers.md#a-hold) | It isn't stopped |
| `waiting`, `reserved`, or `withdrawn` | `held` | Launcher | It isn't stopped. If reserved, the transaction revokes the reservation and adds its number to the worker's stops |
| `waiting` or `withdrawn` | `reserved` | Scheduler | It isn't stopped, the worker isn't left out for this instance, and the worker still has room. The reservation's number is one higher than the last of this workload |
| `reserved` | `withdrawn` | Server after refusal or timeout | For the current number, the server adds the old number to the worker's stops. After a refusal or two minutes without progress, it also leaves that worker out for this instance until its retry time. After silence, it doesn't leave a worker out, because a silent worker isn't `Ready` |
| `reserved` | `claimed` | Server, on the worker's claim | It isn't stopped. The number is current and belongs to this worker |
| `reserved` | `ended` | Server, after the worker sends a reason that [no worker can get past](#a-worker-that-cant-take-a-workload) | The number is current |
| `claimed` | `ended` | See [the end](#the-end-of-an-instance) | The number is current |
| Any other open state | `ended` | Server | Somebody stopped it, or no registered worker fits anymore |

- **A stop is a mark in the row,** and it never goes away. Every change checks it. Before the claim, the instance ends at once and any reservation goes on `stops`. After the claim, the worker learns of the stop from its report answer and stops the workload before reporting its end. An API call, a cancelled workflow, and the lease all use this mark.
- **Creation time sets age.** Holds and withdrawals leave the original time in the row. A priority change uses the same time.
- **Ended instances keep their placement history.** The row still lists the worker, the number, and the times.
- **The lease's `ttl` starts with the instance's claim.** Each new instance gets [its own lease](instances.md#idle-conversations).

For people, the instance's phase is `Waiting` until the claim. Its [condition `Placed`](model.md#status) is `False` with a reason meanwhile, like `PodScheduled` in Kubernetes. They also see since when it waits, and how much is ahead of it. After the reservation, `view` also has the worker, the number, and the time of the last report. The count of what's ahead has only the workloads that would get a worker first that it could use too.

## A pass of the scheduler

The scheduler makes a pass when an instance begins to wait, room becomes free, or a report changes something, and also every five seconds. One pass:

1. **Order.** It takes instances in `waiting` and `withdrawn`. It orders them by priority, then by age within the same priority.
2. **Filter.** For the first one, a worker fits if it has every label and enough room. It also has to be `Ready`. Workers that are `unschedulable`, or [left out for this instance](#a-worker-that-cant-take-a-workload), don't count.
3. **Rank.** For each worker, it counts the other waiting instances that fit this one and no other worker with room now. It takes the worker with the lowest count, which [keeps the only free Mac](../../../../../../requirements/server/spare-the-only-mac.yaml) for work that needs a Mac. If more than one has the lowest count, the one with the [newest disks](storage.md#stored-copies) gets the instance.
4. **Break a tie.** The next criterion is the room that would remain. For each worker, it computes the free share of the processors and of the memory after this instance, and compares the smaller of the two. If they're still equal, it takes the first name in the alphabet.
5. **Reserve.** It changes the row to `reserved` and goes on with the next instance.

An instance that doesn't fit now stays on the list with the reason. The pass goes on with the next one, so it doesn't hold up others that fit. In theory, small workloads can delay a large one forever this way. If that happens, the scheduler can keep a worker free for the first one on the list.

**Room** is what's `allocatable` on the worker, less the size and the overhead of each instance there that's `reserved` or `claimed`, and not `Suspended`. At first, `workloads` is 1, which means one at a time. Programs of the computer's owner don't reserve anything. Until workers report [free memory and disk space](#order-of-work), only the reserve in `allocatable` accounts for them.

**The same room can't go to two instances, and one instance can't get two workers.** Even a second server on the database doesn't change that. A server [refuses to start beside another one](../../../../../../requirements/server/one-server-per-database.yaml), but behind a connection pooler it can't always tell. For that case, the transaction of step 5 takes a lock in the database, and checks both the row and the room again before it writes.

## From the reservation to the start

1. The report answer gives the worker the reservation number.
2. To prepare, the worker gets the workload ID as `workloadID` from `GET /v1/workload-instances/{id}/preparation` on the worker API. Today's `afakt worker` calls `GET /v1/starts/{id}/preparation` on `link.sock`. While checking disk space and downloading missing images, the worker reports progress with the phase `preparing`. Each preparation step gets three tries. After the last failure, the worker [refuses the reservation](#a-worker-that-cant-take-a-workload) with the reason.
3. Before sending the claim, the worker writes its intent to disk, including the instance ID and reservation number. It includes that number in `POST /v1/workload-instances/{id}/claim` and retries every 10 seconds until the server answers. On retry the server returns its original receipt.
4. Before starting the supervisor, the worker stores the receipt with the deadline and container `command`. If the spec uses an LLM profile, the receipt also includes `llmProfile`. After claiming, the worker fetches any standard input from `GET /v1/workload-instances/{id}/input` and checks its size and digest. It boots only with the whole input, and keeps it until the virtual machine is gone. An input that's gone or damaged ends the instance with `InputUnavailable`. It gives the supervisor the claim, with the worker's ID and run.
5. The supervisor boots the virtual machine. To get the values of the workload's [`credentials`](../../../rfcs/0009-credential-brokering/rules.md), it sends the instance ID and the claim to `/v1/workload-instances/{id}/credentials` on `link.sock`. On `main`, that route is `/v1/starts/{id}/credentials`. It passes each value to the [workload proxy](supervision.md) without keeping a copy, and none goes to the worker. Containers start only after the proxy has every value, and the start fails if the values don't arrive. After that, the command runs as PID 1 of its container. A [later step](../../../rfcs/0023-spiffe-identities/changes-and-plan.md#steps) replaces the claim in this request with a token of the workload.

**A worker that restarts before the boot keeps its reservation.** It gets the input again if it needs it, and the supervisor sends the worker's new run. The server gives the credentials to that run, and refuses an earlier one and a stopped instance.

**Recovery of an input.** A worker that can't fetch, store, or delete its copy logs `input not fetched` or `input not deleted`, and tries again. Make room on its disk or restore its connection. After `InputUnavailable`, or an instance that's `Lost` because its guest didn't take the whole input, create the workload again.

A reservation starts the two-minute timer. Reported progress resets it. After a withdrawal, claims with the old number fail. The instance is eligible on the next pass of the scheduler. A worker left out for it waits until its retry time.

Each instance keeps the hypervisor it starts with. A later instance may use another hypervisor with the same CPU architecture.

### Restart of a worker

**The main process starts at most once for each instance.** After the guest's `container.create` and before `container.start`, the supervisor writes a marker with the reservation number into the workload's folder. Then it records the start time and, when the command ends, its exit status. If the marker is present but the start time is missing, the process may already have run. After a restart, the worker goes through the folders of all workloads before it sends a report. It adopts running supervisors right away. Anything slow, such as preparing a workload again, comes after the first report:

| What the worker finds for a number | What it does |
| --- | --- |
| The number, but no answer to the claim | Sends the claim again, and gets the same answer |
| A supervisor that runs | Adopts it, as in [Supervision](supervision.md#adoption) |
| A record of the end that the server hasn't confirmed | Reports that end |
| Only the number and the answer to the claim | Makes sure that the old virtual machine is gone, and prepares the workload again under the same number |
| The number and the marker, without a start time | Reports `NotStarted` if it can prove the command never ran. Otherwise, reports `Lost` |
| A start time, without an exit status | Reports `Lost`, and never starts it again under this number |

Proof that the command never ran is a record on the disk that the guest refused to start it or that the supervisor hadn't sent the request yet, and an ended virtual machine isn't proof. After `NotStarted`, the workload may run elsewhere as a new instance, by the same rule as for other instances that failed to start.

If the preparation after a claim fails three times, the instance ends as `Failed` with the last reason. Once the server has confirmed an end, the worker notes that in the folder. Its reports then leave out this instance, even if the workload keeps its files.

If the worker can't read the folders of its workloads, it marks its report incomplete and sets `Ready` to `False` with the reason `WorkloadFoldersUnread`. The server waits for a complete report before treating a missing claim as lost.

### Updates

The server replaces open [Workload workflows](workflows/workload/index.md) with new ones on update. They resume from the database. Supervisors keep running across the update and the worker can still report outcomes.

Workflows that start workloads have steps of their own in their history. CI replays recorded histories against each build, so a change that breaks one shows before its release. afakt has [no version checks for older histories](../../../../../../rules/engineering/changes.yaml). The proposed update ends the open runs of affected calling workflows and describes that effect in the release notes. Agents and workloads that they started go on.

### A worker that can't take a workload

A preparation step can fail three times. The worker then sends the refusal reason to `POST /v1/starts/{id}/refusal` (on `main`). There are different kinds:

- **It can never work,** for example because the registry says that the image doesn't exist. In one transaction, the server ends the instance as `Failed` with this reason and frees the room. Another worker couldn't boot it either. A repeated message with the reason gets the same answer. [Workload lifecycle](lifecycle.md#states) says what becomes of the workload and its disks. The worker only sends the reason, and the choice between the two kinds is the server's.
- **It doesn't work here now,** because the disk is full, the registry doesn't answer, or an image exists only in the cache of another worker. Then the server withdraws the reservation and leaves this worker out for this instance. The row is eligible for another reservation on the next pass. A worker that fits can take it then.

The server lets the worker back in after a minute. If the same worker fails again for this instance, the time doubles, up to 10 minutes. Without this rule, a worker with a full disk could win every pass, because it has the most room on paper.

A worker that's left out still counts as registered, so the instance doesn't fail with `NoWorkerFits`. If that goes on for every worker with room for more than three minutes, [the alarm for a stuck queue](../../../../../../requirements/server/nothing-starts.yaml) says why, because a person has to do something about it.

## The end of an instance

**One message from the worker reports the end and gives the room back.** Its contents are the number of the reservation, the time when the main process started, how much output the server should have, whether some is missing, and the outcome. That's the exit code, or the reason why there's none. Beside the outcome are the references to [the patch](../workspaces/contents.md#the-patch-in-the-first-part) or [the archive of the files](../workspaces/contents.md#the-archive-of-the-files), which the worker has already sent to the content store. A missing one has its reason there, such as the size or a transfer that broke off. A missing start time and a marker mean the main process may have started. The worker reports the outcome from the evidence it has on disk. In one transaction, the server writes this and changes the row to `ended`. Until an answer comes, the worker repeats the message. It also stops at a final refusal: `not-found`, `outcome-not-accepted`, or `end-not-accepted`. A repeated one gets the same answer and doesn't change anything, also if the server has already ended the instance by itself. With separate messages, a crash between them could free the room and forget the result, and nobody would know whether to run the workload again.

**Until the worker has confirmed the cleanup, it keeps the room.** If it knows the outcome but can't confirm the end of the virtual machine, it sends the outcome alone. The row keeps it, and people can already see it. The instance remains `claimed` until the second message.

In these cases, the server frees the room by itself and writes an end:

| Case | End of the instance |
| --- | --- |
| A complete report that covers the claim no longer has the instance | `Lost`, unless the outcome came before |
| A person removes the worker with its workloads, or ends one that's unreachable | `Lost`, with the reason `Unconfirmed`. Its virtual machine may still run until the worker comes back, and `view` says so |

For the first case, the report's [`control` number](#reports) tells the server which claims the report covers. An intent recorded before a claim keeps the instance in the report even if the worker misses the answer to the claim. An instance is in the report from its preparation until the server has confirmed its end, whether it has a supervisor or not. A report can overtake the message with the end, but it still has the instance then.

## Failures

| What happens | What afakt does |
| --- | --- |
| The worker stops reporting before the claim | After 30 seconds the server withdraws the reservation. It doesn't leave a worker out because a silent worker isn't `Ready`. The instance is eligible on the next pass. After a server restart, the 30 seconds count from the start of the server. If the worker comes back, its claim has an old number, and the server refuses it |
| Two minutes pass with no progress since the reservation or the last progress report | The server withdraws the reservation and leaves that worker out for this instance. After a server restart, the two minutes count from the start of the server. Its next report answer tells it to stop the preparation |
| The worker stops reporting after the claim | The workload stays there and keeps its room. After a minute, it shows as unreachable, and so does [its launch](../agents/spec/states.md#states) if it runs an agent. The server never starts a second copy. A person can [end the workload or remove the worker](#commands-for-workers) |
| The worker restarts | It first goes through [the folders of its workloads](#restart-of-a-worker), and only then sends a report. Until that report, the server places nothing new on it |
| The message with the end doesn't arrive | The worker repeats it, and the instance stays in its reports until the server answers |
| The server restarts | The instances and the workers are in the database, and Temporal has the workflows. The scheduler makes a pass at the start |
| Temporal is unavailable | Reports, placement, claims, and workload execution continue. The supervisor enforces the instance deadline. The server [restores lifecycle tracking](workflows/workload/faults.md#recovery) once Temporal returns |
| Every worker that fits is off | The workload waits, and shows that as the reason. That isn't an alarm, because nothing could start |
| A worker that fits has room, and still nothing starts | After three minutes, the alarm for a stuck queue says what the queue waits for |

Machines in a [warm pool](lifecycle.md#warm-pool) don't reserve room. The worker gives them up when a workload needs their memory.

### Data that has to stay

**This design counts on data that stays after a restart:** the server's database and the history in Temporal, and also the standard input and output of workloads in the object store of NATS JetStream. By default, these are in files on every system. With an external Temporal, NATS, or PostgreSQL, that service keeps the data.

**A server without a folder needs PostgreSQL.** With neither, it doesn't start. That way, a workflow never refers to a row that's gone. Without a folder, a built-in Temporal has its data only in memory. A built-in NATS uses a temporary folder, and the next start makes a new one. A restart then has further effects:

| What was there before the restart | What happens to it |
| --- | --- |
| Waiting and running workloads | They go on. Their rows are in PostgreSQL, and the server restores the Workload workflows from those rows |
| Standard input and output of workloads | They're gone. A workload that waits with standard input can't start anymore, and ends with an error |
| Workflows that started workloads | They're gone, and don't continue |
| Workers | They stay registered, with the labels that people set |

## Order of work

| Step | Contents | Needs |
| --- | --- | --- |
| 1. Workers | The table of workers, their reports on `link.sock`, and the commands of `afakt worker`. The server opens the socket on Linux too, and without the LLM gateway. A worker on Linux reports too, but isn't `Ready` until step 2. The entries for instances, and with them the stops, also come in step 2 | Nothing |
| 2. Split | [Workers claim and run workloads](#the-split). The agent dispatcher runs on the server | 1 |
| 3. Placement | The waiting list, the scheduler, and the exclusion of a worker. The field for the worker goes from the request | 1 and 2 |
| 4. More than one workload on a worker | A higher number of `workloads`, and [what that needs](#more-than-one-workload-on-a-worker) | 3 |
| 5. Agents from workflows | [A workflow starts an agent](../agents/execution.md#agents-in-a-workflow) and uses its result | 3, and also the prepared workspace, the patch, [the output](input-output.md#output), and stored results |
| 6. Free memory | Workers also report the memory and disk space that are free, with the conditions `MemoryPressure` and `DiskPressure`. The scheduler compares with that | 3, and a trial of how to measure it on macOS, Linux, and Windows |
| 7. Workload workflow | [Lifecycle tracking](workflows/workload/index.md) in the server's Temporal worker | 2 |

**Step 2 replaces the launch path on `main`.** Before updating, finish open launches. Start again with a fresh Temporal file.

**Before the Workload workflow arrives in step 7,** the caller requests the stop and the worker cleans up. The supervisor enforces the instance's deadline from step 2.

Steps 4, 5, and 7 can proceed independently.

**Only step 6 completes an approved requirement.** [`worker-that-fits`](../../../../../../requirements/server/worker-that-fits.yaml) also covers a worker whose memory is full because of other programs. Until then, the scheduler knows only what workloads have reserved, and a worker below the disk floor reports that it can take no new work.

### The split

Step 2 works on macOS and Linux from the start, and comes in this order:

1. **[Everything goes into files.](#data-that-has-to-stay)** The embedded Temporal and the database do that on every system. The embedded NATS already turns on JetStream, for the [stream of external events](../events/delivery.md).
2. **The tables for workloads and instances,** and the store for standard input and output.
3. **Claims before boot.** The worker gets reservations in report answers. It starts the supervisor after the claim and reports the outcome. A plain workload proves this part. The server starts its own Temporal worker for server workflows.
4. **A workload keeps running through a restart of its worker.** That needs the marker, the search through the folders, and the adoption with an output that continues. The supervisor enforces `activeDeadline` by itself. On Linux, it gets [a systemd unit of its own](supervision.md).
5. **The tables for [tasks and conversations](../agents/tasks-and-conversations.md) and their launches,** their routes, and the agent dispatcher.

**Until placement arrives, the caller names the worker,** and the server reserves room for the oldest eligible request for that worker. It tries every five seconds, in the same transaction that the scheduler uses later. Its checks are the same too. For example, a worker that isn't `Ready` or doesn't have the room gets nothing. While an older instance that's ready waits for the same worker, a newer one has to wait too. Otherwise, small workloads could keep passing a large one.

**A workload can start in one commit of a repository.** The spec has the folder and the commit, as the request on `main` has them. The worker gets the commit from the server with the ID of the instance, once it has claimed that instance. [The first part of workspaces](../workspaces/contents.md#the-first-part) also ends such an instance with a patch (proposed).

Of the [operations for launchers](launchers.md#operations), step 2 has those that create the first instance, hold it, give it standard input, store its output, limit its time, stop it, and wait for it. The others come when somebody needs them. The first of them is `files`, for the [settings of a harness](../agents/spec/steps.md).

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
- **Temporal becomes unavailable.** A reserved workload can still claim and boot, and a running workload can still report its end.
- **The claim answer never arrives.** The report still lists the intent. The worker gets the same receipt on retry.
- **A worker restarts with an open reservation and a pending stop.** Its first answer contains both lists. It stops only the instance and number in `stops`.
- **An incomplete report omits a claimed instance.** The server keeps the claim. If a later complete report covers the claim and still omits it, the server records the loss.
- **A report overtakes the message with the end:** the outcome is still the one that the worker reported, and never `Lost`.
- **A process that ends at once:** the message with the end arrives before any report with `running`, and `WaitRunning` still says that the process ran.
- **A download takes 10 minutes:** the instance keeps its reservation. If the download hangs, another worker gets the instance.
- **A stop at each point** between the reservation and the end: nothing of the workload runs afterwards, even if the worker misses an answer.
- **The Workload workflow fails.** Its replacement follows the same workload, and the caller still gets the result of the same instance.
- **An unreachable workload that a person ends:** after its return, the worker destroys only this virtual machine and deletes its disks. Its ID and labels are still the same.
- **A worker with another version than the server** doesn't get a workload, and gets one after its update.
- **A removed worker comes back** while its virtual machine still runs: the worker destroys the machine but keeps its disks, and needs a new token to join again.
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
| Kubelet watch | [Open report](#reports) with complete reservation and stop lists |
| Binding | Reservation of an instance on one worker |
| No counterpart | Claim of the reservation before boot |
| Another try after a delay for a pod that couldn't start | [Leaving a worker out](#a-worker-that-cant-take-a-workload) for some time |
| Memory of the guest and overhead of the virtual machine (KubeVirt) | [Size of the guest and room on the worker](#size-of-the-guest-and-room-on-the-worker) |

afakt departs from them on purpose here:

- **afakt refuses what no worker could ever run.** In Kubernetes, such a pod waits.
- **afakt never stops a workload to make room,** because that would lose the work in it.
- **afakt doesn't start a second copy because a worker is silent.** The first may still be working. An automatic second copy can come once the server can prove that the first has lost its access.

## Options set aside

| Option | Why not |
| --- | --- |
| A Temporal task queue for each worker | The database and the queue would both record work assigned to the worker. The server would have to end the runner before a new try |
| A task queue for each capability, which every matching worker polls | Temporal gives a task to whichever worker asks first. It can't compare workers, keep the only Mac free, or refuse what fits nowhere |
| Priorities in a Temporal task queue | They order the tasks of one queue, but this order has to cover all workers |
| The resource-based worker tuning of Temporal | A worker stops asking for work when its own host is full. That protects a host, but it doesn't choose one |
| The scheduler as one endless workflow | It would need the whole list and all reports in its history. The database already has them |
| Kubernetes itself | Its nodes run on Linux and Windows, not on macOS, and workers stay [outside a cluster](../../../rfcs/0004-server-on-kubernetes/workers.md) |
| Encrypting the worker-server connection first | It needs certificates and a network port. Placement can start on the socket that exists |
