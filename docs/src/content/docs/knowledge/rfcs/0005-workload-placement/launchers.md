---
type: RFC Page
title: What workloads offer to launchers
description: The operations with which agent launches, and anything else on top of workloads, run and follow a workload.
x-afakt-id: 01maztd18nfb1t1acpxa06sqd5
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T02:55:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-29T02:55:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, agents, server]
sidebar: {label: What workloads offer, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# What workloads offer to launchers

A launcher is code that runs workloads for a purpose of its own. The agents layer is one, because each agent launch runs a workload. A workflow that runs tests every night would be another. The workloads layer offers every operation that a launcher needs, and doesn't know who uses it.

**If a launcher needs something that's missing here, the workloads layer gets a general operation for it.** That operation is open to every launcher, without special cases for one of them. In return, launchers don't talk to a worker or a virtual machine directly.

## Start a workload and wait for it

```go
run, err := StartWorkload(ctx, "test", spec)
// run.ID is the workload's ID.
end, err := run.Wait(ctx)
```

1. **`StartWorkload`** first runs an activity that checks the spec and stores the workload with its ID. Then it starts the workload dispatcher as a child workflow with that ID. It returns the ID at once, even if the workload waits for hours afterwards. If Temporal repeats the activity, it finds the same workload by the calling workflow and the name of the step.
2. **`Wait`** returns when the workload has ended, even if that takes days.

`ExecuteWorkload` does both in one call, for a workflow that doesn't need the ID meanwhile. Outside a workflow, `POST /workloads` does the same as `StartWorkload`. With the ID, a launcher can use every operation in the table while the workload waits or runs.

**The input and output never go through a workflow.** Temporal keeps everything that a workflow passes on in its history, and limits the size. Code in the server that isn't part of a workflow reads and writes the streams. The workflow only knows the ID.

## Operations

| Task of a launcher | Operation of the workloads layer | State |
| --- | --- | --- |
| Run something, and say what it needs | The [workload spec](../../engineering/architecture/workloads/model.md#the-specification), with image, command, user, variables, network rules, and size | Local workloads on `main` have a part of it |
| Find out before the start that no worker can run it | The [check](placement.md#a-request-that-fits-nowhere) against all registered workers | New |
| Decide when it may start | `priority`, and a [hold](#a-hold) that the launcher sets and releases | New |
| Give it files | Files with their paths, which are there before the main process starts. The spec only refers to them | Designed as `run_files`, for launches only |
| Give its main process an input that's complete before the start | A reference in the spec to stored content. The worker passes it to the process and closes the input | New. On `main`, the prompt goes to the worker through Temporal |
| Talk to its main process | A stream with input and output, [`attach`](../../engineering/architecture/workloads/command-execution.md). It can close the input, and continue after a lost connection. A launcher can also keep the input to itself, and then everybody else only reads | Designed. On `main`, only the worker has it |
| Read the output later | The stored log of the main process, also after the end of the workload | Designed |
| Follow it, for example until the main process runs | State and [conditions](../../engineering/architecture/workloads/model.md#status), such as `Placed` with its reason | Designed, `Placed` is new |
| Limit its time | `active_deadline` | Designed |
| Stop it | `stop`, or a cancellation of the call. Both end only when nothing of the workload runs anymore | Designed |
| Learn how it ended | The outcome, with the exit code or the reason why there's none | Local workloads on `main` have the exit code |
| Continue with the same files | `start` of an ended workload, with a new command if necessary | Designed, the new command is new |
| Give it access to models | An LLM profile, fixed at the creation | On `main` |
| Know which workload sent a request | The proof of the workload and its boot on each stream to the server | Designed |
| See it in a trace of its own | A trace context at the creation | Designed |

The workspace, its patch, and the files in `/output` come from the workspaces layer. It doesn't depend on agents either.

## A hold

Only a workload without a reservation can be on hold. The scheduler skips it, and it keeps its age. If the workload already has a reservation, the operation fails with `already-placed`, and the launcher can use `stop` instead. The scheduler and the hold change the same row in the database, so they can't both succeed.

## Use by agent launches

- **A headless launch** stores the prompt, and its spec refers to that as the input. The workload can then start hours later without a connection to the launcher. An activity of the agents layer reads the stored output at the end.
- **A launch over the Agent Client Protocol (ACP)** opens the stream once the main process runs. The owner of the session in the server is the client, and the workloads layer only passes on bytes.
- **A model account at its limit** is a hold on the workload. Only the agents layer knows the reason, so it shows that at the launch.
- **Tool calls and model requests** come with the proof of the workload. The server finds the launch in the records of the agents layer.
