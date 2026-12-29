---
type: Fault
title: Another program uses the worker's port
description: The worker can't listen on the port of its health checks, so it ends.
x-afakt-id: 01maymbndde6frer4qb6tm3nja
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-28T15:30:00Z"
x-afakt-fault-step: listen
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/bootstrap/worker/worker_internal_test.go#TestRunUnnamed"
    shows: real-service
x-afakt-relations:
  handled-by: [../../../../../systems/worker.yaml]
  can-cause: [remote-worker-unavailable.md]
x-afakt-code:
  - file: internal/adapter/inbound/httpapi/health.go
    names: [Serve]
  - file: internal/bootstrap/worker/worker.go
    names: [run]
  - file: internal/adapter/inbound/temporalworker/worker.go
    names: [poll]
---

# Another program uses the worker's port

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Worker](../../../../../systems/worker.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Real service |

By default, a worker listens on port 8081 of `127.0.0.1` for health checks. If it can't, it ends.

## Effect

The worker doesn't run, and the other program isn't affected. Launches for a named worker stay in its queue, and [fail if it stays away too long](remote-worker-unavailable.md). Severity is 2, because a person has to choose another port or stop the other program.

## Cause

Something else listens on the port:

- **Another program,** or a second worker on the same computer.
- **A server on the same computer,** if both get their port from the same place. The key `port` in a configuration file and `AFAKT_SERVER_PORT` set the port of the worker too.

A port that your account can't use ends the worker the same way. On Linux, port 80 gives `bind: permission denied`.

Probability is 3, a guess, as for [the server's port](server-port-taken.md), because 8081 is a common choice.

Reproduced on Linux at `f4a7102c8` with the real program, temporary folders, and a worker without a name. The taken port came from each of `--port`, the key `port`, `AFAKT_SERVER_PORT`, and the default. Port 80 showed the refusal without another program.

Only a named worker on a Mac polls Temporal. For that case, a temporary test ran the worker's own code against a taken port, with the platform set to a Mac's. It used the built-in Temporal with a launch in the queue.

## Prevention

None.

## Detection

The worker exits with `worker: listen on port`, the port, and the system's reason, which is `bind: address already in use` for a taken port and `bind: permission denied` for a port that the account can't use. With the default port, the line has `worker: listen on port 8081: listen tcp4 127.0.0.1:8081`. It leaves out which program has the port.

A named worker on a Mac waits for [its earlier workload](remote-worker-unavailable.md#detection) and starts polling Temporal. Then it opens the port while it checks its ID and reports to the server. On Linux, it doesn't poll. Either can appear in the log before the error.

On a Mac, a program that listens on all addresses may not stop the worker, as [for the server](server-port-taken.md#effect). Nobody has tried this with the worker.

## Handling

### What afakt does

The worker exits with status 1. It doesn't try another port.

A named worker polls for some milliseconds before it ends. The launch remained in the queue in all ten trials, although the code allows the worker to take one in that time. Nobody has seen what happens then.

### What to do

1. Find the program. On a Mac or Linux, run `lsof -nP -iTCP:8081 -sTCP:LISTEN`, with the port from the error.
2. If it's a worker of yours that works, use that one. Before you stop a worker, [check it for a running launch](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#before-you-restart-a-worker). Save the launch's files, and wait until it ends.
3. Otherwise, stop that program, or start the worker again with a free port in `--port`. Keep its name and its Temporal flags. `--port` wins over `AFAKT_SERVER_PORT` and over the key `port`.
4. For a launch that waited, [read its result](../../../manual/reference/commands/afakt/afakt-server-start.1.md#read-the-result-of-a-launch) before you send the request again.

### Not built yet

Nobody has decided whether a named worker should open the port before it polls, or whether the error should name `--port`.
