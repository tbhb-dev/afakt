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
  - test: "internal/bootstrap/server/models_internal_test.go#TestModelSocketReadiness"
    shows: stand-in
  - test: "internal/adapter/inbound/supervisorlink/start_test.go#TestStartRefused"
    shows: stand-in
  - test: "internal/adapter/outbound/serverfiles/serverfiles_test.go#TestWatchLogsLostFile"
    shows: stand-in
  - test: "internal/adapter/outbound/llmlink/probe_internal_test.go#TestProbeRefuses"
    shows: stand-in
  - test: "internal/bootstrap/localworkload/localworkload_test.go#TestCreateRefusesLink"
    shows: stand-in
  - test: "internal/adapter/outbound/llmlink/local_internal_test.go#TestRefusedSockets"
    shows: stand-in
  - test: "internal/adapter/inbound/llmproxy/serve_test.go#TestRefusals"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/inbound/supervisorlink/start.go
    names: [Start, listen]
  - file: internal/adapter/outbound/serverfiles/serverfiles.go
    names: [note, Present, Watch]
  - file: internal/adapter/outbound/llmlink/probe.go
    names: [Check]
  - file: internal/adapter/outbound/llmlink/local.go
    names: [connect, NewLocal]
  - file: internal/bootstrap/workload/workload.go
    names: [ConnectModel]
  - file: internal/adapter/inbound/llmproxy/errors.go
    names: [refuseSend]
---

# The server runs without its socket for model requests

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 2 | 2 | 4 | Reproduced | Stand in |

On a Mac, the server takes the model requests of workloads on a socket of its own, `link.sock`. The server can start without it, or lose the file while it runs.

## Effect

New connections from agents fail as if [the server were away](server-away-during-request.md), while the API works. The server still accepts requests over an existing HTTP/2 connection from a supervisor after the filename disappears, until that connection ends. Severity is 2, because new work stops until a person finds out and restarts the server.

## Cause

- **Something deletes the file,** such as a cleaning program. Reproduced at `00763aa28` with `afakt server start`.
- **The path is too long.** Go refuses a socket's path of more than 103 bytes, and the name of the home folder counts too. Reproduced in the same way. The log and command error name the path, its byte length, and the limit, along with `AFAKT_STORAGE_ASSETS` and `HOME` as the settings to shorten.
- **Other users can open the folder,** or it belongs to one of them. The supervisor then refuses to use the socket. Tests in the repository reproduce this.
- **The server has another folder than the workload.** `AFAKT_STORAGE_ASSETS` moves the socket. If only the server has that variable, the supervisor looks in the usual place. `create --llm-profile` and `run --llm-profile` now catch a missing or unsafe local socket before booting, but they can't tell two different live sockets apart.
- **The server has no lock on its database,** as with PgBouncer. It then takes no model requests. This comes from reading the code too.
- **A remote worker runs without a forwarded `link.sock`.** On a worker without its own server, `$HOME/Library/Application Support/dev.afakt/run` doesn't exist until a person creates it with mode `0700`. OpenSSH also leaves `link.sock` behind after a disconnect and refuses the next reverse forward until a person removes the stale file.

Nobody has seen any of these in use, so probability is a guess.

## Prevention

Before booting a workload with `--llm-profile`, `afakt workload create` and `afakt workload run` check that the local `run` folder and `link.sock` exist, belong to the current user, and are private. If not, they refuse before making state folders or booting, with fault `model-socket-missing`.

## Detection

An agent's program shows ``server-unavailable: the afakt server can't be reached. If it isn't running, start it with `afakt server start`. If it's running, restart it``.

When the server listens for local model requests, `/readyz` answers 503 with `"model_socket":false` after a failed listen, when the socket is missing or another file took its place, or when the system can't identify it. `/api/v1/health` reports the same boolean with status 200. `/healthz` doesn't change.

A socket missing from the start leaves `no model requests from local workloads` with the reason in the server's log. Once the socket disappears or another file takes its place while the server runs, the log reports `model-socket-missing` with `subject=link.sock` and `source=model_socket` within 15 seconds, even without a request. After the original socket returns, a second report marks it `ended`. The [log of the workload's connections](../../../manual/reference/commands/afakt/afakt-workload.1.md#files) has `model requests don't reach the server`, with a reason such as `link.sock or its folder is missing`.

## Handling

### What afakt does

At the start, if listening or identity capture fails, the server logs a warning and marks `model_socket` false. It goes on without the listener. While running, it checks `link.sock` on each readiness request and every 15 seconds, and logs changes once without reporting its own shutdown. A [workload's control socket](control-socket-removed.md) comes back by itself, but this one doesn't.

### What to do

Look for the socket:

```sh
ls -l ~/Library/Application\ Support/dev.afakt/run/link.sock
```

If you moved the socket aside and the server is still listening, move the original file back. A copy doesn't help, because the server checks which file is at the path. If a plain file sits where `link.sock` belongs, move it aside before restarting. If it's deleted or failed to open at startup, fix the reason in the server's log and restart the server with the same `AFAKT_STORAGE_ASSETS` as your workload commands. After restart, a fresh model request works without restarting the workload. A restart breaks off running requests and ends the jobs in the built-in Temporal. Workloads keep running.

### Not built yet

The server doesn't recreate a deleted `link.sock` automatically. Automatic repair has to keep existing HTTP/2 requests open and preserve the private socket checks.
