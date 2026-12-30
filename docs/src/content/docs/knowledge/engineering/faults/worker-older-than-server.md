---
type: Fault
title: A worker is older than the server
description: A worker can't run a launch with a field that it doesn't know, and an earlier worker drops the field.
x-afakt-id: 01mb02zsqnf5n9p49fe0ssaemf
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:06:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/inbound/temporalworker/servertest/unknown_test.go#TestAgentUnknownField"
    shows: stand-in
  - test: "internal/domain/agent/launch_test.go#TestLaunchUnknownField"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
x-afakt-code:
  - file: internal/domain/agent/launch.go
    names: [UnmarshalJSON, unknownField, Validate]
  - file: internal/workflow/agent.go
    names: [AgentLauncher]
  - file: internal/workflow/activities/agent.go
    names: [RunHarness]
---

# A worker is older than the server

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Stand in |

The server puts an agent launch into Temporal, and a worker on another Mac can run another version of afakt. A newer server can send a field that the worker doesn't know.

## Effect

The launch doesn't run, and somebody has to update the worker and send the request again. A worker from before afakt refused unknown fields is worse. It drops them. The agent can then run with the harness's default model and effort, or without the command list. The result can look right. Severity is 3, because somebody may have to repeat the run.

## Cause

Someone updates the server before a worker, or goes back to an earlier version on a worker alone. Probability is 2, a guess.

A test with the built-in Temporal and a stand-in for the workload reproduced the refusal in the change that added it, for a launch with a made-up field. The test also covers unknown fields in the settings and in a command entry. That a worker from before it drops a field comes from reading the code.

Reports have values of the server's API too. If only one side has the change to `CamelCase` values, such as `True` for `true`, each report gets status 400 and `InvalidRequest`, and that worker never shows as ready. Update the server and all workers together.

## Prevention

None. The server doesn't check a worker's version when it takes a launch. Update the workers before the server. To go back, change the server first.

## Detection

A refused launch is `Failed` with `InvalidLaunch`, and `stderr` in [its result](../../../manual/reference/commands/afakt/afakt-server-start.1.md#read-the-result-of-a-launch) has `invalid agent launch: unknown field`, followed by the field's name. afakt doesn't notice a worker that drops a field.

## Handling

### What afakt does

A worker refuses such a launch before it starts a workload, both in the workflow and in the activity, and doesn't try it again.

### What to do

Update the worker to the server's version, and send the request again.

### Not built yet

The server compares its version with each worker's in [the list of workers](../../../manual/reference/commands/afakt/afakt-worker-list.1.md), but it doesn't refuse a launch because of a difference.
