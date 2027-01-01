---
type: Fault
title: The proxy has no usable token for models
description: A workload's model request fails because its proxy has no token for models or the server refuses that token.
x-afakt-id: 01mb99sndff5csgnwsrbs7hzts
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6
  at: "2027-01-01T18:46:13Z"
x-afakt-fault-step: request
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "cmd/afakt-server-next/workloadapi_models_test.go#TestWorkloadAPIModelNeverForAnotherToken"
    shows: stand-in
  - test: "internal/platform/serverlink/link_test.go#TestARefusalIsSaidOnce"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/supervisor.yaml]
x-afakt-code:
  - file: internal/platform/serverlink/client.go
    names: [RoundTrip]
---

# The proxy has no usable token for models

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Supervisor](../../../../../systems/supervisor.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

A workload's proxy needs a token for models each time it sends a request to the workload API.

## Effect

The workload keeps running. Its model request fails before the gateway asks the secret store or the provider. Severity is 2 because the harness can send a new request once the proxy has a usable token.

## Cause

The supervisor hasn't given the proxy a [token for models](../../rfcs/0023-spiffe-identities/tokens-and-routes.md#audiences), the token has expired, or the server refuses its proof. The cited tests reproduce a missing token, a token for another service, and a refused token. Probability is 2, an estimate.

## Prevention

The supervisor gets the token for the proxy's instance when it starts the workload. The workload API checks the token and the instance on every request.

## Detection

The workload API answers a request with a missing or invalid token with 401 and `Afakt-Llm-Gateway-Error: token-invalid`. The harness sees 503 `server-unavailable` and `Retry-After: 5` if the proxy has no usable token or the server sends its own 401.

## Handling

### What afakt does

The proxy waits up to five seconds for a usable token. If it gets the server's 401, it stops using that token, signals the supervisor once, and fails the request. It leaves any retry to the harness. The supervisor can give the proxy a new token for a current instance.

### What to do

Check that the instance is current and the supervisor can reach the workload API to request the token.

### Not built yet

[Renewal before a token expires](../../rfcs/0023-spiffe-identities/lifecycle.md#renewal) is planned.
