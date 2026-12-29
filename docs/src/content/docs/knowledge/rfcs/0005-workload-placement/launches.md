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

The request is the same as one through the API. The call ends when the launch has ended, and returns its result. That can take hours, and the server can restart meanwhile.

## The request

A launch request embeds a workload spec, as a Kubernetes Job embeds the template of its pod. The launch has the fields about the agent, and `workload` says what it runs in:

```json
{
  "harness": "claude",
  "llm_profile": "PROVIDER:NAME",
  "prompt": "Fix the failing test.",
  "time_limit": "1h",
  "workload": {
    "resources": {"vcpus": 4, "memory": "8GiB"},
    "worker_selector": {"os": "macos"},
    "priority": "normal",
    "containers": [{"name": "main", "image": "ghcr.io/example/agent@sha256:DIGEST"}]
  }
}
```

- **`workload` is the same spec as for any other workload.** A caller can leave it out. The agents layer fills in the rest from the agent profile, such as the type, the user, and the security settings.
- **A caller can't set what the profile decides.** The first version accepts only the fields in this example, and refuses every other field of `workload`.
- **Another try is a new launch.** The `backoffLimit` of a Job has no counterpart here.

| Field on `main` | Here |
| --- | --- |
| `worker` in the request | Goes |
| `worker` in the result | Stays. It says where the agent ran, like `nodeName` of a pod |
| `image_digest` | The `image` of the main container. Without it, afakt's image with the harnesses |
| `time_limit_seconds` | `time_limit`, with the unit in the value as in the workload spec |
| `harness`, `llm_profile`, `prompt` | Stay |

## Who runs what

| Program | Runs in Temporal |
| --- | --- |
| `afakt-server`, on a task queue of its own | The workflows that don't run a workload themselves, with their activities. That includes the factory's workflows, scheduled work, and the agent dispatcher |
| `afakt-worker`, on the task queue of its computer | The workflows that run a workload on this computer, with their activities. For an agent, that's the agent launcher. A workload without an agent has a workflow of its own |

**An `afakt-worker` serves workloads,** and an agent launch is something that runs on top of one. With or without an agent, the workload waits in the same list. The worker claims and boots it in the same way, and gives the room back afterwards. The part that waits for a place is always in the server, because until then there's no worker.

The server's part is a Temporal worker, but not an [`afakt-worker`](../../terms/afakt-worker.md). It never boots a virtual machine, and doesn't register or count as a place for workloads.

## The call

`ExecuteAgentLaunch` starts the [agent dispatcher](../../terms/agent-dispatcher.md) as a child workflow. From there, everything is the same as for a request through the API:

1. **Check:** the dispatcher's first activity accepts or refuses the request, with the function that the API uses too. If no worker could ever run it, the launch ends as `refused` with `no-worker-fits`.
2. **Wait:** it waits in the same list, in the same order.
3. **Start:** on the chosen worker, it starts the launcher as a child workflow of its own.
4. **Return:** the dispatcher ends after the launcher, and its caller gets the result from it. That doesn't depend on an event.

The result has the ID of the launch and its outcome with the reason. It refers to the patch and the drafts. Prompts, inputs, and drafts stay in the object store, because Temporal limits the size of what a workflow passes on. The calling workflow checks a draft before it uses it.

**The same call never starts two agents.** The ID of the dispatcher comes from the calling workflow, the name of the step, and the number of the try. If Temporal repeats something after a restart, it finds the launch that's already there. A [work key](../../terms/work-key.md) covers the other case, in which two callers want the same work.

## Failures

| What happens | What the calling workflow gets or does |
| --- | --- |
| The agent fails, or runs out of time | A result with that outcome, and not an error. The code of the workflow says whether to try again, and that's a new launch with the next number |
| The dispatcher refuses the request | A result with `refused` and the reason |
| Somebody stops the launch | A result with `cancelled` |
| The worker stops reporting after the claim | The call keeps waiting, and the launch shows as unreachable. Only a person can end it. No time limit of the calling workflow starts a second agent meanwhile |
| Somebody cancels the calling workflow | Its launch stops too. If it still waits, it leaves the list. If it runs, the worker stops the workload and cleans up, and the calling workflow ends after that |
| The calling workflow ends in another way, for example with an error | The launch goes on, and people can still read its result (proposed). Otherwise, an agent could lose hours of work because of a mistake in a workflow |
| The server restarts | The workflows go on where they were. The agent didn't notice |

A calling workflow with a long history has to wait for its open launches before it starts over with an empty one (`ContinueAsNew`). Otherwise it loses the connection to its child.

## Why not one long activity

An activity could send the request to the API and wait for the end. But the dispatcher already follows the launch. The activity would only be a second observer, and it needs a heartbeat and a time limit for that. It also needs code of its own to cancel the launch. If it timed out, the agent could still be running, and a second try could start another one.
