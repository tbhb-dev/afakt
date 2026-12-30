---
type: Fault
title: The server runs without its socket for model requests
description: Agents can't get to a running server, because the socket for their requests is missing or refused.
x-afakt-id: 01mamyhpqmeyft348qzgd1yk34
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:16:24Z"
x-afakt-fault-step: listen
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/bootstrap/worker/worker_internal_test.go#TestRunIdentity"
    shows: real-service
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
  - test: "internal/adapter/outbound/llmlink/probe_internal_test.go#TestProbeOtherAssets"
    shows: stand-in
  - test: "internal/bootstrap/localworkload/localworkload_test.go#TestCreateRefusesLink"
    shows: stand-in
  - test: "internal/bootstrap/server/secrets_internal_test.go#TestPooledStart"
    shows: real-service
  - test: "internal/adapter/outbound/llmlink/local_internal_test.go#TestRefusedSockets"
    shows: stand-in
  - test: "internal/adapter/inbound/llmproxy/serve_test.go#TestRefusals"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/afakt.yaml]
  can-cause: [agent-result-lost.md]
x-afakt-code:
  - file: internal/adapter/outbound/serverapi/report.go
    names: [Report]
  - file: internal/adapter/inbound/supervisorlink/start.go
    names: [Start, listen]
  - file: internal/adapter/outbound/serverfiles/serverfiles.go
    names: [note, Present, Watch]
  - file: internal/adapter/outbound/llmlink/probe.go
    names: [Check]
  - file: internal/adapter/outbound/llmlink/local.go
    names: [connect, NewLocal]
  - file: internal/bootstrap/workload/workload.go
    names: [connectModel]
  - file: internal/config/folders.go
    names: [CheckModelSocket]
  - file: internal/adapter/inbound/llmproxy/errors.go
    names: [refuseSend]
---

# The server runs without its socket for model requests

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [afakt](../../../../../systems/afakt.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Real service, Stand in |

On macOS and Linux, the server uses `link.sock` for model requests from workloads, repository downloads, and worker reports. The server can start without it, or lose the file while it runs.

## Effect

Supervisors and workers can't open new connections to the socket. A named worker's reports fail. Agents see the same as if [the server were away](server-away-during-request.md). A connection that's already open keeps working until it ends, and so does the API. Most causes need a restart of the server. With the built-in Temporal, that can also end a running agent launch. Without a folder for data, it [loses all launches and their results](agent-result-lost.md). Severity is 4, because people lose that work.

## Cause

- **Something deletes the file,** such as a cleaning program. Reproduced at `00763aa28` with `afakt server start`.
- **The path is too long.** The limit is 103 bytes on macOS and 107 on Linux. The whole path counts. Reproduced in the same way.
- **`AFAKT_STORAGE_ASSETS` isn't an absolute path.** There's then no path for the socket. On Linux, the same happens without the variable if afakt has no state folder, because `HOME`, `XDG_STATE_HOME`, and `STATE_DIRECTORY` are all missing. Reproduced at `0b39c537c` on Linux with the built `afakt` and a stand-in for the server, which answered with a ready profile. On a Mac, this comes from reading the code.
- **Other users can open the folder,** or it belongs to one of them. The supervisor then refuses to use the socket. Tests in the repository reproduce this.
- **The server has another folder than the workload.** `AFAKT_STORAGE_ASSETS` moves the socket. If only the server has that variable, the supervisor looks in the usual place. A test in the repository reproduces the refusal by `create`'s check.
- **The server isn't allowed to use Unix sockets,** because [`unauthenticated_binds`](../../../manual/reference/commands/afakt/afakt.toml.5.md), or `AFAKT_SERVER_UNAUTHENTICATED_BINDS` in its place, doesn't have `unix`. A test in the repository reproduces this too.
- **A remote worker has no forwarded `link.sock`.** Only a server creates the `run` folder, so a person has to create it on a worker without one. OpenSSH also leaves `link.sock` behind after a disconnect, and refuses the next forward until a person deletes that file.

Nobody has seen any of these in use, so probability is a guess.

## Prevention

With `--llm-profile`, `afakt workload create` and `afakt workload run` check `link.sock` and its folder after they have asked the server for the profile. They refuse before they make a folder or boot anything if one is missing or isn't private to you. They can't tell whether a socket belongs to another server of yours.

## Detection

- **An agent's program** shows ``server-unavailable: the afakt server can't be reached. If it isn't running, start it with `afakt server start`. If it's running, restart it``.
- **`create` and `run` with `--llm-profile`** ask the server for the profile first. If that works, they fail with `model-socket-missing` and `the server's socket for model requests is missing, or not private to you. Leave the server running, and run this command with the server's value of AFAKT_STORAGE_ASSETS, or without the variable if the server has none. If that doesn't help, the server's log has the reason`. For an `AFAKT_STORAGE_ASSETS` that's too long, the error has the path and its length, and ends with `set AFAKT_STORAGE_ASSETS to a shorter absolute path, or use a shorter HOME`.
- **Without an absolute path for the socket,** `create` and `run` with `--llm-profile` ask the server for the profile, and then fail with `link.sock needs an absolute path for AFAKT_STORAGE_ASSETS`. The message is the same on Linux without the variable, if afakt has no state folder.
- **Without `unix`, or if `HOME` makes the path too long,** the server has no `server.sock` either. `create` and `run` with `--llm-profile` then fail with `server-unreachable: No afakt server answers on this computer`, although the server runs.
- **Behind PgBouncer,** they fail with `profile-not-ready` for a profile that exists, and the message ends with `unavailable, secret-store-unavailable`.
- **A claimed workload in the next supervisor** fails before container creation with `get the claimed start's credentials from link.sock` if the supervisor can't contact the server.
- **A named worker** logs `worker report failed` with the reason, once for each new reason. It goes on running and tries again every ten seconds.
- **For an agent launch,** the worker's log has `agent workload didn't start` with the `model-socket-missing` text, and the result has the reason `workload-not-started`.
- **`/readyz`** answers 503 with `"model_socket":false` if the server tried to open the socket and failed, or the file is missing or no longer the server's own. `/api/v1/health` has the same value with status 200.
- **The server's log** has `could not open link.sock` and the reason if the socket didn't open at the start. If the socket disappears later, a line with `"fault":"model-socket-missing","subject":"link.sock"` follows within 15 seconds. It ends with `"last_error":"someone deleted or replaced this file, so stop the server and start it again","source":"model_socket"`. Another line with `"state":"ended"` follows when the original socket is back. If the system can't say which file is there, the line has `"server not ready","file":"link.sock"` instead.
- **The [log of the workload's connections](../../../manual/reference/commands/afakt/afakt-workload.1.md#files)** has `model requests don't reach the server`, with a reason such as `link.sock or its folder is missing` or `the folder of link.sock isn't this user's own with mode 0700`.

The server doesn't notice every cause, and `/readyz` can stay at 200:

- **Behind PgBouncer without a direct connection,** the socket still opens and `model_socket` passes. The log has `secrets unavailable behind a pooler: set AFAKT_POSTGRES_DIRECT_URL`. Workers can download repositories. The server refuses worker reports with status 503 and `workers-unavailable`, and `afakt worker list`, `label`, `cordon`, `uncordon`, and `remove` get the same. Model requests get status 503 with `gateway-unavailable: this server takes no model requests`.
- **Without an absolute path,** the server logs `no absolute path for link.sock` and leaves `model_socket` out of `/readyz`.
- **Without `unix`,** `/readyz` has no `model_socket` either, and the log has nothing about it.
- **If others can open the folder** of a running server, only `create`, `run`, and the workload's log show it.
- **If the workload looks in another folder,** the server can't know that either.

## Handling

### What afakt does

The server goes on without the socket. It checks `link.sock` at each request to `/readyz` and every 15 seconds, and logs each change once. A [workload's control socket](control-socket-removed.md) comes back by itself, but this one doesn't.

A named worker's reports fail until the socket is back. They then go on, without a restart of the worker, and it logs `server acknowledged worker report`.

### What to do

First, look for the server's process with `pgrep -x afakt-server` on the server's computer. On the computer of a remote worker, it's normal that this finds none. If there's none on the server's computer, [start the server](server-crash.md#what-to-do), and leave the socket alone.

If it runs, look at the socket and its folder. On Linux without `AFAKT_STORAGE_ASSETS`, look in the [state folder](../../../manual/reference/commands/afakt/afakt-server-start.1.md#files). On a Mac or with `AFAKT_STORAGE_ASSETS`, run this command:

```sh
ls -la "${AFAKT_STORAGE_ASSETS:-$HOME/Library/Application Support/dev.afakt}/run"
```

Some causes don't need a restart of the server:

- **You moved the socket:** move the original file back. A copy doesn't help.
- **`AFAKT_STORAGE_ASSETS` isn't an absolute path:** run the command with the absolute path of the folder that the server uses, or without the variable if the server has none. A running server never has a relative value, because it doesn't start with one. On Linux without the variable, set `HOME` to an absolute path.
- **The server has another `AFAKT_STORAGE_ASSETS` than your command:** run the command with the server's value, or without the variable if the server has none.
- **The folder is yours, but its mode isn't `0700`:** run `chmod 700` on it.
- **The workload is on a remote worker without its own server:** create the folder there with mode `0700`, and delete an old `link.sock`. Then [connect the forward again](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#connecting-a-remote-mac-worker).

Otherwise, restart the server. This breaks off open model requests. With the built-in Temporal, it can also end a running agent launch. Without a folder for data, it [loses all launches and their results](agent-result-lost.md). Read the results that you need first. Before you stop the server, [check each worker for a running launch](../../../manual/reference/commands/afakt/afakt-worker-start.1.md#before-you-restart-a-worker). Save its files, and wait until it ends. Other workloads keep running, and their next model request works again.

1. Fix the reason in the server's log. Shorten a path that's too long, and move away a file that isn't a socket. With PgBouncer, set `AFAKT_POSTGRES_DIRECT_URL` to the database's direct address. If `unauthenticated_binds` doesn't have `unix`, add it, to `AFAKT_SERVER_UNAUTHENTICATED_BINDS` if the server has that variable.
2. Restart the server with the same `AFAKT_STORAGE_ASSETS` and `HOME` as before. By default, its built-in database is in the socket's folder too, also with `AFAKT_STORAGE_ASSETS`. With another path, the server uses another database, and that one doesn't have your secrets and profiles. If the path has to change, stop the server and move the whole folder before you start it again. Then run your workload commands with the same value. With the built-in Temporal, follow [the steps after a restart](agent-result-lost.md#what-to-do).

### Not built yet

The server doesn't recreate a deleted `link.sock` automatically. Automatic repair has to keep open requests going and preserve the private socket checks.
