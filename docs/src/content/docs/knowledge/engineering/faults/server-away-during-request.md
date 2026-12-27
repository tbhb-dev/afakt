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
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/llmlink/client_test.go#TestServerGoneAndBack"
    shows: stand-in
  - test: "internal/adapter/outbound/llmlink/client_test.go#TestCuts"
    shows: stand-in
  - test: "internal/adapter/inbound/llmproxy/serve_test.go#TestRefusals"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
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
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

A workload's supervisor passes the model requests of its agent to the server. The workload keeps running when the server stops, but its requests can't get through.

## Effect

The agent tries for two or three minutes and then gives up. An answer that had begun breaks off, and the agent sends that request again. Severity is 2, because work stops until the server is back and somebody starts the agent again. Its files and its conversation stay.

## Cause

[A crash of the server](server-crash.md), an update, or [a restart of PostgreSQL](postgresql-down.md), which makes the server stop itself. Reproduced at `00763aa28` with Claude Code 2.1.330 and the server's own code, with stand-ins for the keychain and the provider. One test killed the server, and another one stopped it. Probability is 2, a guess, as for a crash. With a real workload on a Mac and a stand-in for the server, requests failed while the server was away, and worked again without a restart of the workload.

## Prevention

None.

## Detection

An agent's program shows ``server-unavailable: the afakt server can't be reached. If it isn't running, start it with `afakt server start`. If it's running, restart it``. That message appears only when the program gives up. Before that, `model requests don't reach the server` is already in the [log of the workload's connections](../../../manual/reference/commands/afakt/afakt-workload.1.md#files). When the server stops in the middle of a request, the program sees only a broken connection. With the server still running, [its socket for model requests is missing](model-socket-missing.md).

## Handling

### What afakt does

If the supervisor can't connect, it sends a 503. A connection that opens but [stops answering](server-hangs.md) can give a 504 with code `server-hung` before the response head.

When the server shuts down and closes the connection, pending requests end with a connection error. A caller reading an answer sees it break off. The supervisor never repeats a request that the server may have received. Once the server is back, the next request works without a workload restart.

Claude Code tries 10 more times, and waits longer before each try:

| The server was away for | What the agent did |
| --- | --- |
| 20 seconds | Went on by itself, 15 seconds after the server was back |
| The whole time | Ended its turn with the error after two and a half minutes |

The new server has to read the secret from the keychain again. If [macOS has locked that](keychain-locked.md), the agent goes on trying, but somebody has to open the keychain.

### What to do

Start the server again. If the agent has given up by then, start it again too. `claude --continue` takes up the last conversation in the same folder. In a trial with a stand-in for the provider, it sent that conversation, but nobody saw the turn finish.

### Not built yet

The plan is that the system restarts the server everywhere.
