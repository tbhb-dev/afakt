---
type: Fault
title: The server can't renew an agy sign-in
description: The server can't get a usable access token from the stored agy sign-in.
x-afakt-id: 01maqqew9feyq88xcshtyrvhy4
x-afakt-fault-status: approved
generated:
  by: codex/gpt-6.2-sol
  at: "2026-12-25T23:09:30Z"
x-afakt-fault-step: request
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 12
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
| [Server](../../../../../systems/server.yaml) | Fail | 4 | 3 | 12, critical | Reproduced | Stand in |

A workload needs a valid access token from its saved sign-in.

## Effect

An expired `agy` access token blocks model requests when renewal fails, also in other workloads that use the same secret. The agent's program can then end. In a workload that you kept, its files stay. After `run --rm` or an agent launch, afakt removes the workload with its files.

Severity is 4, because people can lose that work. A person may also have to sign in again and replace the secret.

## Cause

`agy` may be missing or out of date on the server's computer. Network trouble can interrupt a call to Google. If the keychain or database fails, the server may be unable to save the replacement or load it through the profile. Probability is 3, a guess, as for [a missing or old tool](vendor-tool-unusable.md) and [a broken network](provider-unreachable.md).

Google may accept a refresh token only once. If the server stops between Google's answer and the keychain write, the saved sign-in may contain a spent token. Tests with stand-ins cover an unavailable renewal and a saved replacement after an uncertain write.

## Prevention

Install a supported version of `agy` on the server's computer. On a model request with less than four minutes left on its access token, the server runs `agy` to renew it.

## Detection

The gateway returns HTTP 403 with the code `sign-in-not-renewed`. The message includes `afakt couldn't renew its sign-in. Check the server log, keychain, network, and agy.`

The server logs `sign-in-not-renewed` with the cause, such as `tool-failed: agy didn't renew the sign-in`. If it runs out of time to save a replacement during shutdown, it logs `new sign-in unsaved at shutdown`.

## Handling

### What afakt does

An unexpired token still works after a failed renewal. The gateway gives renewal and the next profile read a shared 60-second limit.

After a failure, the server pauses new attempts for one minute. A replacement from `agy` stays in the temporary home while the server saves it. If the keychain doesn't answer within 30 seconds, the server logs `sign-in-not-renewed`. It doesn't try to save the replacement again while the keychain can still write it. Other secrets keep working.

Shutdown stops retries and gives the renewal and save up to two minutes to finish. Losing the database lock interrupts the wait. If the keychain already has the replacement, the next server can make it current when a workload next uses the sign-in.

### What to do

Look for the cause in the server's log:

- **`tool-missing` or `tool-untested`:** [install a version of `agy` that afakt accepts](vendor-tool-unusable.md#what-to-do), from 1.6.4 up to, but not including, 2.0.0.
- **`agy didn't renew the sign-in`:** check the network on the server's computer.
- **`secret store locked`:** [open the keychain](keychain-locked.md#what-to-do).

If macOS shows an access prompt, follow [The keychain asks again](keychain-asks-again.md#what-to-do).

Wait a minute. Then send the request again. If it still fails, [store a new `agy` sign-in](../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-an-agy-sign-in-through-the-server) under a new name, but leave out the last command there, because it creates a profile, and you already have one. Then point your profile to the new secret with `PATCH`, as in [The model provider refuses a secret](provider-refuses-secret.md#what-to-do).

### Not built yet

The plan is that the server marks a secret before it renews it. A mark that's still there at the next start means that the server stopped before it saved the replacement. The secret then needs a new sign-in, and the server says so instead of trying the old refresh token again.
