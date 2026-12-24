---
type: Fault
title: The server hangs
description: The server's process is still there but doesn't answer, so commands and agents wait for it.
x-afakt-id: 01mamyhpqzegx8sapkzyj1dkyn
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:20:00Z"
x-afakt-fault-step: run
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/bootstrap/watchdog/watchdog_test.go#TestHang"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/bootstrap/watchdog/watchdog.go
    names: [Run, look]
  - file: internal/adapter/outbound/llmlink/client.go
    names: [New, Send]
  - file: internal/adapter/inbound/llmproxy/serve.go
    names: [forward]
---

# The server hangs

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 2 | 2 | 4 | Reproduced | Stand in |

The server's process runs, but it doesn't answer anymore. Unlike after a [crash](server-crash.md), its sockets still accept connections, so nothing fails right away.

## Effect

The API doesn't answer. Once agents run, their model requests wait too, and an agent can lose an hour that way. Severity is 2, because work stops until a person restarts the server, without a loss.

## Cause

A bug that blocks the server, or someone who pauses its process with a signal or a debugger. Reproduced at `00763aa28` by pausing `afakt server start`. Nobody has seen a running server hang, so probability is a guess.

## Prevention

None.

## Detection

A request to `/healthz` doesn't end. A second `afakt server start` fails with `server-already-running`.

Agents don't notice for a long time. A test paused the server's own code for 10 minutes, with Claude Code 2.1.330 on the other side:

- **A request that waits for its answer** ended after 6 minutes, because the program has a limit of its own. After that, it sends the request again, as with [a provider that doesn't answer](provider-unreachable.md). That can take more than an hour.
- **An answer that had begun** ended after 5 minutes without a new piece.

In both cases, the program's output says only that it's trying again.

## Handling

### What afakt does

Nothing. The supervisor passes a request on and waits for the server without a limit. `afakt-watchdog` can tell that a server hangs, but nothing starts it yet.

Once the server goes on, so do the agents that haven't given up.

### What to do

End the process, and then start the server again. The answer of `/healthz` has its number while the server works, and `lsof` finds it afterward:

```sh
lsof -t -sTCP:LISTEN -i TCP:8080
```

Try `kill` with that number first. A paused process doesn't react to it, so use `kill -9` if the process is still there after 10 seconds. That ends the jobs in the built-in Temporal. Workloads keep running. The next server replaces the [old socket files](socket-left-behind.md).

### Not built yet

The plan is that `afakt-watchdog` checks the server every 15 seconds, and restarts it after three misses in a row. Nobody has decided how long the supervisor should wait for the server.
