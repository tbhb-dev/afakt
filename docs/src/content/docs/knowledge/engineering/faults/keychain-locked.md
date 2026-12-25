---
type: Fault
title: The Mac locks its keychain
description: The server can't read or keep secrets until someone opens the keychain on the Mac.
x-afakt-id: 01mam1k3znf8hsqckt6g7n8p0e
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T00:33:00Z"
x-afakt-fault-step: load-secret
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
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
x-afakt-code:
  - file: internal/adapter/outbound/secretstore/keychain_darwin.go
    names: [unlocked]
  - file: internal/adapter/outbound/secretstore/store.go
    names: [call, promptLimit]
  - file: internal/bootstrap/server/secrets.go
    names: [startSecrets]
  - file: internal/app/llmprofiles/cache.go
    names: [failurePause]
  - file: internal/cmd/afakt/llm/profile/create/create.go
    names: [notReady]
  - file: internal/cmd/afakt/llm/profile/create/signin.go
    names: [explain]
---

# The Mac locks its keychain

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Reproduced | Real service, Stand in |

On a Mac, the server keeps the values of secrets in the login keychain of its user. macOS opens that when the person logs in, and can lock it again while the server runs.

## Effect

Nobody can create a secret, and the server can't load one that isn't in its memory. [`afakt llm profile create`](../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md) then creates a profile that isn't ready. Once agents run, those that need such a secret can't send model requests. Severity is 2 for that reason.

## Cause

Someone locked the keychain, or set it to lock after a time or when [the Mac sleeps](mac-sleeps.md). A server that someone starts over SSH, before anyone has logged in at the Mac, may find it locked too. Nobody has tried that. Reproduced at `8b067635d` with a stand-in for the keychain. At `00763aa28`, a request for a new secret failed the same way, with a stand-in too. A test in the repository locks a real one. Probability is 2, a guess.

## Prevention

None.

## Detection

A request that creates a secret gets `secret-store-locked`. `afakt llm profile create` fails with the same code. During a sign-in, its message also mentions the question that macOS may show on the Mac's screen. With a saved secret, it says that the profile exists and how to go on. After afakt's signature changed, the same error can have [another reason](keychain-asks-again.md). The server's log has `secret recovery incomplete`, with `secret store locked`, if that happened before the start. On Linux and Windows, the same line says `secret store unavailable` at each start, because afakt has no store for secrets there yet. Later, an agent's program would show `secret-store-locked`, with `the secret store is locked`.

## Handling

### What afakt does

The server starts anyway, and skips the cleanup of half-created secrets until its next start. A locked keychain fails at once, without a window. If macOS does open a window and nobody answers it within 30 seconds, that counts as locked too. Requests for other secrets wait until then.

After such a failure, the LLM gateway refuses requests with that secret for a minute, even if someone opens the keychain in the meantime. Then it tries again. Each refusal has `Retry-After: 5`, and the agent's program tries again by itself. In a trial, Claude Code went on for 193 seconds and Codex for 145. If the keychain is open by then, and the minute is over, the agent goes on by itself. With a stand-in for the keychain that opened after 7 seconds, Claude Code 2.1.346 finished its turn after 85 seconds. The server keeps a secret in memory until it stops, so this affects agents after a restart of the server.

### What to do

Log in at the Mac, or run `security unlock-keychain` as the server's user. You don't have to restart the server afterward. If the agent has given up by then, start it again. `claude --continue` goes on with the last conversation in the same folder.

### Not built yet

The plan is that `/readyz` reports a store that failed. If an agent is running, afakt pauses its work and tells the person.
