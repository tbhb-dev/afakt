---
type: Fault
title: Something ends the creation of a secret partway
description: The person or the server stops while afakt checks or saves a new sign-in, so nobody knows if the secret exists.
x-afakt-id: 01mamwtq4je80shgkm4nssvx1q
x-afakt-fault-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T00:39:00Z"
x-afakt-fault-step: create-secret
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: recover
x-afakt-fault-severity: 1
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/adapter/inbound/httpapi/newsecret_test.go#TestNewSecretCancelled"
    shows: stand-in
  - test: "internal/app/secrets/creator_test.go#TestCreatorCancelAndShutdown"
    shows: stand-in
  - test: "internal/bootstrap/server/secrets_internal_test.go#TestStopWaitsForSave"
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
| [Server](../../../../../systems/server.yaml) | Recover | 1 | 4 | 4 | Reproduced | Stand in |

To create a secret, the server checks the new value with the vendor's program, writes it into its store of secret values, and then adds a record to its database. With [`AFAKT_SECRET_KEY_FILE`](../architecture/secrets/stores.md), that store is the database, which keeps the value encrypted. Without it, the store is the Mac's keychain, and on Linux and Windows the server can't create secrets. During that time, the person can press Ctrl+C or close the terminal, and the server can stop or crash. This page is about `afakt server start` and `afakt llm profile create`.

## Effect

The person may not get an answer, and the secret may exist all the same. A second try without `--secret` then fails. afakt can't overwrite a secret, so this never costs an old one. Anthropic still accepts the new Claude token, even if afakt didn't keep it. Severity is 1, because one request shows what happened.

## Cause

A check can take 2 minutes, and a person may give up or close the terminal in that time. The server can also stop or [crash](server-crash.md). People close terminals all the time, so probability is 4. What's left depends on the moment:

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

- **`server-unreachable`:** it couldn't connect. If the message starts with `No afakt server answers on this computer`, this try saved nothing. If it starts with `the server has the secret`, the secret exists, because the server stopped only after the save.
- **`cancelled`:** the server got a stop signal before the save, so the secret doesn't exist. The message is only `the request was cancelled`, and doesn't say that the server stopped.
- **`server-stopped`:** the client had connected, but the answer was missing or incomplete. The message says `the server may have saved the token as`, or `the sign-in as` for `agy`, with the name of the new secret and the command that uses it.
- **`server-timeout`:** no answer came within three and a half minutes. The message has the same words.
- **`server-error` or [`version-mismatch`](server-older-than-afakt.md):** the client couldn't read the answer. The message has the same words.
- **After Ctrl+C:** the message has them too, and the exit status is 2.

If the secret exists, a second try without `--secret` fails too. For Claude, the error is `secret-required`, with `An LLM profile needs a saved secret`. For `agy`, it's `secret-exists`, with `another secret has this name`.

The server logs nothing about a request whose client left.

## Handling

### What afakt does

The server ends a check when its client leaves, and deletes the token's folder. It finishes a save that has started. The next start after a crash ends the vendor's program if it still runs. Then it deletes the folder, and any value without a record. With a [locked keychain](keychain-locked.md), that value has to wait for another start.

### What to do

1. If the server crashed or stopped, start it again. After a crash, that also cleans up.

2. Run the command with `--secret`, if the message has one. If the token is there, the profile is ready. If it isn't, the command fails with `secret-not-found`.

3. After `secret-not-found`, wait a minute, because a save can still be going on, and try once more. Then leave out `--secret` to sign in again. You can paste the same token.

4. Without a command in the message, such as after `cancelled` or a closed terminal, run the same command as before. You can paste the same token. If it fails with `secret-required` or `secret-exists`, add `--secret claude-code-NAME` or `--secret agy-NAME`, with the name of the profile.

5. To give up the token, revoke it at [claude.ai/settings/claude-code](https://claude.ai/settings/claude-code). For an `agy` sign-in, look in your Google Account's settings. afakt can't revoke either.

### Not built yet

The command doesn't look for the secret by itself.
