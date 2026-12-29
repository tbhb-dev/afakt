---
type: RFC Page
title: Launches from workflows
description: How a workflow starts an agent and gets its result, and which Temporal worker runs what.
x-afakt-id: 01mazqsatbfzma5my2xtc1zgeq
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T01:49:08Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-29T01:49:08Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, agents, server]
sidebar: {label: Launches from workflows, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Launches from workflows

Most launches won't come from a person. A workflow starts them, for example one that has an issue built, then reviewed, and then merged. For that workflow, a launch is one call:

```go
build, err := ExecuteAgentLaunch(ctx, "build", request)
```

The request has the same fields as one through the API, with the [needs](placement.md#needs-of-a-workload) of its workload. The call ends when the launch has ended, and returns its result. In between, hours can pass, or a restart of the server.

## Who runs what

| Program | Runs in Temporal |
| --- | --- |
| `afakt-server`, on a task queue of its own | All other workflows, with their activities. That includes the factory's workflows, scheduled work, and the agent dispatcher |
| `afakt-worker`, on the task queue of its computer | The agent launcher and its activities. Workloads without an agent run here too, because they need the same virtual machines |

The server's part is a Temporal worker, but not an [`afakt-worker`](../../terms/afakt-worker.md). It never boots a virtual machine, and doesn't register or count as a place for workloads.

## The call

`ExecuteAgentLaunch` starts the [agent dispatcher](../../terms/agent-dispatcher.md) as a child workflow. From there, everything is the same as for a request through the API:

1. **The check.** The dispatcher's first activity accepts or refuses the request, with the function that the API uses too. If no worker could ever run it, the launch ends as `refused` with `no-worker-fits`.
2. **The place.** The dispatcher waits in the same list, in the same order.
3. **The run.** It starts the launcher on the chosen worker, as a child workflow of its own.
4. **The result.** The dispatcher stays open until the launcher has ended, and returns the result to its caller. No event has to arrive for that.

The result has the launch's ID, its outcome with the reason, and references to its patch and drafts. Prompts, inputs, and drafts stay in the object store, because Temporal limits the size of what a workflow passes on. The calling workflow checks a draft before it uses it.

**The same call never starts two agents.** The ID of the dispatcher comes from the calling workflow, the name of the step, and the number of the try. If Temporal repeats something after a restart, it finds the launch that's already there. A [work key](../../terms/work-key.md) covers the other case, in which two callers want the same work.

## Failures

| What happens | What the calling workflow gets or does |
| --- | --- |
| The agent fails, or runs out of time | A result with that outcome, and not an error. Nothing tries again by itself. The workflow decides, and another try is a new launch with the next number |
| The request is refused | A result with `refused` and the reason |
| Somebody stops the launch | A result with `cancelled` |
| The worker goes silent after the claim | The call keeps waiting, and the launch shows as unreachable. Only a person can end it. No time limit of the calling workflow starts a second agent meanwhile |
| Somebody cancels the calling workflow | Its launch stops too. If it still waits, it leaves the list. If it runs, the worker stops the workload and cleans up, and the calling workflow ends after that |
| The calling workflow ends in another way, for example with an error | The launch goes on, and its result stays readable (proposed). Otherwise, an agent could lose hours of work because of a mistake in a workflow |
| The server restarts | The workflows go on where they were. The agent didn't notice |

While a launch is open, the calling workflow can't start over with an empty history (`ContinueAsNew`), because it would lose the connection to its child.

## Why not one long activity

An activity could send the request to the API and wait for the end. But the dispatcher already follows the launch. The activity would be a second observer, with its own heartbeat, time limit, and way to pass on a cancellation. If it timed out, the agent could still be running, and a second try could start another one.
