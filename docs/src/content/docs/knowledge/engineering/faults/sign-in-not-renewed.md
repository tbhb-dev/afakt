---
type: Fault
title: The server can't renew an agy sign-in
description: The server can't get a usable access token from the stored agy sign-in.
sidebar:
  label: agy sign-in renewal
x-afakt-id: 01maqqew9feyq88xcshtyrvhy4
x-afakt-fault-status: draft
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-25T23:09:30Z"
x-afakt-fault-step: request
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/llmgateway/agy_test.go#TestGatewayAgyExpiry"
    shows: stand-in
  - test: "internal/app/secrets/service_test.go#TestRenewalRecovery"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/llmgateway/agy.go
    names: [renewAgy, signInNotRenewed]
  - file: internal/app/secrets/creator.go
    names: [Refresh]
  - file: internal/app/secrets/service.go
    names: [reconcileVersions]
---

# The server can't renew an agy sign-in

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 3 | 2 | 6, critical | Reproduced | Stand in |

A workload needs a valid access token from its saved sign-in.

## Effect

An expired `agy` access token blocks model requests when renewal fails. Other workloads that use the same secret can see the same refusal.

## Cause

`agy` may be missing or out of date on the server's computer. Network trouble can interrupt a call to Google. If the keychain or database fails, the server may be unable to save the replacement or load it through the profile.

Google may accept a refresh token only once. If the server stops between Google's answer and the keychain write, the saved sign-in may contain a spent token. Tests with stand-ins cover an unavailable renewal and a saved replacement after an uncertain write. The probability score is an estimate.

## Prevention

Install a supported version of `agy` on the server's computer. On a model request with less than four minutes left on its access token, the server runs `agy` to renew it.

## Detection

The gateway returns HTTP 403 with the code `sign-in-not-renewed`. The message includes:

```text
afakt couldn't renew its sign-in. Check the server log, keychain, network, and agy.
```

The server logs the cause of the failed renewal. If it runs out of time to save a replacement during shutdown, it logs:

```text
new sign-in unsaved at shutdown
```

## Handling

### What afakt does

An unexpired token still works after a failed renewal. The gateway gives renewal and the next profile read a shared 60-second limit.

After a failure, the server pauses new attempts for one minute. A replacement from `agy` stays in the temporary home while the server saves it. If the keychain doesn't answer within 30 seconds, the server logs `sign-in-not-renewed`. It doesn't try to save the replacement again while the keychain can still write it. Other secrets keep working.

Shutdown stops retries and gives the renewal and save up to two minutes to finish. Losing the database lock interrupts the wait. If the keychain already has the replacement, the next server can make it current when a workload next uses the sign-in.

### What to do

Check the network on the server's computer and run `agy --version` there. afakt accepts `agy` versions from 1.6.4 up to 2.0.0, excluding 2.0.0. If macOS shows an access prompt, follow [The keychain asks again](keychain-asks-again.md).

If requests still fail, [sign in to agy again](../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md#sign-in-to-agy) and point the profile to the new secret.

### Not built yet

If the server stops before it saves the replacement, further use may require a new sign-in.
