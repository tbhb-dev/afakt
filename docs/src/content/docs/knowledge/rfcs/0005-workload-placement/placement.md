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

- **Each entry of `requires` has to match.** Preferences come later.
- **A profile and a request add up.** If both name the same capability with different values, the server refuses the request.
- **The image counts too.** If it exists for one architecture only, the server adds that to the needs.
- **A workspace that already has disks on a worker needs that worker.** The server adds this by itself, and a caller can't.

On the command line, these are `--os`, `--require NAME=VALUE`, `--cpus`, `--memory`, and `--priority`.

## Report of a worker

A worker reports every 10 seconds (proposed), beginning when it can take work:

- **Capabilities.** The worker finds `os`, `architecture`, and `hypervisor` by itself. In its configuration, a person can add others, such as `network: home`. Those three stay as the worker found them.
- **What it offers:** processors, and its memory less a reserve.
- **Its version,** because the server accepts only its own version and the one before.
- **The workloads that it has,** including one that it's about to claim.

**The report is an HTTP request on `link.sock`.** The computer of a worker already has this socket of the server for model requests, on another computer through SSH. A worker without it couldn't run an agent anyway. Today, only a server on a Mac with the LLM gateway opens it. When the [worker link](../../terms/worker-link.md) exists, the same requests go through that, and the worker proves its identity with its certificate. Until then, the server believes the name in the report, as it believes a workload's ID today.

A person can tell the server to stop placing new workloads on a worker, or to remove it. The configuration of the worker doesn't change for that.

## A request that fits nowhere

Before the server accepts a request, it compares the needs with every registered worker. Workers that are off, busy, or closed to new workloads count too. If none could ever run it, the server refuses the request with `no-worker-fits` and what's missing:

```text
No worker has os=macos. The registered workers have linux and windows.
```

If somebody removes a worker later and a waiting workload then fits nowhere, that workload fails with the same reason.

## Waiting

An accepted request gets its ID at once. From then on, the workload is `waiting`, a new state before `provisioning`, and an agent launch shows as `queued`. Its `ttl` starts to count when it has a worker, as it does now.

The dispatcher's activity `AwaitPlacement` adds the workload to the list and ends when it has a place. While it waits in the server, it sends heartbeats. If the server restarts, Temporal starts the activity again, and it finds the same row. Even after a day, the workflow's history has only the start and the end of this activity, because heartbeats and retries don't add to it.

People can see why a workload waits and since when. They also see how much is ahead of it, counting only the workloads that would get a worker first that it could use too. For one that needs macOS, a workload that only runs on Linux doesn't count. If they change its priority, it keeps its age. Once they stop it, it leaves the list and never starts.

## A pass of the scheduler

The scheduler makes a pass when a workload arrives, a reservation ends, or a report changes something, and also every five seconds (proposed). One pass:

1. **Order.** It takes all waiting workloads that nothing holds back, by priority, and by age within the same priority.
2. **Filter.** For the first one, a worker fits if it has room and every capability. Its last report can't be older than 30 seconds, and it has to take new workloads.
3. **Rank.** Of these, it prefers the worker that the fewest other waiting workloads depend on. That keeps the only Mac free for work that needs a Mac. After that, it takes the one with the most room.
4. **Reserve.** It writes the worker and the reservation in one transaction, and goes on with the next workload.

A workload that doesn't fit now stays in the list with the reason. The pass goes on with the next one, so it doesn't hold up others that fit.

**Room** is what the worker offers, less all its reservations. In the first version, a worker also takes only one workload at a time, as it does today. Later, the scheduler also compares with the memory and disk space that are free at that moment, because a person's own programs reserve nothing.

**The same room can't go to two workloads, even with a second server on the database.** A server [refuses to start beside another one](../../../../../requirements/server/one-server-per-database.yaml), but behind a connection pooler it can't always tell. The transaction of step 4 covers that case with a lock in the database, and checks the room again before it writes.

## From the reservation to the start

1. `AwaitPlacement` ends with the worker's name and the number of the reservation. Each new reservation of a workload has a higher number.
2. On the task queue of that worker, the dispatcher starts the launcher.
3. The worker checks that it can boot the workload. Then it claims the reservation with this number on `link.sock`, and boots only after the answer. Only the current number counts, and only from that worker.
4. Meanwhile, the dispatcher waits in a second activity, `AwaitClaim`. It ends with a claim of this number, or with its withdrawal.
5. After the end of the workload and its virtual machine, the worker gives the room back with the same number. It repeats this until the server answers.

**After a withdrawal, the dispatcher first terminates the launcher.** Temporal does that without the worker. Next, a new call of `AwaitPlacement` puts the workload back into the list with its old age. Before that, the scheduler can't reserve a second place.

If a worker gives room back with an old number, the server ignores that, because a late message about one start could otherwise free the room of the next. A worker can repeat a claim as long as its reservation still exists, and the repetition doesn't take more room.

## Failures

| What happens | What afakt does |
| --- | --- |
| The worker stops reporting before the claim | The server withdraws the reservation after 30 seconds, and the workload waits again. If the worker comes back, its claim has an old number, and the server refuses it |
| The worker still reports, but doesn't claim within two minutes (proposed) | The same, because the worker may have lost its connection to Temporal |
| The worker stops reporting after the claim | The workload stays there, and so does its reservation. After a minute, it shows as unreachable |
| The worker can't boot the workload, for example because its disk is full | Instead of a claim, it sends the reason and a new report. The server withdraws the reservation, and the workload waits again |
| The server restarts | The list, the reservations, and the workers are in the database. The scheduler makes a pass at the start |
| The worker restarts | It first finds its workloads through their supervisors, and only then sends a report. Until that report, the server places nothing new on it |
| The server never receives the message that gives room back | The server numbers the claims that it accepts from a worker, and a repeated claim gets a new number. Each answer to a report has the newest number, and the worker's next report repeats it. The server then frees the room of each claim up to that number whose workload isn't in the report. A workload is in the report from the moment before its claim, also while it has no supervisor yet |
| Every worker that fits is off | The workload waits, and shows that as the reason. [The alarm for a stuck queue](../../../../../requirements/server/nothing-starts.yaml) doesn't fire, because nothing could start. Without any registered worker, the server refuses the request |
| A worker that fits has room, and still nothing starts | After three minutes, that alarm says what the queue waits for |

A workload with `--local` doesn't go through the server, so the scheduler doesn't know it. The comparison with free memory covers it later.

Unlike in today's design, machines in a [warm pool](../../engineering/architecture/workloads/lifecycle.md#warm-pool) don't count against the room. The worker gives them up when a workload needs their memory.
