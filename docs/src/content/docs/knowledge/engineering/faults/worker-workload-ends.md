---
type: Fault
title: A worker's workload ends by itself
description: The virtual machine of an agent launch ends before the agent has finished.
x-afakt-id: 01mafn09x3e70rm56pkqh2yyt5
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T04:03:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: read-in-code
x-afakt-tests: []
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
  can-cause: [agent-result-incomplete.md]
x-afakt-code:
  - file: internal/app/workload/agent.go
    names: [Launch, logError, conclude]
  - file: internal/app/workload/attend.go
    names: [AttendHeadless]
  - file: internal/workflow/activities/agent.go
    names: [checkRemoval]
  - file: internal/adapter/outbound/vmprovider/provider.go
    names: [reap, removeFiles]
---

# A worker's workload ends by itself

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 4 | 2 | 8, critical | Read in code | No |

A named worker starts a virtual machine for each agent launch. That machine can end before the agent has finished.

## Effect

The agent's run stops, and afakt deletes its files. The caller gets only the output that had already arrived. Severity is 4, because people lose the agent's work, and someone has to repeat the run.

## Cause

The supervisor [crashed](supervisor-crash.md), [the connection to the guest broke](guest-connection-breaks.md), or the guest's kernel crashed. This comes from reading the code. Probability is 2, a guess.

A restart of the Mac also ends the worker, so then [the worker is unavailable](remote-worker-unavailable.md).

## Prevention

None.

## Detection

A read of the launch's result shows the outcome `lost`, the reason `exit-unknown`, and no exit status. [Other causes](agent-result-incomplete.md) give the same reason, and the result doesn't say why the machine ended.

Look in the log. The worker writes `agent launch ended with an error` under the launch ID, and the error in that entry has `the workload ended:` and a reason if the supervisor recorded one before it stopped. After a killed supervisor, it can say only `the connection to the guest was lost`.

If the worker can't confirm that the workload is gone, the reason is `exit-unknown-workload-may-still-run`. Its log then has `agent workload remains after launch` or `agent workload removal could not be confirmed`, with the workload's ID.

If the machine ends before the agent starts, the reason is `workload-not-started`. In that case, the worker logs `agent workload didn't start`, with the cause.

## Handling

### What afakt does

The worker returns the result and deletes the workload with its files. It doesn't start the launch again.

### What to do

1. [Read the launch's result](../../../manual/reference/commands/afakt/afakt-server-start.1.md#read-the-result-of-a-launch), and save any output that you need.
2. If the reason ends in `-workload-may-still-run`, look for the workload's ID with `afakt workload list --local` on the worker's computer. If it's there, [copy the files that you need](main-process-ends-first.md#what-to-do) first. The next launch or `run` on that computer can delete them, and so does `afakt workload delete --local ID`. You can't undo that. Then run `delete`.
3. Send the launch again if you still want the work. The agent may have done part of it already.

### Not built yet

The plan is a record for each workload in the server's database. It [changes to `lost`](../architecture/workloads/lifecycle.md#lost) when the workload ends by itself, and the files stay until somebody deletes the workload.
