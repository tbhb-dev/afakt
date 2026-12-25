---
type: Fault
title: The server runs without its socket for model requests
description: Agents can't get to a server that runs and says that it's ready, because the socket for their requests is missing.
x-afakt-id: 01mamyhpqmeyft348qzgd1yk34
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:16:24Z"
x-afakt-fault-step: listen
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/bootstrap/server/models_internal_test.go#TestNoModels"
    shows: stand-in
  - test: "internal/bootstrap/workload/models_internal_test.go#TestRefusedSockets"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/bootstrap/server/models.go
    names: [startModels, listenModels]
  - file: internal/bootstrap/workload/models.go
    names: [connect, ConnectModel]
  - file: internal/adapter/inbound/llmproxy/errors.go
    names: [refuseSend]
---

# The server runs without its socket for model requests

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 2 | 2 | 4 | Reproduced | Stand in |

On a Mac, the server takes the model requests of workloads on a socket of its own, `link.sock`. The server can start without it, or lose the file while it runs.

## Effect

Every agent fails as if [the server were away](server-away-during-request.md), while the API works. That hides the cause. Severity is 2, because work stops until a person finds out.

## Cause

- **Something deletes the file,** such as a cleaning program. Reproduced at `00763aa28` with `afakt server start`.
- **The path is too long.** Go refuses a socket's path of more than 103 bytes, and the name of the home folder counts too. Reproduced in the same way.
- **Other users can open the folder,** or it belongs to one of them. The supervisor then refuses to use the socket. Tests in the repository reproduce this.
- **The server has another folder than the workload.** `AFAKT_STORAGE_ASSETS` moves the socket. If only the server has that variable, the supervisor looks in the usual place. This comes from reading the code. `create --llm-profile` doesn't notice it, because it asks the server on another socket.
- **The server has no lock on its database,** as with PgBouncer. It then takes no model requests. This comes from reading the code too.

Nobody has seen any of these in use, so probability is a guess.

## Prevention

None.

## Detection

The agent's program shows ``server-unavailable: the afakt server can't be reached. Start it with `afakt server start` ``. That's the wrong advice here. A second start fails with `server-already-running`.

`/readyz` and `/healthz` still answer 200. If the socket was missing from the start, the server's log has `no model requests from local workloads` with the reason. If somebody deletes it later, the server doesn't log anything. The [log of the workload's connections](../../../manual/reference/commands/afakt/afakt-workload.1.md#files) has `model requests don't reach the server`, with a reason such as `there's no link.sock, so no server runs here`.

## Handling

### What afakt does

At the start, the server logs a warning and goes on without the socket. Later, it doesn't look at the file again. In a test, the socket was still missing after 40 seconds. A [workload's control socket](control-socket-removed.md) comes back by itself, but this one doesn't.

### What to do

Look for the socket:

```sh
ls -l ~/Library/Application\ Support/dev.afakt/run/link.sock
```

If it's missing, look for the warning in the server's log and fix its reason. Then stop the server and start it again. A restart breaks off running requests and ends the jobs in the built-in Temporal. Workloads keep running.

### Not built yet

Nobody has decided whether the server should make the socket again, or whether `/readyz` should report that it's missing.
