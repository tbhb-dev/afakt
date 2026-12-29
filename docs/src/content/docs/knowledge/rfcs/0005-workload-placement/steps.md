---
type: RFC Page
title: Order of work and alternatives
description: The steps with their tests, the texts and requirements that change, and the options set aside.
x-afakt-id: 01mazgtpp8fvavzm8432dba79y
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
sidebar: {label: Order of work, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Order of work and alternatives

## Steps

| Step | Contents | Needs |
| --- | --- | --- |
| 1. Workers | A new table with an object for each worker. A worker reports on `link.sock`. `afakt worker` has the commands `list`, `label`, `cordon`, `uncordon`, and `remove`. The server opens the socket on Linux too, and without the LLM gateway | Nothing |
| 2. Split | A Temporal worker in the server, with the two dispatchers. The workload runner replaces `AgentLauncher` and `RunHarness` on the worker, and [each part of `RunHarness`](#what-happens-to-runharness) gets its new place. The step also builds the [operations](launchers.md#operations) that a headless launch needs: `StartWorkload`, the stored input, the stored output, `active_deadline`, `stop`, and the outcome. The live stream comes with the first launches over the Agent Client Protocol. The launch request keeps the field `worker` | Nothing. On a Mac, `link.sock` is already there, and the worker already gets repositories through it |
| 3. Placement | [The data in files](#data-in-files), the waiting list, the scheduler, the reservations, and the claim. The launch request gets the field `workload` with a part of the spec, and loses the field `worker` | 1 and 2. The files can also come first |
| 4. Launches from workflows | `ExecuteAgentLaunch`, and a first workflow that uses it for a build and a review of the result | 3 |
| 5. Free memory | Workers also report the memory and disk space that are free, with the conditions `MemoryPressure` and `DiskPressure`. The scheduler compares with that | A trial of how to measure it on macOS, Linux, and Windows, and of the overhead of a virtual machine |
| 6. More than one workload on a worker | Workers report a higher number of `workloads`, and reservations decide | 5 |

Nobody names a worker anymore after step 3, and that doesn't have to wait for the trial. Agent runs that find their own worker need steps 1 to 3. The factory's workflows also need step 4.

**Only step 5 completes an approved requirement.** [`worker-that-fits`](../../../../../requirements/server/worker-that-fits.yaml) also covers a worker whose memory or disk is full because of other programs. After step 3, the scheduler knows only what workloads have reserved.

Preferences, closeness to a cached image, and quotas come when somebody needs them.

## Data in files

**This design counts on two files that stay after a restart:** the server's database and the history in Temporal. On `main`, the built-in Temporal always keeps its history in memory. The database is in a file on a Mac, but by default in memory on Linux and Windows.

Step 3 begins with both files, on every system:

- **Temporal** writes its history to an SQLite file beside the server's database. The package with which `main` starts it can't do that. The server gets its own code for the start, which uses the same address and namespace each time, because workers have to find Temporal again. Before the server exits, it stops Temporal properly.
- **The server's database** is in a file by default.

With an external Temporal or PostgreSQL, that service keeps the data.

### In memory

The server can still run with everything in memory, for example to try it out. One setting covers both, so that a workflow never refers to a record that's gone. A restart then has effects that the tables of failures in this design leave out:

| What was there before the restart | What happens to it |
| --- | --- |
| Waiting workloads and launches | They're gone, and nobody gets an error for them. The caller has to send them again |
| Running workloads | They lose their runner. The worker stops them and cleans up |
| Results of ended launches | They're gone |
| Workflows that started agents | They're gone too, and don't continue |
| Workers | They register again with their next report. People have to set their labels again |

## What happens to RunHarness

Today, `RunHarness` and `Runner.Launch` do this work on the worker. After step 2, each part has one owner:

| Part | Owner after step 2 |
| --- | --- |
| Check of the launch | Agent dispatcher |
| Check that the launch is for this worker | Goes. The workload dispatcher uses the task queue of the worker in the request, and from step 3 on, the claim decides |
| Command of the harness, image, and LLM profile | The agents layer writes them into the spec |
| Prompt | The agents layer stores it. The workload runner reads it from the server and passes it on as the input |
| Repository | The spec names it with its commit. The runner gets it from the server with the workload's ID. The route `/v1/agent-launches/{launch}/repository` goes, because the worker's connection must not know launches |
| Heartbeat, boot, and removal with its check | Workload runner |
| Time limit | Workload runner, as `active_deadline` |
| Output | The runner sends it to the server while the process runs, up to a limit of the workload. The server stores it |
| Meaning of the output, its limits in the result, and later the usage | Adapter of the harness, in an activity on the server |
| Outcome | The runner says how the workload ended. The agent dispatcher makes the launch's outcome from that and the output |

The files for `/input` and `/context`, the patch, and `/output` aren't on `main` yet. They come as `run_files` and from the workspaces layer, and never as part of the runner's knowledge about agents.

## Tests

- **A lint rule** refuses an import of the agents layer in code of the workloads layer, and in the code of `afakt-worker`.
- **A plain workload on a worker,** for example one that only prints a line, runs through the workload dispatcher without any code for agents.
- **A workload without an agent** passes the same tests of waiting, placement, and failure as one with an agent.
- **The scheduler is a function** from the list, the workers, and the reservations to new reservations. Tests with random input check that it never reserves more than a worker offers, that every need matches, and that a workload that could start isn't left behind.
- **A busy worker beside a free one:** the next workload starts on the free one.
- **One Mac and one Linux computer:** a workload that needs macOS waits for the Mac. One that runs anywhere goes to the Linux computer meanwhile.
- **A worker stops between the reservation and the claim:** the workload runs once, on another worker. After its return, the first worker boots nothing.
- **A worker loses only its connection to Temporal** and still reports: after one missed claim, the workload starts on another worker. The first one gets work again once it's connected.
- **A report between the claim and the boot:** the reservation is still there afterwards.
- **A second scheduler on the same database:** the same room never goes to two workloads.
- **A restart of the worker** at each point between the claim and the end: it never has two workloads in one place, and no room stays reserved for a workload that's gone.
- **For each of these,** the server's database and the history in Temporal are in files.
- **A restart of the server** while workloads wait: they start in the same order as without it.
- **A restart of the server** during a call of `ExecuteAgentLaunch`: the agent runs once, and the workflow gets its result.
- **Somebody cancels a workflow** while its launch waits, and another one while its agent runs. Each workflow ends only after its launch has left the list or its workload has stopped.

## What changes in approved texts

Before step 1, the content of this proposal moves to a page of its own in the [workload architecture](../../engineering/architecture/workloads/index.md), `scheduling.md`. [What workloads offer to launchers](launchers.md) becomes a page beside it. [Launches from workflows](launches.md) moves to [agent execution](../../engineering/architecture/agents/execution.md) instead, because the workloads layer doesn't know agents. The same pull request changes these texts and archives the proposal:

| Text | Today | Proposed |
| --- | --- | --- |
| [`no-worker-fits`](../../../../../requirements/server/no-worker-fits.yaml), its check `never-enough-memory` | A worker with 32 GB can take a launch that needs 32 GB | The check compares with what the worker offers, which is less than its memory |
| The requirements that speak of a slot: [`worker-that-fits`](../../../../../requirements/server/worker-that-fits.yaml), [`launch-order`](../../../../../requirements/server/launch-order.yaml), [`waiting-launch`](../../../../../requirements/server/waiting-launch.yaml), [`change-launch-priority`](../../../../../requirements/server/change-launch-priority.yaml), [`drop-waiting-launch`](../../../../../requirements/server/drop-waiting-launch.yaml), [`spare-the-only-mac`](../../../../../requirements/server/spare-the-only-mac.yaml), and [`nothing-starts`](../../../../../requirements/server/nothing-starts.yaml) | A free slot | Room for the launch, because a slot has no size |
| [Workload model](../../engineering/architecture/workloads/model.md#fields-of-the-workload) | `resources` has `arch`, and its defaults come from the worker. A caller's value always replaces the template's | `worker_selector` and `priority` are new, and `arch` goes. The defaults come from the server, and selectors add up |
| `ttl` in [workload lifecycle](../../engineering/architecture/workloads/lifecycle.md) and in the row `lease` of the [workload model](../../engineering/architecture/workloads/model.md#fields-of-the-workload) | Counts from creation | Counts from the moment when the workload has a worker, so waiting doesn't use it up |
| [Placement](../../terms/placement.md) and [agent dispatcher](../../terms/agent-dispatcher.md) | The agent dispatcher picks the worker | The scheduler picks it, for every workload. New terms are workload dispatcher and workload runner |
| [Agent launcher](../../terms/agent-launcher.md) | A workflow for each launch, with its activities on a worker | The term goes. The workload runner and the agent dispatcher share its work |
| [Agents](../../engineering/architecture/agents/index.md#the-boundary), the table of the boundary | The agents layer picks the worker, and the worker's queue belongs to it | Both belong to the workloads layer |
| `run_files` in the [workload model](../../engineering/architecture/workloads/model.md#volumes), and `attach --launch` in [command execution](../../engineering/architecture/workloads/command-execution.md) | Words for launches in workloads | `run_files` are files for any start of a workload. The output of a launch comes from `afakt agent attach`, and `afakt workload attach` shows the main process. People still can't type into a harness, because the agents layer keeps the input to itself |
| [Agent launch slot](../../terms/agent-launch-slot.md) | A launch gets a slot first and then a worker | The term goes. A reservation already includes its worker |
| [Agent execution](../../engineering/architecture/agents/execution.md#launches-in-the-servers-database), the steps and their diagram, the [runtime view](../../engineering/architecture/06-runtime-view.md), and the [server workflows](../../engineering/architecture/05-building-block-view.md) | The agent dispatcher waits for a slot and picks a worker. Then it starts the agent launcher there | The agent dispatcher starts the workload dispatcher, which waits for the scheduler |
| `create` and `start` in the [workload lifecycle](../../engineering/architecture/workloads/lifecycle.md#path-of-a-command) | A Temporal workflow without a name | The workload dispatcher |
| The type `agent` and the state `busy` in the [workload lifecycle](../../engineering/architecture/workloads/lifecycle.md#states) | Some workloads exist for launches, and a launch claims one | Both go. A launch is a `create` with the harness's command, or a `start` of an ended workload with a new one |
| [Workload lifecycle](../../engineering/architecture/workloads/lifecycle.md) | Begins with `provisioning`. `create` prints the ID when a worker has the workload. The warm pool counts against what a worker can run | Begins with `waiting`, and `create` prints the ID at once. The worker gives up machines of the pool when a workload needs their memory |
| `--worker` in [agent execution](../../engineering/architecture/agents/execution.md) and [`agent-request-check`](../../../../../requirements/command-line-tool/agent-commands/agent-request-check.yaml) | A required option of `afakt agent exec` | `--worker-selector`, `--priority`, and the options for the size. The digest of an image becomes optional too, because afakt's image with the harnesses is the default |

## Differences from earlier drafts

| Earlier | Here | Why |
| --- | --- | --- |
| Task queues for each capability, which every matching worker polls | One task queue for each worker | Temporal gives a task to whichever worker asks first. It can't compare workers, keep the only Mac free, or refuse what fits nowhere |
| Each dispatcher requests a place, and repeats that later | One list with one order | Otherwise, the first dispatcher after a worker becomes free gets it, even if an older one waits |
| The worker changes its number of slots with its load | Each workload reserves its own size | One slot can't stand for both 2 GB and 32 GB |
| One state for each worker: active, cordoned, draining, or revoked | `unschedulable`, and conditions beside it | One is what a person wants, and the other is what the computer reports. Both can be true at once. `cordon` already lets the running workload finish, and that's what draining was for. Revoking comes with the worker's certificate |
| A workload without a reservation can still take a slot | Only the scheduler reserves | It would jump the queue |

## Alternatives

| Option | Why not |
| --- | --- |
| The scheduler as one endless workflow | It would need the whole list and all reports in its history, and has to start over whenever that gets too long. The database already has them |
| The resource-based worker tuning of Temporal | A worker stops asking for work when its own computer is full. That protects a computer, but it doesn't choose one |
| Priorities in a Temporal task queue | They order the tasks of one queue, but this order has to cover all workers |
| Separate sizes by name, like the [instance types](https://kubevirt.io/user-guide/user_workloads/instancetypes/) of KubeVirt | A template already has a size, a name, and versions |
| Kubernetes itself | Its nodes run on Linux and Windows, not on macOS, and workers stay [outside a cluster](../0004-server-on-kubernetes/workers.md) |
| Building the worker link first | It needs certificates and a network port. Placement can start on the connection that exists |

## What comes from Kubernetes, and what doesn't

| Kubernetes or KubeVirt | afakt |
| --- | --- |
| Node, with labels, `unschedulable`, `capacity`, `allocatable`, and conditions | [Worker](placement.md#a-worker-is-like-a-kubernetes-node) |
| Pod spec, with `nodeSelector` | Workload spec, with `worker_selector` |
| Job with the template of a pod | [Launch request](launches.md#the-request) with a workload spec |
| Filter, rank, and reserve in the [scheduler](https://kubernetes.io/docs/concepts/scheduling-eviction/scheduling-framework/) | [A pass of the scheduler](placement.md#a-pass-of-the-scheduler) |
| Memory of the guest and overhead of the virtual machine (KubeVirt) | [Size of the guest and room on the worker](placement.md#size-of-the-guest-and-room-on-the-worker) |

afakt departs from them on purpose here:

- **afakt refuses what no worker could ever run.** In Kubernetes, such a pod waits.
- **afakt never stops a workload to make room,** because the agent would lose its work.
- **afakt never starts a second copy because a worker is silent.** The first may still be working.
