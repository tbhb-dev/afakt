---
type: RFC Page
title: How a workload gets its worker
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

# How a workload gets its worker

## What a request says

| Field | Meaning | Without it |
| --- | --- | --- |
| `requires` | Capabilities that the worker must have, as names with values | The agent profile or the template decides, and otherwise any worker fits |
| `cpus`, `memory` | The size of the virtual machine | The same, and then the server's configuration |
| `priority` | `low`, `normal`, or `urgent` | `normal` |

```json
{
  "requires": {"os": "macos", "architecture": "arm64", "network": "home"},
  "cpus": 4,
  "memory": "8GiB",
  "priority": "normal"
}
```

- **All of `requires` has to match.** There are no preferences yet.
- **A profile and a request add up.** If both name the same capability with different values, the server refuses the request.
- **The image counts too.** If it exists for one architecture only, the server adds that to the needs.
- **A workspace that already has disks on a worker needs that worker.** The server adds this by itself, and a caller can't.

On the command line, these are `--os`, `--require NAME=VALUE`, `--cpus`, `--memory`, and `--priority`.

## What a worker reports

As soon as a worker can take work, it sends a report, and then one every 10 seconds (proposed):

- **Capabilities.** The worker finds `os`, `architecture`, and `hypervisor` by itself. A person can add others in its configuration, such as `network: home`, but can't change those three.
- **What it offers:** processors, and its memory less a reserve.
- **Its version,** because the server accepts only its own version and the one before.
- **The workloads that it has.**

**The report is an HTTP request on `link.sock`.** The computer of a worker already has this socket of the server for model requests, on another computer through SSH. A worker without it couldn't run an agent anyway. When the [worker link](../../terms/worker-link.md) exists, the same requests go through that, and the worker proves who it is with its certificate. Until then, the server believes the name in the report, as it believes a workload's ID today.

A person can tell the server to stop placing new workloads on a worker, or to remove it. The configuration of the worker doesn't change for that.

## A request that fits nowhere

Before the server accepts a request, it compares the needs with every registered worker. Workers that are off, busy, or closed to new workloads count too. If none could ever run it, the server refuses the request with `no-worker-fits` and what's missing:

```text
No worker has os=macos. The registered workers have linux and windows.
```

If a worker is removed later and a waiting workload then fits nowhere, that workload fails with the same reason.

## Waiting

The server answers an accepted request with the ID at once. The workload is then `waiting`, a new state before `provisioning`, and an agent launch shows as `queued` meanwhile. The `ttl` starts to count when the workload has a worker, as it does now.

The dispatcher's activity `AwaitPlacement` adds the workload to the list and ends when it has a place. It runs in the server and sends heartbeats. If the server restarts, Temporal starts the activity again, and it finds the same row. A day of waiting leaves only a few events in the workflow's history.

For a waiting workload, the server shows since when it waits, for what, and how many others are ahead of it. A person can change its priority, and it keeps its age. If they stop it, it leaves the list and never starts.

## How the scheduler picks

The scheduler makes a pass when a workload arrives, a reservation ends, or a report changes something, and also every few seconds. One pass:

1. **Order.** It takes all waiting workloads that nothing holds back, by priority and then by age.
2. **Filter.** For the first one, it drops each worker that has been silent for 30 seconds, is closed to new workloads, lacks a capability, or has too little room.
3. **Rank.** Of the others, it prefers the worker that the fewest other waiting workloads depend on. That keeps the only Mac free for work that needs a Mac. After that, it takes the one with the most room.
4. **Reserve.** It writes the worker and the reservation in one transaction, and goes on with the next workload.

A workload that doesn't fit now stays in the list with the reason. The pass goes on with the next one, so it doesn't hold up others that fit.

**Room** is what the worker offers, less all its reservations. In the first version, a worker also takes only one workload at a time, as it does today. Later, the scheduler also compares with the memory and disk space that are free at that moment, because a person's own programs reserve nothing.

**There's only one scheduler,** because only [one server](../../../../../requirements/server/one-server-per-database.yaml) uses a database. Nothing else reserves room.

## From the reservation to the start

1. `AwaitPlacement` ends with the worker's name and the number of the reservation. Each new reservation of a workload has a higher number.
2. The dispatcher starts the launcher on the task queue of that worker.
3. Before the worker boots anything, it claims the reservation with this number on `link.sock`. The server accepts only the current number, and only from that worker.
4. When the workload has ended and its virtual machine is gone, the worker gives the room back with the same number. It repeats this until the server answers.

If the number is an old one, giving back changes nothing. So a late message about one start can't free the room of the next. A claim that arrives twice counts once, as long as its reservation still exists.

## When a part fails

| What happens | What afakt does |
| --- | --- |
| The worker falls silent before the claim | The server withdraws the reservation, and the dispatcher ends the launcher. The workload waits again with its old age. If the worker comes back, its claim has an old number, and the server refuses it |
| The worker falls silent after the claim | The workload stays there, and so does its reservation. After a minute, it shows as unreachable |
| The worker refuses before the boot, for example because its disk is full | It gives the reservation back with a reason and a new report. The workload waits again with its old age |
| The server restarts | The list, the reservations, and the workers are in the database. The scheduler makes a pass at the start |
| The worker restarts | It first finds its workloads through their supervisors, and only then sends a report. Until that report, the server places nothing new on it |
| The message that gives room back gets lost | The server counts the claims that it accepts from a worker, and a repeated claim counts again. Each answer to a report has the current count, and the worker's next report repeats it. The server then frees the room of each claim up to that count whose workload isn't in the report |
| No worker is there at all | Workloads wait, and [an alarm](../../../../../requirements/server/nothing-starts.yaml) says why |

A workload with `--local` doesn't go through the server, so the scheduler doesn't know it. The comparison with free memory covers it later.

Machines in a [warm pool](../../engineering/architecture/workloads/lifecycle.md#warm-pool) don't count as reservations. The worker gives them up when a workload needs their memory.
