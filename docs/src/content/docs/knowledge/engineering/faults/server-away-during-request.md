---
type: Fault
title: The server is away during a model request
description: An agent's model request fails or breaks off, because the afakt server stopped.
x-afakt-id: 01mam1k3zwekbrw4x3ghfw1day
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T00:33:00Z"
x-afakt-fault-step: request
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/llmlink/client_test.go#TestServerGoneAndBack"
    shows: stand-in
  - test: "internal/platform/serverlink/link_test.go#TestAWaitEndsAfterFiveSeconds"
    shows: stand-in
  - test: "internal/modules/models/afaktserver/wholeway_test.go#TestModelRequestIsNotReplayedAfterDisconnect"
    shows: stand-in
  - test: "internal/adapter/outbound/llmlink/client_test.go#TestCuts"
    shows: stand-in
  - test: "internal/adapter/inbound/llmproxy/serve_test.go#TestRefusals"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
  can-cause: [agent-result-lost.md]
x-afakt-code:
  - file: internal/adapter/inbound/llmproxy/errors.go
    names: [refuseSend]
  - file: internal/adapter/inbound/llmproxy/serve.go
    names: [forward, answer]
  - file: internal/adapter/outbound/llmlink/client.go
    names: [New, Send]
---

# The server is away during a model request

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Stand in |

A workload's supervisor passes the model requests of its agent to the server. The workload keeps running when the server stops, but its requests can't get through.

## Effect

The agent tries for two or three minutes and then gives up. An answer that had begun breaks off, and the agent sends that request again. What's left after it gives up depends on how it started:

- **With `exec` or `shell`,** its files and its conversation stay in the workload.
- **With `run --rm` or an agent launch,** afakt removes the workload when the agent ends, and both are gone. With the built-in Temporal, a launch ends sooner, because [its worker ends the agent](remote-worker-unavailable.md#cause) when the server is away for more than some seconds.

Severity is 4, because people lose that work. A server with the built-in Temporal, but without a folder for data, also [loses all agent launches and their results](agent-result-lost.md) when it stops, even if it's back soon.

## Cause

[A crash of the server](server-crash.md), or an update. [A PostgreSQL that goes away](postgresql-down.md) stops the server too, but with PostgreSQL there are no agents that could send a request. Reproduced at `00763aa28` with Claude Code 2.1.330 and the server's own code, with stand-ins for the keychain and the provider. One test killed the server, and another one stopped it. Probability is 2, a guess, as for a crash. With a real workload on a Mac and a stand-in for the server, requests failed while the server was away, and worked again without a restart of the workload.

The new workload proxy can also fail to set up its [connection to the workload API](../../terms/proxy-server-connection.md) while the server is running. The supervisor may be unable to connect, or the proxy may be unable to check the server's certificate. A request waiting for the connection fails before it reaches the provider.

## Prevention

After a `SIGHUP`, the server [waits for the last API or model request that it counts](../../../manual/reference/commands/afakt/afakt-server-start.1.md#description), so it doesn't cut off a model answer. New requests still fail until a server runs again.

## Detection

An agent's program shows ``server-unavailable: the afakt server can't be reached. If it isn't running, start it with `afakt server start`. If it's running, restart it``. That message appears only when the program gives up. Before that, `model requests don't reach the server` is already in the [log of the workload's connections](../../../manual/reference/commands/afakt/afakt-workload.1.md#files). When the server stops in the middle of a request, the program sees only a broken connection. With the server still running, [its socket for model requests is missing](model-socket-missing.md).

For the new programs, the proxy logs `model requests don't reach the server` with its reason. When it can't check the server's certificate, it also logs `the connection to the server failed` with the reason for that failure. A [missing or refused token](model-token-refused.md) can also produce 503 `server-unavailable`.

## Handling

### What afakt does

If the supervisor can't connect, it sends a 503. A connection that opens but [stops answering](server-hangs.md) can give a 504 with code `server-hung` before the response head.

When the server shuts down and closes the connection, pending requests end with a connection error. A caller reading an answer sees it break off. The supervisor never repeats a request that the server may have received. Once the server is back, the next request works without a workload restart.

The new proxy answers with 503 `server-unavailable` and `Retry-After: 5` if it has waited five seconds without a usable connection. If its connection breaks after the request reaches the server, the harness sees the failure and can send a new request. The proxy does not replay the request.

Claude Code tries 10 more times, and waits longer before each try:

| The server was away for | What the agent did |
| --- | --- |
| 20 seconds | Went on by itself, 15 seconds after the server was back |
| The whole time | Ended its turn with the error after two and a half minutes |

In an agent launch with the built-in Temporal, the worker can end the agent before that.

The new server has to read the secret from the keychain again. If [macOS has locked that](keychain-locked.md), the agent goes on trying, but somebody has to open the keychain.

### What to do

With the new programs, check the workload API's address, whether the supervisor can reach it, and whether the proxy's trust bundle matches the server.

For the programs in use today, if the server still runs, look for [its missing socket](model-socket-missing.md#what-to-do) first. A restart breaks off open requests and can end a running agent launch, and a built-in Temporal without a folder for data [loses all launches and their results](agent-result-lost.md).

If the server has stopped, start it again. If the agent has given up by then, the next step depends on how it started:

- **With `exec` or `shell`:** start it again in the same workload. `claude --continue` takes up the last conversation in the same folder. In a trial with a stand-in for the provider, it sent that conversation, but nobody saw the turn finish.
- **As the main process of a workload that you kept:** `exec` and `shell` no longer work there. Don't delete the workload before you [copy its files](main-process-ends-first.md#what-to-do).
- **With `run --rm`:** repeat the run.

For an agent launch, it depends on Temporal. The built-in one needs [the steps after a restart](agent-result-lost.md#what-to-do). With a separate Temporal service, [read the launch's result](../../../manual/reference/commands/afakt/afakt-server-start.1.md#read-the-result-of-a-launch) before you send the request again.

### Not built yet

The plan is that the system restarts the server everywhere.
