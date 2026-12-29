---
type: RFC Page
title: From a request to a worker
description: What a request says, what a worker reports, how the scheduler picks, and what happens when a worker or the server fails.
x-afakt-id: 01mazgtpnyfz3vkz5cwe9zwy0y
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-28T23:47:33Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-28T23:47:33Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, agents, server]
sidebar: {label: How it works, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# From a request to a worker

## Needs of a workload

The needs are part of the [workload spec](../../engineering/architecture/workloads/model.md#the-specification), which already has the structure and the names of a Kubernetes pod. This proposal adds two fields to it and makes one more precise:

| Field | Meaning | Without it |
| --- | --- | --- |
| `worker_selector` (new) | Labels that the worker must have, like `nodeSelector` of a pod | Any worker fits |
| `priority` (new) | `low`, `normal`, or `urgent`. It can change until the workload has a worker | `normal` |
| `resources` | `vcpus` and `memory`, the size that the guest gets | The template decides, and then the server's configuration |

```yaml
type: job
resources: {vcpus: 4, memory: 8GiB}
worker_selector: {os: macos, architecture: arm64, network: home}
priority: normal
containers:
  - name: main
    image: ghcr.io/example/tools:1
    command: [make, test]
```

- **The selector describes the worker's computer,** not the system in the guest, which is always Linux. A worker needs each of its labels. Preferences come later.
- **Selectors add up.** For other fields, the caller's value replaces the one from a template. But a selector is a condition. The server combines both, and if they have different values for the same label, the server refuses the request.
- **The image counts too.** If it exists for one architecture only, the server adds that label to the selector. The field `resources.arch` goes, because it would say the same in a second place.
- **A workspace that already has disks on a worker needs that worker.** The server adds this by itself, and a caller can't.
- **The server fills in the size before it looks for a worker.** Until now, the default came from the worker, but the choice depends on the size.

On the command line, the new options are `--worker-selector NAME=VALUE` and `--priority`.

### Size of the guest and room on the worker

A virtual machine takes more memory from its computer than its guest sees, for example for the hypervisor and the supervisor. The spec has only the size of the guest, and the server adds the rest, as [KubeVirt does](https://kubevirt.io/user-guide/compute/resources_requests_and_limits/):

- **Memory:** a workload reserves its `memory` and the worker's `workload_overhead`. The worker reports that amount, because it depends on the hypervisor. It needs a measurement.
- **Processors:** each virtual CPU reserves one processor of the worker. A build uses all that it gets, so two builds that share processors slow each other down. Agents often only wait for a model, so this is stricter than necessary. A measurement can show how much sharing works.
- **Disk space:** nothing reserves it. The worker checks it before the claim, and from [step 5](steps.md#steps) on, the scheduler looks at the free space too.
- **One number instead of two.** Kubernetes and KubeVirt have a request and a limit, so a pod can use more than it reserved. A virtual machine in afakt has a [fixed size](../../../../../requirements/supervisor/workload-fixed-size.yaml), so what it reserves is also the most that it can use.

## A worker is like a Kubernetes node

The server keeps an object for each worker, shaped like a [Kubernetes node](https://kubernetes.io/docs/concepts/architecture/nodes/). The scheduler reads only these objects, the list, and the reservations.

```json
{
  "name": "studio",
  "labels": {"os": "macos", "architecture": "arm64", "hypervisor": "vz", "network": "home"},
  "spec": {"unschedulable": false},
  "status": {
    "capacity": {"cpus": 12, "memory": "64GiB", "workloads": 1},
    "allocatable": {"cpus": 12, "memory": "56GiB", "workloads": 1},
    "workload_overhead": {"memory": "512MiB"},
    "conditions": [{"type": "Ready", "status": "true", "since": "2026-12-28T20:00:00Z"}],
    "version": "0.9.0",
    "reported_at": "2026-12-28T21:14:10Z"
  }
}
```

| Part | Who sets it | Contents |
| --- | --- | --- |
| `labels` | The worker sets `os`, `architecture`, and `hypervisor`. A person adds others on the server, and can't change those three | What `worker_selector` compares with |
| `spec` | A person | `unschedulable` stops new workloads on this worker, and leaves the running ones alone |
| `status.capacity` | The worker | What the computer has. `workloads` is the largest number at a time, like `pods` of a node |
| `status.allocatable` | The worker | The capacity less a reserve for the computer's owner. The reserve is in the worker's configuration |
| `status.workload_overhead` | The worker | What each workload takes besides its guest's memory. The number in the example is a placeholder |
| `status.conditions` | The worker, and the server when reports stop or a claim doesn't come | `Ready` is `true`, `false` with a reason, or `unknown` after 30 seconds without a report. `MemoryPressure` and `DiskPressure` come with [step 5](steps.md#steps) |

**A worker registers itself with its first report,** which it sends when it can take work. After that, it reports every 10 seconds. The report has its part of the object, and the workloads on it, including one that it's about to claim. If its version isn't the server's or the one before, `Ready` is `false` with that reason.

**People change their part on the server,** so nobody has to sign in to the worker's computer for a label:

```sh
afakt worker list
afakt worker label studio network=home
afakt worker cordon studio
afakt worker uncordon studio
```

These commands use the words of `kubectl`. `afakt worker remove` deletes the object, and a worker that still runs then registers again without the labels of a person.

**The report is an HTTP request on `link.sock`.** The computer of a worker already has this socket of the server for model requests, on another computer through SSH. A worker without it couldn't serve model requests anyway. Servers on macOS and Linux open it even without the LLM gateway. When the [worker link](../../terms/worker-link.md) exists, the same requests go through that, and the worker proves its identity with its certificate. Until then, the server believes the name in the report, as it believes a workload's ID today.

## A request that fits nowhere

Before the server accepts a request, it compares the needs with every registered worker. Workers that are off, busy, or closed to new workloads count too. If none could ever run it, the server refuses the request with `no-worker-fits` and what's missing:

```text
No worker has the label os=macos. The registered workers have os=linux and os=windows.
```

If somebody removes a worker later and a waiting workload then fits nowhere, that workload fails with the same reason.

## Waiting

An accepted request gets its ID at once. From then on, the workload is `waiting`, a new state before `provisioning`. Its `ttl` starts to count when it has a worker, as it does now.

The workload dispatcher runs in the server, once for each start of a workload. Starting an ended workload again goes through it too, because that needs room again. Its activity `AwaitPlacement` adds the workload to the list and ends when it has a place. While it waits in the server, it sends heartbeats. If the server restarts, Temporal starts the activity again, and it finds the same row. Even after a day, the workflow's history has only the start and the end of this activity, because heartbeats and retries don't add to it.

People can see why a workload waits and since when. The workload's [condition `Placed`](../../engineering/architecture/workloads/model.md#status) is then `false` with a reason, like `PodScheduled` in Kubernetes. They also see how much is ahead of it, counting only the workloads that would get a worker first that it could use too. For one that needs macOS, a workload that only runs on Linux doesn't count. If they change its priority, it keeps its age. Once they stop it, it leaves the list and never starts.

## A pass of the scheduler

The scheduler makes a pass when a workload arrives, a reservation ends, or a report changes something, and also every five seconds. One pass:

1. **Order.** It takes all waiting workloads that nothing holds back, by priority, and by age within the same priority.
2. **Filter.** For the first one, a worker fits if it has room and every label. Its condition `Ready` also has to be `true`, and it can't be `unschedulable`.
3. **Rank.** Of these, it prefers the worker that the fewest other waiting workloads depend on. That keeps the only Mac free for work that needs a Mac. After that, it takes the one with the most room.
4. **Reserve.** It writes the worker and the reservation in one transaction, and goes on with the next workload.

A workload that doesn't fit now stays in the list with the reason. The pass goes on with the next one, so it doesn't hold up others that fit.

**Room** is what's `allocatable` on the worker, less all its reservations with their overhead. In the first version, `workloads` is 1. A worker then takes one at a time, as it does today. Later, the scheduler also compares with the memory and disk space that are free at that moment, because a person's own programs reserve nothing.

**The same room can't go to two workloads, even with a second server on the database.** A server [refuses to start beside another one](../../../../../requirements/server/one-server-per-database.yaml), but behind a connection pooler it can't always tell. The transaction of step 4 covers that case with a lock in the database, and checks the room again before it writes.

## From the reservation to the start

1. `AwaitPlacement` ends with the worker's name and the number of the reservation. Each new reservation of a workload has a higher number.
2. On the task queue of that worker, the workload dispatcher starts the workload runner.
3. The worker checks that it can boot the workload. Then it claims the reservation with this number on `link.sock`, and boots only after the answer. Only the current number counts, and only from that worker.
4. Meanwhile, the workload dispatcher waits in a second activity, `AwaitClaim`. It ends with a claim of this number, or with its withdrawal.
5. When nothing of the workload runs anymore, the worker gives the room back with the same number. It repeats this until the server answers.
6. The runner ends with the exit code, or with the reason why there's none. The workload dispatcher returns that to its caller.

Whoever started the workload doesn't notice if it had to wait for a second place.

**After a withdrawal, the workload dispatcher first terminates the runner.** Temporal does that without the worker. Next, a new call of `AwaitPlacement` puts the workload back into the list with its old age. Before that, the scheduler can't reserve a second place.

If a worker gives room back with an old number, the server ignores that, because a late message about one start could otherwise free the room of the next. A worker can repeat a claim as long as its reservation still exists, and the repetition doesn't take more room.

## Failures

| What happens | What afakt does |
| --- | --- |
| The worker stops reporting before the claim | The server withdraws the reservation after 30 seconds, and the workload waits again. If the worker comes back, its claim has an old number, and the server refuses it |
| The worker still reports, but doesn't claim within two minutes | The same, because the worker may have lost its connection to Temporal. The server also sets its `Ready` to `false` with the reason `NotPolling`. The next pass then picks another worker that fits. Temporal knows when each worker last asked its queue for work. Once that's later than the withdrawal, `Ready` is `true` again |
| The worker stops reporting after the claim | The workload stays there, and so does its reservation. After a minute, it shows as unreachable |
| The worker can't boot the workload, for example because its disk is full | Instead of a claim, it sends the reason and a new report. The server withdraws the reservation, and the workload waits again |
| The server restarts | The list, the reservations, and the workers are in the database, and Temporal has the workflows. Both keep them in [files](steps.md#data-in-files). The scheduler makes a pass at the start |
| The worker restarts | It first finds its workloads through their supervisors, and only then sends a report. Until that report, the server places nothing new on it |
| The server never receives the message that gives room back | The server numbers the claims that it accepts from a worker, and a repeated claim gets a new number. Each answer to a report has the newest number, and the worker's next report repeats it. The server then frees the room of each claim up to that number whose workload isn't in the report. A workload is in the report from the moment before its claim, also while it has no supervisor yet |
| Every worker that fits is off | The workload waits, and shows that as the reason. [The alarm for a stuck queue](../../../../../requirements/server/nothing-starts.yaml) doesn't fire, because nothing could start. Without any registered worker, the server refuses the request |
| A worker that fits has room, and still nothing starts | After three minutes, that alarm says what the queue waits for |

A workload with `--local` doesn't go through the server, so the scheduler doesn't know it. The comparison with free memory covers it later.

Unlike in today's design, machines in a [warm pool](../../engineering/architecture/workloads/lifecycle.md#warm-pool) don't count against the room. The worker gives them up when a workload needs their memory.
