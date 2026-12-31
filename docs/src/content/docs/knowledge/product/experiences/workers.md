---
type: Experience
title: Workers
description: The list of workers in the web UI. Shows which computers can take agents' work, and what's wrong with the others.
status: draft
tags: [web-ui, experiences, workers]
sidebar: {order: 4}
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-sonnet-5-6
    at: "2026-12-29T20:53:55Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workers

**Which computers can take agents' work, and which of them need a person?** An agent launch has a worker's name in it, and waits for that one. The person who runs afakt wants to [see that](../../../../../needs/see-whats-going-on.yaml) a computer is away before work piles up behind it.

| | |
| --- | --- |
| What the person decides | Whether a computer needs their hands, and which worker a launch can name |
| How soon | Before the next launch that names it |
| [Display level](../../design/foundations/display-levels.mdx) | 2: compare the workers, and see which one needs work |
| Alarms | None until afakt has alarms. The draft alarm "A worker can't start agents" is about one row of this screen. Until then, the boxes on top are the only warning |

## What to notice

| What the person notices | What it means | What comes next | What they do |
| --- | --- | --- | --- |
| No worker has a box | The workers report, with the server's version | Nothing | Leave them alone |
| A box says that a worker hasn't reported | The server has heard nothing from that computer | Launches that name it wait | Check the computer and its worker |
| A box shows two versions | The worker and the server differ | The screen can't say what happens to a launch there | Give the worker the server's version |
| The server can't show workers | It has no direct connection to PostgreSQL | The list stays away until the connection changes | Give the server a direct connection |
| The answer is old | Nothing about now | Unknown | Refresh |

A ready worker can still [fail to start agents](../../../../../alarms/worker-cannot-start-agents.yaml). The list also says nothing about [memory](../../../../../alarms/memory-short.yaml) or [disk space](../../../../../alarms/disk-full.yaml).

## Objects

| Object | On this screen |
| --- | --- |
| [Worker](../../../../../objects/worker.yaml) | One row each |

A workload is an object too. No answer of the API says which workloads a worker runs, so this screen has none.

## Relationships

| From a worker to | How a person gets there |
| --- | --- |
| Its [server](server.md) | The navigation, on every screen |
| Its workloads | Later, when workloads have an experience. Until then, the screen doesn't say whether a worker is busy |

## Calls to action

**The first version only reads.** Until the web UI has a sign-in, every change stays on the server's Unix socket. Reading the list also needs a new [route on the web listener](../../engineering/architecture/web-ui/bff.md), because today the API gives the list only to the server's user on that socket. Building the screen starts with the route and its security review. Anyone who can open the address would then see each computer's name, system, size, version, and readiness, and the labels that people wrote on it.

| Action | When |
| --- | --- |
| Open the list | First version |
| Open a row, for the version, size, and labels | First version |
| Copy the command of a box | First version |
| Refresh. The screen also does it when its window gets the focus again | First version |
| [Add](../../../../../objects/worker.yaml) a worker | First version links to the [command's page](../../../manual/reference/commands/afakt/afakt-worker-start.1.md). The screen can't write the whole command |
| Remove a worker, after a sign-in | Later. Until then, [`afakt worker remove`](../../../manual/reference/commands/afakt/afakt-worker-remove.1.md) does that |
| Cordon a worker, take the cordon off, or label it, after a sign-in | Later, once they exist |

### Removing a worker

Removal is for a computer that won't come back. In the first version, only the box of a worker without reports has the command, `afakt worker remove NAME`, as the second way out. The first one is to get the worker reporting again. Next to the command, the box says where to run it: on the server's computer, as the server's user. It also warns that the command doesn't ask for confirmation.

With a sign-in, the screen asks first. The question has the worker's name and the time of its last report, and says what happens:

- The name is free at once.
- The worker loses the labels that people gave it.
- A worker that still runs registers again, with a new ID. Stop it first.
- Launches that it runs go on.

The API removes only the worker that the person last saw, so the screen reads that one worker before it asks. If the worker changed meanwhile, the screen says so and shows it again. If someone else removed it, the screen says that it's already gone.

[The planned design](../../engineering/architecture/workloads/scheduling.md#commands-for-workers) has the server refuse while it has workloads on the worker. Then the screen lists them before anyone can force it.

## Attributes

Most important first. Fields and the words for each value are in the [catalog](../../../../../objects/worker.yaml).

| Rank | Attribute | Why it's there |
| --- | --- | --- |
| 1 | Name | A launch and a command take it |
| 2 | Readiness | It says whether the worker can take work |
| 3 | Reason | It says whether a person has to act, and how |
| 4 | Last report | It says how long the server has heard nothing |
| 5 | Time of the answer, by the browser's clock | An old answer says nothing about now |
| 6 | System: operating system and processor architecture | It says what the computer can run |
| 7 | Scheduling | Only for a cordoned worker |
| 8 | Room for workloads | What remains after the owner's reserve. Only in the open row |
| 9 | Size of the computer | Only in the open row |
| 10 | Version | In the open row, and in the box of a worker with another version than the server |
| 11 | Labels | Only in the open row |

**A worker that needs a person has a box above the list,** with its name, its state, one sentence, and a command only if one helps. The other workers are rows. Within both groups, the order is the server's, by name.

### Limits of a row

- **The screen says how long the server has had no report,** such as 5 min. It never calls a worker offline or stopped, because the server knows only that nothing has arrived.
- **Ready doesn't mean free.** The answer doesn't say whether a worker runs a launch. A worker on a Mac runs one at a time, and others wait. The screen never calls its room free.
- **Ready doesn't prove that a launch works.** A worker on a Mac always says that it's ready, also when [its image is missing](../../engineering/faults/worker-image-missing.md).
- **Not ready doesn't stop a launch,** because the server doesn't look at readiness when it takes one. The screen says that a worker takes no launches only for Linux.
- **Readiness comes from the server,** and the screen doesn't work it out from the time of the last report.

### Reasons

| Reason | Box | What it says |
| --- | --- | --- |
| No report | Yes | Check that the computer is on and that its worker runs. If it won't come back, remove it |
| Another version than the server | Yes | Give the worker the server's version. The box shows both versions |
| Takes no launches yet | No | Only those words, in the row. That's normal for a worker on Linux |
| A reason that isn't in the catalog | Yes | The reason as the worker wrote it |

The list has only the worker's version. The server's comes from the version route that the [Server](server.md) screen uses. If that request fails, the box shows the worker's alone.

## How old the answer may be

A request goes out when the screen opens, on Refresh, and when the window gets the focus again. There's no timer. Each row also says how long the server has had no report from its worker.

## States of the screen

| State | When | First line | Below it |
| --- | --- | --- | --- |
| Loading | No answer has arrived | Asking the server | Nothing. An empty list would be wrong here |
| Quiet | The answer has workers, and they don't need a person | 3 workers | The rows |
| Needs a person | At least one worker does | 1 of 3 workers needs you | Its box, then the rows of the others |
| Empty | The answer has none | No workers yet | A launch needs one. A link to [how to start a worker](../../../manual/reference/commands/afakt/afakt-worker-start.1.md) |
| Not available | The server answers `workers-unavailable` | This server can't show workers | It needs [a direct connection to PostgreSQL](../../../manual/reference/commands/afakt/afakt-server-start.1.md#description) |
| Error | The request fails, and there's no older answer | The server didn't send its workers | A link to the [server](server.md), and the ID of the request if there is one |
| Stale | A refresh fails, and there's an older answer | No answer since 14:05 | The old boxes and rows. The rows no longer have the mark for ready |

A server that's about to stop also answers 503, but in plain text. The screen treats that as an error. A refresh that gets `workers-unavailable` shows the Not available state, also with an older answer, because another try doesn't fix it.

### A computer that's missing

The server refuses the reports of a second computer [with a name that's taken](../../engineering/faults/worker-name-in-use.md), so that computer never shows up here. The list's answer doesn't say so. Under the rows, one line says where to look if a computer is missing.
