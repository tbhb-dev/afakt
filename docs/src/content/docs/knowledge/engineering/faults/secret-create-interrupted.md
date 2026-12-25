---
type: Fault
title: Something ends the creation of a secret partway
description: The person or the server stops while afakt checks or saves a new sign-in, so nobody knows if the secret exists.
x-afakt-id: 01mamwtq4je80shgkm4nssvx1q
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T00:39:00Z"
x-afakt-fault-step: create-secret
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: recover
x-afakt-fault-severity: 1
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 3
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/inbound/httpapi/newsecret_test.go#TestNewSecretCancelled"
    shows: stand-in
  - test: "internal/app/secrets/creator_test.go#TestCreatorCancelAndShutdown"
    shows: stand-in
  - test: "internal/bootstrap/server/signin_internal_test.go#TestStopWaitsForSave"
    shows: stand-in
  - test: "internal/bootstrap/server/signin_internal_test.go#TestSignInSurvivesRestart"
    shows: stand-in
  - test: "internal/app/secrets/service_test.go#TestRecover"
    shows: stand-in
  - test: "internal/cmd/afakt/llm/profile/create/create_test.go#TestSignIn"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/secrets/creator.go
    names: [Create, save, Shutdown, SaveLimit]
  - file: internal/app/secrets/service.go
    names: [insertHeld, Recover, sweep]
  - file: internal/adapter/outbound/vendortool/homes.go
    names: [Sweep]
  - file: internal/adapter/outbound/serverapi/client.go
    names: [send]
  - file: internal/cmd/afakt/llm/profile/create/create.go
    names: [save, remind]
---

# Something ends the creation of a secret partway

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Recover | 1 | 3 | 3 | Reproduced | Stand in |

To create a secret, the server checks the new value with the vendor's program, writes it into the keychain, and then adds a record to its database. During that time, the person can press Ctrl+C or close the terminal, and the server can stop or crash.

## Effect

The person doesn't get an answer, and the secret may exist all the same. A second try with the same name then fails with `secret-exists`. afakt can't overwrite a secret, so this never costs an old one. Anthropic still accepts the new Claude token, even if afakt didn't keep it. Severity is 1, because one request shows what happened.

## Cause

A person who gives up during a check, which can take 2 minutes, or [a server that crashes](server-crash.md). Probability is 3, a guess. What's left depends on the moment:

| What ends | During the check | During the save |
| --- | --- | --- |
| The command, or its terminal | Nothing | The whole secret |
| The server, after a stop | Nothing | The whole secret |
| The server, after a crash | The token's private folder in `sign-ins`, and the vendor's program | Nothing, a value without a record, or the whole secret |

Reproduced at `00763aa28` with `afakt server start` on Linux and stand-ins for the keychain and for `claude`. The requests came from afakt's own client. Since then, [`afakt llm profile create`](../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md#sign-in-to-claude) uses it. At `76113cb86`, Ctrl+C and a killed server during the check had the effects below on a Mac, with a stand-in for the whole server.

## Prevention

A server that gets a stop signal waits up to a minute for a save that has started.

The [command that runs agy](../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md#sign-in-to-agy) deletes its temporary home when it exits or receives an interrupt or termination signal.

## Detection

The error depends on how far the client got:

- **`server-unreachable`:** it never connected, so the secret doesn't exist. The message starts with `No afakt server answers on this computer`.
- **`server-stopped`:** the client had connected, but the answer was missing or incomplete. The message says `the server may have saved the token as`, or `the sign-in as` for `agy`, with the name of the new secret and the command that uses it.
- **`server-timeout`:** no answer came within three and a half minutes. The message has the same words.
- **`server-error` or [`version-mismatch`](server-older-than-afakt.md):** the client couldn't read the answer. The message has the same words.
- **After Ctrl+C:** the message has them too, and the exit status is 2.

The server logs nothing about a request whose client left.

## Handling

### What afakt does

The server ends a check when its client leaves, and deletes the token's folder. It finishes a save that has started. The next start after a crash ends the vendor's program if it still runs. Then it deletes the folder, and any value without a record. With a [locked keychain](keychain-locked.md), that value has to wait for another start.

### What to do

1. After a crash, start the server again, so that it cleans up.

2. Run the command in the message, which has `--secret`. If the token is there, the profile is ready. If it isn't, the command fails with `secret-not-found`.

3. After `secret-not-found`, wait a minute, because a save can still be going on, and try once more. Then leave out `--secret` to sign in again. You can paste the same token.

4. To give up the token, revoke it at [claude.ai/settings/claude-code](https://claude.ai/settings/claude-code). For an `agy` sign-in, look in your Google Account's settings. afakt can't revoke either.

### Not built yet

The command doesn't look for the secret by itself.
