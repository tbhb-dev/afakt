---
type: Fault
title: Another program uses the server's port
description: The server can't listen on its port, so it doesn't start.
x-afakt-id: 01mamxr854f6pbge74hhbx4an6
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T21:01:45Z"
x-afakt-fault-step: listen
x-afakt-fault-leads-to: service-down
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "test/e2e/afakt-next/port_test.go#TestPortTaken"
    shows: real-service
  - test: "internal/adapter/inbound/httpapi/server_test.go#TestServeWeb"
    shows: real-service
  - test: "internal/adapter/inbound/httpapi/webhook_test.go#TestWebhookPortTaken"
    shows: real-service
  - test: "internal/adapter/inbound/httpapi/server_internal_test.go#TestListenUnanswered"
    shows: real-service
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-break: [../../../../../requirements/server/port-taken.yaml]
x-afakt-code:
  - file: internal/adapter/inbound/httpapi/server.go
    names: [listen, listenOn, serveAll]
  - file: internal/adapter/inbound/httpapi/webhook.go
    names: [listenUnanswered]
  - file: internal/platform/httpserver/listen.go
    names: [listen, listenUnanswered]
  - file: internal/platform/httpserver/server.go
    names: [Start]
  - file: internal/modules/github/afaktserver/webhook.go
    names: [listenUnanswered]
---

# Another program uses the server's port

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 3 | 6, critical | Reproduced | Real service |

The server listens on port 8080 of `127.0.0.1` by default. Other development tools often use that port too. With `web_origin`, it also listens on port 8082 of `127.0.0.1` and `::1` for the web UI, and it needs each of those addresses. With `webhook_address`, it also needs port 8084 of that address for GitHub's webhooks.

In `afakt-server-next`, the health listener takes a free port on `127.0.0.1` by default. If another program uses the port you specify with `--health-address`, the server exits.

## Effect

The server doesn't start if the other program listens on the same address, and that program isn't affected. Severity is 2, because a person has to choose another port or stop the other program.

**On a Mac, the server can start anyway on the API's port or the web UI's.** If the other program listens on all addresses, as `*:8080`, there's no error, and requests to `127.0.0.1:8080` reach afakt instead of that program. Linux refuses. A small Go program showed both, and nobody has tried it with the server itself.

**The port for webhooks works differently.** The server first connects to the address, and doesn't start if something answers within one second. Nobody has tried a program that listens on all addresses against this check on a Mac.

## Cause

Another program, or a second afakt server with a folder and a database of its own. A server that [hangs](server-hangs.md) keeps the port as well. Reproduced at `00763aa28` with a second server and another database folder. Probability is 3, a guess, because 8080 is a common choice.

A port of the web UI or for webhooks that's taken stops the start too, and the server then closes the listeners that it had opened. The same happens with an address in `web_addresses` or `webhook_address` that this computer doesn't have, such as `::1` where IPv6 is off.

## Prevention

None.

## Detection

The start fails in less than a second, with `listen on`, the address, and the system's reason. On a Mac or Linux, that's `bind: address already in use`. On Windows, it's `bind: Only one usage of each socket address (protocol/network address/port) is normally permitted.` The error ends with `if the port is taken, choose another with --port`. It doesn't say which program has the port. By then, afakt has already opened its database and started its built-in services. If both programs can start on a Mac, you don't get an error.

For the new server's health listener, the advice is `if the port is taken, choose another with --health-address`.

For the web UI, the settings are part of the message:

```text
server: listen on [::1]:8082 of server.web_addresses and server.web_port: listen tcp [::1]:8082: bind: address already in use
```

For webhooks, two other settings are part of the message. When something answers on the port, it says `something answers there already: address already in use` in place of the system's reason:

```text
server: listen on 127.0.0.1:8084 of server.webhook_address and server.webhook_port: something answers there already: address already in use
```

A `webhook_address` of another computer that answers on that port gives the same message. This comes from reading the code.

If the other program is a server with the same data folder or the same database, the error is `server-already-running: another afakt server uses the folder` with its path, or `server-already-running: another afakt server uses this database`.

## Handling

### What afakt does

The server exits with status 1. It doesn't try another port, and leaves the other program alone.

### What to do

`server-already-running: another afakt server uses the folder` and `server-already-running: another afakt server uses this database` are about the lock on the data folder or on the database, and not about a port, so another port alone doesn't help. Use the server that runs already. Stopping it breaks off open model requests. With the built-in Temporal, it can also end a running agent launch. Without a folder for data, it [loses all launches and their results](agent-result-lost.md). Read the results that you need first. To use the same folder or database for another server, stop the first one before you start it.

For a port that's taken, find the program. Use the port from the error if it isn't 8080. On a Mac or Linux, run `lsof -nP -iTCP:8080 -sTCP:LISTEN`. On Windows, `(Get-NetTCPConnection -LocalPort 8080 -State Listen).OwningProcess` in PowerShell prints its process number.

For the health listener, give `--health-address` a free port or use port `0` to let the system choose one.

When the web UI's port is the one that's taken, you can stop the other program. The other way is a free port in both `web_port` and `web_origin`. A missing address has its own fix, which is to list only existing ones in `web_addresses`. For the port for webhooks, you can also choose a free one in `webhook_port`, and then point the proxy or tunnel at it.

If it's a server of yours, use that one. If it doesn't answer, see [the server stops answering](server-hangs.md). To run a second one beside it, give it its own `AFAKT_STORAGE_ASSETS`, port, and `server.socket`.

If it's another program, also one that listens on `*:8080` on a Mac, start afakt on another port with `--port` or `AFAKT_SERVER_PORT`. The key `port` in the configuration file works too, but a worker on the same computer reads it as well and then wants the same port. In that case, give one of them its own port with `--port`.

### Not built yet

The plan is to refuse a taken API port or web UI port on a Mac too.
