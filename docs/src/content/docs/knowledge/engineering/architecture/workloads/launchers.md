---
type: Architecture
title: What workloads offer to launchers
description: The operations with which code on top of workloads, such as the agents layer, starts, follows, and stops a workload. Covers the calls for workflows, content that's too large for a workflow, and the hold.
x-afakt-id: 01mazybem1eyg87kxj2grt1xnz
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
sidebar: {order: 2.6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# What workloads offer to launchers

A launcher is code that runs workloads for a purpose of its own. The agents layer is one, because each agent launch runs a workload. A workflow that runs tests every night would be another. The workloads layer offers every operation that a launcher needs, and doesn't know who uses it.

**If a launcher needs something that's missing here, the workloads layer gets a general operation for it.** That operation is open to every launcher, without special cases for one of them. In return, launchers don't talk to a worker or a virtual machine directly.

## Start a workload and wait for it

```go
run, err := StartWorkload(ctx, "test", spec, OnHold())
// run.WorkloadID and run.InstanceID
err = run.Release(ctx)
running, err := run.WaitRunning(ctx) // false: it ended before the main process started
end, err := run.Wait(ctx)
```

1. **`StartWorkload`** first runs an activity that checks the spec. In one transaction, it stores the workload with its ID and the [row of its first instance](scheduling.md#the-placement-states-of-an-instance), which is on hold if the launcher asked for that. Then it starts the [workload dispatcher](scheduling.md#who-starts-each-workflow) of that instance as a child workflow, and waits until Temporal confirms it. Both IDs come back at once, even if the workload waits for hours afterwards. They also come back if [the server has already started](scheduling.md#who-starts-each-workflow) that dispatcher. The hold stays in every case.
2. **`Release`** is only necessary after a start on hold. The scheduler skips the workload until then.
3. **`WaitRunning`** returns once the main process has started, also if it's over by now. If the instance ends without it, the call says so, and `Wait` has the reason.
4. **`Wait`** returns when the server has the instance's outcome, even if that takes days. With [`output`](input-output.md#when-afakt-collects-it) in the spec, it also waits until the server has that, or knows that it's lost. It doesn't wait for a [cleanup that the worker can't confirm](scheduling.md#the-end-of-an-instance).

**Another call makes a new instance of a launcher's own workload.** It takes the workload's ID instead of a spec, and is open to the [owner's layer](instances.md#owners) alone. The new instance gets the workload's spec as [Effect of a change](instances.md#effect-of-a-change) says. The result is a new instance with an ID of its own. A repeated call finds the same instance, because each call has a key. The server looks for the key before it checks the spec, and returns the IDs also if that instance has already ended. Callers can pass one. Otherwise, it comes from the calling workflow, the run of that workflow, and the name of the step. A launcher that keeps records of its own takes the key from its record. Another workflow can then go on in its place, and still finds the workload.

`ExecuteWorkload` starts without a hold and waits, for a workflow that doesn't need the ID meanwhile. Outside a workflow, `POST /workloads` does the same as `StartWorkload`. With the ID, a launcher can use every operation in the table while the workload waits or runs.

**The workload goes on if the calling workflow ends,** because the call sets the parent close policy `ABANDON`.

**A cancellation works at every point, and it does end the workload.** `StartWorkload` finishes its short creation first, so the caller always has the IDs. The call then marks the instance as stopped, and waits until the workload has ended. For that, it uses a context that the cancellation doesn't affect (`workflow.NewDisconnectedContext`). The child starts in such a context too, because `ABANDON` covers only the parent's end, and not its cancellation. `Release` checks the mark, so a stopped instance never gets a worker.

## Content stays out of workflows

Inputs, files, and outputs never go through a workflow. Temporal keeps everything that a workflow gets or passes on in its history, and it limits the size, so a prompt would stay there as long as the history does and nobody could delete it alone. The server's store gets the content first. The workflow passes on a reference with its ID, size, and digest.

- **Whoever has the content stores it first.** For a request through the API, that's the API server. In a workflow, it's the activity that makes the content.
- **Stored content never changes.** The worker compares the digest before it passes the content on.
- **Outputs work the same way.** The worker sends them to the server while the process runs, and the end of the instance refers to them.

**A lost part of an output is never silent.** The stored output says up to which position it's complete. It also says whether something is missing, for example because the output was larger than the workload's limit. A launcher that looks for a result can then tell whether there was none or whether it's gone.

## Operations

| Task of a launcher | Operation of the workloads layer | State |
| --- | --- | --- |
| Run something, and say what it needs | The [workload spec](spec/index.md), with image, command, user, variables, network rules, and size | Local workloads on `main` have a part of it |
| Find out before the start that no worker can run it | The [check](scheduling.md#a-spec-that-fits-nowhere) against all registered workers | New |
| Decide when it may start | `priority`, and a [hold](#a-hold) that the launcher sets and releases. A launcher in the server can also pass on the age of its own record, so a second workload for the same work keeps its place in the queue. The API doesn't have that option | New |
| Give it files, such as the settings of its program | [`files`](spec/volumes.md#files-of-a-launcher) with path, owner, and a reference to the content. The guest writes them before each start of the main process | New |
| Give its main process its standard input, complete before it starts | `stdinContent`, a reference in the spec. The worker passes the content to the process and closes the input | New. The server stores an input, and nothing reads one yet. On `main`, the prompt goes to the worker through Temporal |
| Talk to its main process | A stream with input and output, [`attach`](command-execution.md). It can close the input, and continue after a lost connection. A lost connection never closes the input by itself. A launcher can also keep the input to itself, and then everybody else only reads. A new owner of the input shuts out the one before | Designed. On `main`, only the worker has it |
| Read the output later | The stored output of the main process, also after the end | Designed. The server takes the output from a worker and returns it, and no worker sends it yet |
| Find an instance that an earlier try made | A lookup by the key of the creation, which only reads | New |
| Follow it, for example until the main process runs | `WaitRunning`, state and [conditions](model.md#status), such as `Placed` with its reason | Designed, the reason is new |
| Limit its time | `activeDeadline`, from the claim on. The supervisor enforces it, and a restart of the worker doesn't change it | Designed |
| Stop it | `stop`, or a cancellation of the call. Both end only when nothing of the workload runs anymore. If its worker is silent, a person can [end it by force](scheduling.md#commands-for-workers) | Designed |
| Learn how it ended | The [end of the instance](scheduling.md#the-end-of-an-instance), with the exit code or the reason why there's none | Local workloads on `main` have the exit code |
| Keep others out while it works | [Exclusive use](#exclusive-use), set for one instance | New |
| Continue with the same files | A call for a [new instance](#start-a-workload-and-wait-for-it) of its own workload | Designed |
| Give it access to models | `llmProfile`, fixed at the creation of a one-off workload. For a task or conversation, the server [picks one](../agents/tasks-and-conversations.md#llm-profiles) for each instance | On `main`, nobody can change the profile after the creation |
| Know which workload sent a request | The proof of the workload and its boot on each stream to the server | Designed |
| See it in a trace of its own | A trace context at the creation | Designed |

The workspace and its patch or the archive of its files come from the workspaces layer. It doesn't depend on agents either. [Output](input-output.md#output) is part of the workload itself.

## A hold

A launcher can start a workload on hold, or set a hold later while no worker has claimed it. The scheduler skips the workload, which keeps its age. If it already has a reservation, the hold [withdraws](scheduling.md#the-placement-states-of-an-instance) that first. After a claim, a hold fails with `already-started`, and `stop` is the way out. The claim and the hold change the same row in the database, so only one of them succeeds.

**An instance can have more than one hold.** Each has an ID, and `Release` takes that ID. Only the release of the last one lets the instance go on. For example, a launcher may still be writing its records when the account reaches its limit. If a release arrives twice, it doesn't lift another hold. Until the claim, launchers can add one in every state, also after a withdrawal.

**Starting on hold is for launchers with records of their own.** With the workload's ID, they write their records, and only then release the hold. That way, the records exist before the workload runs. For example, a model request could otherwise arrive before the agents layer knows which agent sent it.

People can get a text with the hold. The workload shows it as the reason why it waits, and the workloads layer does nothing else with it.

## Exclusive use

A launcher can start a workload for its use alone. Until that instance has ended, `exec`, `shell`, `debug`, and `stop` from anybody else fail with `workload-busy`. With `--force`, they work anyway, and the record of the command says so. Everybody can still read, with `attach` without input, `logs`, and `view`.

The agents layer uses this for every launch, because a command from a person would change the same files as the agent, and its network traffic would count as the agent's. The workloads layer only knows that somebody uses the workload alone, and shows the launcher's text about it.

**This protects against mistakes.** It isn't a security boundary. Policy decides who may use `--force`. Terminating a workload always works, so nobody can keep one alive this way.
