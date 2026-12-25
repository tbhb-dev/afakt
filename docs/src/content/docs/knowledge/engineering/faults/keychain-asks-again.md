---
type: Fault
title: The keychain asks again when afakt's signature changes
description: The server has another signature than the program that stored a secret, so a person at the Mac has to allow it to read the secret.
x-afakt-id: 01mamwtq4fegx8xnf5f2mgcztj
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T00:39:00Z"
x-afakt-fault-step: load-secret
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: "internal/adapter/outbound/secretstore/store_test.go#TestUnanswered"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/secretstore/keychain_darwin.go
    names: [add, get, status]
  - file: internal/adapter/outbound/secretstore/store.go
    names: [bounded, promptLimit]
  - file: internal/app/llmprofiles/cache.go
    names: [failurePause]
---

# The keychain asks again when afakt's signature changes

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

The keychain gives a secret only to the program that stored it, and macOS recognizes that program by its signature. A program with another signature has to ask the person first.

## Effect

Model requests that need the secret fail until someone at the Mac answers. If nobody is there, such as at night, agents stop. The secret isn't lost. Severity is 2 for that reason.

## Cause

- **You change between a release and a build of your own.** Your own build has an ad hoc signature, which is different for each build.
- **You update from a release before December 23, 2026.** Those had an ad hoc signature too.

Each secret that the other program stored asks once. The window comes when the server first needs the value, and not when the server starts, because the start reads only the names. A server without a desktop session, such as one that someone started over SSH, can't show a window. Probability is 2, a guess, because an update from one release to the next shouldn't cause it. This comes from the code at `00763aa28` and the design of the [secret store](../architecture/secrets/stores.md#macos). Nobody has recorded what macOS shows.

## Prevention

Releases have the signature of one developer and a fixed identifier for each program, which `.github/release/macos-sign.sh` sets. macOS should recognize the next release by them. Nobody has tried that with a stored secret yet.

## Detection

The Mac shows a window about `afakt` and an item whose name starts with `afakt/deployment_`. If nobody answers within 30 seconds, a model request fails with status 503 and `secret-store-locked`, with the message `the secret store is locked`, although the keychain is open. The server's log then has `secret store locked: nobody answered`. If someone refuses, or macOS can't show the window, the status is 503 too, with `secret-store-denied` and `the secret store refused access`.

A `GET` request for the LLM profile succeeds in both cases, with status 200. Its answer has the same code as the `state_reason`.

## Handling

### What afakt does

It stops waiting after 30 seconds. The window may still be there. After a failure, it doesn't ask for the same secret again for a minute. Then the next model request asks again, which can open another window. Other secrets wait while a question is open, because the server makes one call to the keychain at a time. Once it has a value, the server keeps it in memory until it stops.

### What to do

After such a change, load each secret while you're at the Mac. A request for its LLM profile does that:

```sh
curl --unix-socket ~/Library/Application\ Support/dev.afakt/run/server.sock \
  http://localhost/api/v1/llm-profiles/claude-code:primary
```

If the window names `afakt`, and you changed the program since the last time, choose **Always Allow**. With **Allow**, macOS asks again after the next start of the server. If the window is gone, wait a minute and send the request again.

### Not built yet

The design also has a fixed signature for builds of your own. In tbhb-dev/afakt#889, somebody still has to store a secret with one release and read it with the next one.
