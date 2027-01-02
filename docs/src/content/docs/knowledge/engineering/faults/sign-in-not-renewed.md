---
type: Fault
title: The server can't renew a sign-in
description: The server can't get a usable access token from the stored agy or Codex sign-in.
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
  - test: "internal/app/llmgateway/renewal_test.go#TestGatewayCodexRenewal"
    shows: stand-in
  - test: "internal/app/secrets/renewal_test.go#TestFiftyShareOneRenewal"
    shows: stand-in
  - test: "internal/app/secrets/renewal_test.go#TestRenewalLimit"
    shows: stand-in
  - test: "internal/app/secrets/renewal_test.go#TestRenewalWarning"
    shows: stand-in
  - test: "internal/adapter/outbound/secretprovider/codexlogin/refresh_test.go#TestRefresh"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/llmgateway/agy.go
    names: [renew, signInNotRenewed]
  - file: internal/app/secrets/creator.go
    names: [Refresh, report]
  - file: internal/adapter/outbound/secretprovider/codexlogin/codexlogin.go
    names: [Refresh, newest]
  - file: internal/app/secrets/service.go
    names: [reconcileVersions]
  - file: internal/modules/models/internal/app/modelrequest_agy.go
    names: [renew, signInNotRenewed]
  - file: internal/modules/secrets/internal/app/secret_create.go
    names: [Refresh, report]
  - file: internal/modules/secrets/internal/adapters/codexlogin/codexlogin.go
    names: [Refresh, newest]
  - file: internal/modules/secrets/internal/app/secret.go
    names: [reconcileVersions]
---

# The server can't renew a sign-in

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 4 | 3 | 12, critical | Reproduced | Stand in |

A workload needs a valid access token from its saved `agy` or Codex sign-in.

## Effect

An expired access token blocks model requests when renewal fails, also in other workloads that use the same secret. The agent's program can then end. In a workload that you kept, its files stay. After `run --rm`, afakt removes the workload with its files.

Severity is 4, because people can lose that work. A person may also have to sign in again and replace the secret.

## Cause

`agy` or `codex` may be missing or out of date on the server's computer. Network trouble can interrupt a call to Google or OpenAI. If the keychain or database fails, the server may be unable to save the replacement or load it through the profile. Probability is 3, a guess, as for [a missing or old tool](vendor-tool-unusable.md) and [a broken network](provider-unreachable.md).

A refresh token may work only once. Google may refuse a spent one, and OpenAI ends a sign-in when an old one comes back. That matters in two cases:

- **The server stops between the provider's answer and the write to the store.** The saved sign-in may then contain a spent token. A Codex renewal can take five minutes, but a stopping server waits only two.
- **Codex saves a new sign-in that afakt can't take,** such as one whose access token doesn't end later. The saved refresh token is then probably spent, and the new one goes with the temporary home.

Seen with Codex 0.171.0 on Linux and a stand-in for OpenAI: the server renewed a sign-in whose access token had ended, and a new access token that ended earlier gave the warning. The listed tests cover the rest with stand-ins.

## Prevention

Install a supported version of `agy` or `codex` on the server's computer. On a model request with less than four minutes left on its access token, the server runs the program to renew it. Give afakt [a Codex sign-in of its own](../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-a-codex-sign-in-through-the-server).

## Detection

The gateway returns HTTP 403 with the code `sign-in-not-renewed`. The message includes `afakt couldn't renew its sign-in. Check the server log, secret store, network, and codex.`, or `agy` for an `agy` profile.

In its log, the server writes `sign-in-not-renewed` with the cause, such as `tool-failed: agy didn't renew the sign-in` or `tool-failed: Codex didn't renew the sign-in`. If it runs out of time to save a replacement during shutdown, it logs `new sign-in unsaved at shutdown`.

For a new Codex sign-in that it can't take, the server logs `new-sign-in-probably-needed` instead, with the ID of the secret and `sign-in-unusable: Codex saved a new sign-in that afakt can't use`. Until the old access token ends, nothing else shows the problem.

## Handling

### What afakt does

After a failed renewal, an unexpired token still works. Each model request waits up to 60 seconds for the renewal and the next profile read. The renewal goes on without it.

After a failure, the server pauses new attempts for one minute. A later attempt sends the saved refresh token again, also when it's probably spent. A replacement from the program stays in the temporary home while the server saves it. If the keychain doesn't answer within 30 seconds, the server logs `sign-in-not-renewed`. It doesn't try to save the replacement again while the keychain can still write it. Other secrets keep working.

Shutdown stops retries and gives the renewal and save up to two minutes to finish. Losing the database lock interrupts the wait. If the store already has the replacement, the next server can make it current when a workload next uses the sign-in.

### What to do

Look for the cause in the server's log:

- **`new-sign-in-probably-needed`:** store a new sign-in now, as below. Don't wait for the old access token to end.
- **`tool-missing` or `tool-untested`:** [install a version that afakt accepts](vendor-tool-unusable.md#what-to-do): `agy` from 1.6.4 up to, but not including, 2.0.0, or `codex` from 0.171.0 up to, but not including, 1.0.0.
- **`agy didn't renew the sign-in` or `Codex didn't renew the sign-in`:** check the network on the server's computer.
- **`secret store locked`:** [open the keychain](keychain-locked.md#what-to-do).

If macOS shows an access prompt, follow [The keychain asks again](keychain-asks-again.md#what-to-do).

Wait a minute. Then send the request again. If it still fails, store a new sign-in under a new name: [one of `agy`](../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-an-agy-sign-in-through-the-server) or [one of Codex](../../../manual/reference/commands/afakt/afakt-secret-create.1.md#store-a-codex-sign-in-through-the-server). Leave out the command there that creates a profile, because you already have one. Then point your profile to the new secret with `PATCH`, as in [The model provider refuses a secret](provider-refuses-secret.md#what-to-do).

### Not built yet

The plan is that the server marks a secret before it renews it. A mark that's still there at the next start means that the server stopped before it saved the replacement. Instead of trying the old refresh token again, the server then says that the secret needs a new sign-in. Keeping a new sign-in that afakt can't take isn't built either.
