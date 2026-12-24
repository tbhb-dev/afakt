---
type: Fault
title: The keychain asks again after an update of afakt
description: After an update of afakt, the server can't read a secret in the keychain until a person at the Mac allows it.
x-afakt-id: 01mamwtq4fegx8xnf5f2mgcztj
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T20:45:00Z"
x-afakt-fault-step: load-secret
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 4
x-afakt-fault-criticality: 8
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

# The keychain asks again after an update of afakt

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 4 | 8, critical | Read in code | Stand in |

The keychain gives a secret only to the program that stored it. Today's releases of afakt have an ad hoc signature, so macOS takes each new version for another program. It asks the person before that version may read an old secret.

## Effect

Model requests that need the secret fail until someone at the Mac answers. If nobody is there, such as at night, agents stop. The secret isn't lost. Severity is 2 for that reason.

## Cause

An update of afakt, or a build of your own. Each secret that an earlier version stored asks once. The window comes when the server first needs the value, and not when the server starts, because the start reads only the names. A server without a desktop session, such as one that someone started over SSH, can't show a window. Probability is 4, because this follows every update. This comes from the code at `00763aa28` and the design of the [secret store](../architecture/secrets/stores.md#macos). Nobody has recorded what macOS shows.

## Prevention

None.

## Detection

The Mac shows a window about `afakt` and an item whose name starts with `afakt/default/`. If nobody answers within 30 seconds, the error is `secret-store-locked`, with `the store is locked`, although the keychain is open. The server's log then has `secret store locked: nobody answered`. If someone refuses, or macOS can't show the window, it's `secret-store-denied`.

## Handling

### What afakt does

It stops waiting after 30 seconds. After a failure, it doesn't ask for the same secret again for a minute. Then the next model request asks again, which can open another window. Other secrets wait while a question is open, because the server makes one call to the keychain at a time. Once it has a value, the server keeps it in memory until it stops.

### What to do

After an update, load each secret while you're at the Mac. A request for its LLM profile does that:

```sh
curl --unix-socket ~/Library/Application\ Support/dev.afakt/run/server.sock \
  http://localhost/api/v1/llm-profiles/claude-code:primary
```

If the window names `afakt`, and you updated it since the last time, choose **Always Allow**. With **Allow**, macOS asks again after the next start of the server. If the window is gone, wait a minute and send the request again.

### Not built yet

The plan is a release with a fixed signature, which macOS recognizes after an update.
