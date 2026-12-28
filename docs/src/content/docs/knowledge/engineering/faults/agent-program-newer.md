---
type: Fault
title: A new version of the agent's program sends other requests
description: An updated agent can't work if it changes how it signs in or needs a WebSocket, or if agy drops an address variable.
x-afakt-id: 01mam1k3z9f01rdp4pjezrra8e
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T01:20:00Z"
x-afakt-fault-step: request
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 1
x-afakt-fault-criticality: 2
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/app/llmgateway/gateway_test.go#TestGatewayAnswers"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/llmgateway/claudecode.go
    names: [swapPlaceholder]
---

# A new version of the agent's program sends other requests

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 1 | 2 | Read in code | Stand in |

The LLM gateway passes on requests with any method and any address. A new version of a program can still break it by signing in another way or asking for a WebSocket, and a new version of `agy` can drop a variable that points it at the model proxy.

## Effect

The agent gets an error in place of an answer. If only a less important request changed, the agent may go on without it. Severity is 2, because work stops until someone goes back to the older version or updates afakt.

## Cause

The program's maker releases a version that sends the placeholder in another field than `Authorization: Bearer`, that asks for a WebSocket, or that ignores `CLOUD_CODE_URL`, `USER_INFO_OVERRIDE_URL`, or `AGY_CA_CERT`. A new version of `agy` can also change the host, method, or path of its token request. An `agy` that ignores one of the two addresses sends those requests to Google directly, with the placeholder in place of a credential. One that ignores `AGY_CA_CERT` doesn't trust the certificate of the model proxy. New versions come out often, but these seldom change, so probability is 1, a guess. This comes from reading the code.

## Prevention

A new address, method, or header doesn't matter to the gateway. `TestRebuildRecordedRequests` compares a recorded request of Claude Code 2.1.346 before and after the gateway. afakt doesn't check the version of the agent's program in a workload.

## Detection

- **Another way to sign in:** the agent's program shows the provider's own error, such as a 401. In the server's log, the line `model request` has that status, but no reason and no `secret_id`, because the request didn't get the secret.
- **A WebSocket:** the program gets a 426 with `upgrade-refused: upgrades aren't supported`. The server's log has nothing.
- **A dropped address variable in `agy`:** `agy` connects to Google's own names and gets Google's error, because the placeholder isn't a credential. The server's log has nothing for that request. The workload's [`ID.model.log`](../../../manual/reference/commands/afakt/afakt-workload.1.md#files) has a line with Google's name.
- **A changed token request in `agy`.** A different host follows the workload's egress rules. The local endpoint returns 404 with `route-not-allowed: this route isn't allowed on oauth2.googleapis.com` for a different method or path. The server's log has nothing for either case. `TestAgyTokenProxy` exercises the 404 over an encrypted connection. The different host follows from reading the dialer.
- **A dropped `AGY_CA_CERT`:** `agy` reaches the model proxy and refuses its certificate. The server's log has nothing.

## Handling

### What afakt does

It passes the model request on without the secret, and the provider's answer back. It refuses a WebSocket. In an `agy` workload, the supervisor answers `POST /token` and refuses other requests on the token host.

### What to do

Use an image with the version of the program that worked before. Otherwise update afakt, if a newer one knows the new way.

### Not built yet

Nobody has decided how afakt finds out about a new version before people use it.
