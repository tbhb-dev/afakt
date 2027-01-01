---
type: Fault
title: The Mac locks its keychain
description: The server can't read or keep secrets until someone opens the keychain on the Mac.
x-afakt-id: 01mam1k3znf8hsqckt6g7n8p0e
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T00:33:00Z"
x-afakt-fault-step: load-secret
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 8
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/outbound/secretstore/keychain_darwin_test.go#TestKeychain"
    shows: real-service
  - test: "internal/app/llmgateway/gateway_test.go#TestGatewayRefuses"
    shows: stand-in
  - test: "internal/cmd/afakt/llm/profile/create/create_test.go#TestAfterCreate"
    shows: stand-in
  - test: "internal/app/llmgateway/gateway_test.go#TestGatewayRepeatsFailure"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
  can-cause: [sign-in-not-renewed.md]
x-afakt-code:
  - file: internal/adapter/outbound/secretstore/keychain_darwin.go
    names: [unlocked]
  - file: internal/app/secrets/start.go
    names: [Start]
  - file: internal/app/llmprofiles/cache.go
    names: [failurePause]
  - file: internal/app/llmgateway/agy.go
    names: [renew]
  - file: internal/app/secrets/service.go
    names: [reconcileVersions]
  - file: internal/cmd/afakt/llm/profile/create/create.go
    names: [notReady]
  - file: internal/modules/secrets/internal/adapters/secretstore/osdrivers/macos/keychain_darwin.go
    names: [unlocked, Status]
  - file: internal/modules/secrets/internal/app/secret_start.go
    names: [Start]
  - file: internal/modules/secrets/internal/app/secret.go
    names: [reconcileVersions, grantHeld, GrantImagePull]
  - file: internal/modules/models/internal/app/llmprofile_cache.go
    names: [get]
  - file: internal/modules/models/internal/app/modelrequest_agy.go
    names: [renew]
---

# The Mac locks its keychain

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 4 | 2 | 8, critical | Reproduced | Real service, Stand in |

On a Mac, the server keeps the values of secrets in the login keychain of its user. macOS opens that when the person logs in, and can lock it again while the server runs.

## Effect

Nobody can create a secret, and the server can't load one that isn't in its memory. It also [can't renew a sign-in](sign-in-not-renewed.md). [`afakt llm profile create`](../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md) then creates a profile that isn't ready. Agents that need such a secret can't send model requests, and `afakt workload create --llm-profile` doesn't start a workload.

After a restart, the server has to load each secret again, and it renews an `agy` sign-in about once an hour. Codex needs that only about every ten days. If nobody opens the keychain in time, an agent that's at work stops. After `run --rm` or an agent launch, afakt removes the workload with the agent's files. Severity is 4, because people can lose that work.

## Cause

Someone locked the keychain, or set it to lock after a time or when [the Mac sleeps](mac-sleeps.md). A server that someone starts over SSH, before anyone has logged in at the Mac, may find it locked too. Nobody has tried that. Reproduced at `8b067635d` with a stand-in for the keychain. At `00763aa28`, a request for a new secret failed the same way, with a stand-in too. A test in the repository locks a real one. Probability is 2, a guess.

## Prevention

None.

## Detection

If nothing else prevents the server from creating secrets, a request for a new one fails with `secret-store-locked`. The message says that `the keychain is locked`, and that the server didn't create the secret. `afakt llm profile create` fails with the same code. If it has already created the profile, it says that the profile `exists now, but it isn't ready`, and how to go on. `create` and `run` with `--llm-profile` fail with `profile-not-ready`, which ends with `secret-store-locked`. A start from [afakt's private image](../../../manual/reference/commands/afakt/afakt-workload-create.1.md#afakts-private-image) fails too. The server's log has `secret recovery incomplete`, with `secret store locked`, if that happened before the start. On Linux and Windows, `afakt server start` has no system store for secrets, so without a key file in [`AFAKT_SECRET_KEY_FILE`](../../../manual/reference/commands/afakt/afakt-server-start.1.md#environment) the same line says `no secret store on this system` at each start, except one that logs `secrets unavailable`, such as a start with only the address of a pooler and no `AFAKT_POSTGRES_DIRECT_URL`. `afakt-server-next` takes its key file from `--secrets-key-file` or `AFAKT_NEXT_SECRETS_KEY_FILE`. Without one, it logs the same on Linux, and on Windows it keeps the values in the [Credential Manager](windows-logon-without-credentials.md). In a running workload, the agent's program shows `secret-store-locked`, with `the secret store is locked`. If an `agy` or Codex access token has expired and the server can't renew it, the code is `sign-in-not-renewed`, with `afakt couldn't renew its sign-in`. The server's log then has `list secret versions: secret store locked`.

## Handling

### What afakt does

The server starts anyway, and skips the cleanup of half-created secrets until its next start. A locked keychain fails at once, without a window.

If the server can't load a secret, the LLM gateway refuses requests with that secret for a minute, even if someone opens the keychain in the meantime. Then it tries again. Each refusal has `Retry-After: 5`, and the agent's program tries again by itself. In a trial, Claude Code went on for 193 seconds and Codex for 145. If the keychain is open by then, and the minute is over, the agent goes on by itself. With a stand-in for the keychain that opened after 7 seconds, Claude Code 2.1.346 finished its turn after 85 seconds. This affects agents after a restart of the server, because until then the server keeps a secret in memory. The secret also leaves the memory when someone deletes the last LLM profile that uses it.

An `agy` agent can stop without a restart. Its access token lasts about an hour, and the server needs the open keychain to renew it. The same can happen with Codex, whose token lasts about ten days. The old token works until it expires. Then the gateway refuses requests with status 403, and tells the agent's program not to try again. After a failed renewal, the server waits a minute. Then the next request starts another one.

### What to do

Log in at the Mac, or run `security unlock-keychain` as the server's user. The server can keep running. Wait a minute before you use the profile again, because until then `create` and `run` can repeat the old error. If the agent has given up by then, start it again. `claude --continue` takes up the last conversation in the same folder. In a trial with a stand-in for the provider, it sent that conversation, but nobody saw the turn finish.

### Not built yet

The plan is that `/readyz` reports a store that failed. If an agent is running, afakt pauses its work and tells the person.
