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

- **`workload` is the same spec as for any other workload.** A caller can leave it out. The agents layer fills in the rest from the agent profile, such as the user and the security settings. A selector from the profile adds to the caller's.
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
| `afakt-server`, on a task queue of its own | The agent dispatcher, the workload dispatcher, and every other workflow that doesn't run a workload itself, such as the factory's workflows and scheduled work |
| `afakt-worker`, on the task queue of its computer | Only the workload runner |

**An `afakt-worker` serves workloads,** and doesn't know whether there's an agent in one. Waiting always happens in the server. Until the scheduler has picked one, there's no worker.

Although the server's part is a Temporal worker, it isn't an [`afakt-worker`](../../terms/afakt-worker.md). It never boots a virtual machine, and doesn't register or count as a place for workloads.

## A launch on top of a workload

| Agents layer (server) | Workloads layer (server and worker) |
| --- | --- |
| Checks the [work key](../../terms/work-key.md), the model account, and the agent profile | Checks that a registered worker could ever run the spec |
| Writes the spec, with the command of the harness and the LLM profile. The launch's `time_limit` becomes `active_deadline` | Applies the spec without knowing the reason for it |
| Stores the prompt, which the spec names as the input, and supplies the files for [the run's folders](../../engineering/architecture/agents/execution.md#the-runs-folders) | Passes both on as bytes |
| Reads the output with the adapter of the harness | Stores the output as bytes, and sends it to the server |
| Decides the launch's outcome | Says how the workload ended |

**The launch points to its workload, and nothing points back.** To read the output or stop the workload, the agents layer uses the [operations that every launcher has](launchers.md).

**The adapters of the harnesses belong to the agents layer, wherever that runs.** For launches through the server, that's the server. A local launch without a server has them in the `afakt` command, on top of the same local workloads as `afakt workload run --local`.

On `main`, `RunHarness` does both sides on the worker. [The order of work](steps.md#what-happens-to-runharness) says where each part goes. With the split, a new harness doesn't need a new worker, as [agent execution](../../engineering/architecture/agents/execution.md#workers-on-linux) already requires.

## The call

`ExecuteAgentLaunch` starts the [agent dispatcher](../../terms/agent-dispatcher.md) as a child workflow. From there, everything is the same as for a request through the API:

1. **Check:** the first activity accepts or refuses the request, with the function that the API uses too. If the workloads layer says `no-worker-fits`, the launch ends as `refused` with that reason.
2. **Run:** the agent dispatcher calls [`StartWorkload`](launchers.md#start-a-workload-and-wait-for-it) with the spec, which starts the workload dispatcher as a child workflow. It records the workload's ID with the launch, and waits for the end. The workload waits in the same list as all others, and the launch shows as `queued` until it has a place.
3. **Return:** after the workload's end, the agent dispatcher makes the launch's result from its output. It stores the result and returns it, which doesn't depend on an event.

The result has the ID of the launch and its outcome with the reason. It refers to the patch and the drafts. Prompts, inputs, and drafts stay in the object store, because Temporal limits the size of what a workflow passes on. The calling workflow checks a draft before it uses it.

**The same call never starts two agents.** The ID of the agent dispatcher comes from the calling workflow, the name of the step, and the number of the try. If Temporal repeats something after a restart, it finds the launch that's already there. A [work key](../../terms/work-key.md) covers the other case, in which two callers want the same work.

## Failures

| What happens | What the calling workflow gets or does |
| --- | --- |
| The agent fails, or runs out of time | A result with that outcome, and not an error. The code of the workflow says whether to try again, and that's a new launch with the next number |
| The agent dispatcher refuses the request | A result with `refused` and the reason |
| Somebody stops the launch | A result with `cancelled` |
| The worker stops reporting after the claim | The call keeps waiting, and the launch shows as unreachable. Only a person can end it. No time limit of the calling workflow starts a second agent meanwhile |
| Somebody cancels the calling workflow | Its launch stops too. If it still waits, it leaves the list. If it runs, the agent dispatcher cancels the workload dispatcher, and the worker stops the workload and cleans up. The calling workflow ends after that |
| The calling workflow ends in another way, for example with an error | The launch goes on ([open question](index.md#open-question)), and its result stays with the launch. [The next section](#a-failed-calling-workflow) says how |
| The server restarts | The workflows go on where they were. The agent didn't notice |

### A failed calling workflow

Nothing of the agent runs inside the workflow that started it. Each of these is a workflow of its own in Temporal, with its own history:

1. The calling workflow, in the server.
2. The agent dispatcher and the workload dispatcher, in the server.
3. The workload runner, on the worker. It looks after the virtual machine with the agent.

If the first one fails, the others don't need it. By default, Temporal would still end them, because it terminates the children of a workflow that ends. `ExecuteAgentLaunch` and `StartWorkload` set the parent close policy `ABANDON` instead, so the children go on. The agent dispatcher stores the result with the launch as usual.

- **Only the connection ends.** Nobody waits for the result anymore. A person can read it, or stop the launch. In the first version, a new run of the workflow doesn't pick it up by itself.
- **A cancellation still arrives.** The policy only covers the end of a workflow. When somebody cancels one, its code passes that on to its launch and waits for the end. But if somebody terminates it, none of its code runs, and the launch goes on.
- **A crash isn't a failure.** After a restart of the server, the calling workflow goes on from its history. After a panic in its code, Temporal tries that step again until a fixed version runs. A workflow only fails when its code returns an error, or when its time runs out.

### Long histories

A calling workflow with a long history has to wait for its open launches before it starts over with an empty one (`ContinueAsNew`). Otherwise it loses the connection to its child.

## Why not one long activity

An activity could send the request to the API and wait for the end. But the agent dispatcher already follows the launch. The activity would only be a second observer. For that, it needs a heartbeat, a time limit, and code of its own to cancel the launch. If it timed out, the agent could still be running, and a second try could start another one.
