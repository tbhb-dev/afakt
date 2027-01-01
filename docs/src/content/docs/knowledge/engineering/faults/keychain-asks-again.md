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
x-afakt-fault-leads-to: work-lost
x-afakt-fault-response: fail
x-afakt-fault-severity: 4
x-afakt-fault-probability: 1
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
  - file: internal/modules/secrets/internal/adapters/secretstore/osdrivers/macos/keychain_darwin.go
    names: [ForbidPrompts, Get, status]
  - file: internal/modules/secrets/internal/adapters/secretstore/store.go
    names: [Get, translate]
  - file: internal/modules/models/internal/app/llmprofile_cache.go
    names: [newCache, get]
---

# The keychain asks again when afakt's signature changes

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 4 | 1 | 4, critical | Read in code | Stand in |

The keychain gives a secret only to the program that stored it, and macOS recognizes that program by its signature. A program with another signature has to ask the person first.

## Effect

Model requests that need the secret fail until someone at the Mac answers, and `afakt workload create` and `run` with `--llm-profile` don't start a workload. The secret isn't lost.

After a restart, the server has to read each secret again. If nobody answers then, an agent that's at work stops. After `run --rm` or an agent launch, afakt removes the workload with the agent's files. Severity is 4, because people can lose that work.

## Cause

This comes from builds of your own. Each one has another ad hoc signature, so macOS doesn't connect it with a release or with your earlier builds. Release updates [aren't a cause](#prevention).

Each secret that the other program stored asks once. The window comes when the server first needs the value, and not when the server starts, because the start reads only the names. A server without a desktop session, such as one that someone started over SSH, can't show a window. Probability is 1, a guess, because only people who build afakt themselves get there. This comes from the code at `00763aa28` and the design of the [secret store](../architecture/secrets/stores.md#macos). Nobody has tried it with a build of their own, or recorded what macOS shows.

## Prevention

Releases have the signature of one developer and a fixed identifier for each program, which `ci/release/macos-sign.sh` sets. macOS recognizes the next release by them.

Somebody tried that on December 25, 2026, on a Mac with its real login keychain and a made-up token. The server of release `v0.1.0-dev.4240+9ea824d` stored the token. The server could read it after two restarts, and after the update to `v0.1.0-dev.4251+d9749d6`. macOS didn't ask at any point. Both programs had the signature of the same developer and the identifier `dev.tbhb.afakt-server`.

## Detection

The Mac shows a window about `afakt` and an item whose name starts with `afakt/deployment_`. If nobody answers within 30 seconds, a model request fails with status 503 and `secret-store-unanswered`, with the message `the keychain didn't answer in time`, which goes on to say that a person has to choose **Always Allow** in the Mac's window. In the server's log, you then find `secret store didn't answer in time`. If someone refuses, or macOS can't show the window, the status is 503 too, with `secret-store-denied` and `the secret store refused access`.

A `GET` request for the LLM profile succeeds in both cases, with status 200. Its answer has the same code as the `stateReason`.

`afakt llm profile create` with a secret that another build stored meets this too. The profile then exists, but isn't ready. After a refusal, the message says `macOS refused access to its secret`. Without an answer, it says `Its secret is saved, but the keychain didn't answer in time`. `create` and `run` with `--llm-profile` fail with `profile-not-ready`, which ends with `secret-store-unanswered` or `secret-store-denied`.

## Handling

### What afakt does

It stops waiting after 30 seconds. The window may still be there. A save without an answer can still write its value later, although the server didn't create the secret. At its next start, the server deletes that value. After a failure, it doesn't ask for the same secret again for a minute. Then the next model request asks again, which can open another window. Other secrets wait while a question is open, because the server makes one call to the keychain at a time. Once it has a value, the server keeps it in memory until it stops, or until someone deletes the last LLM profile with that secret.

During [a renewal](sign-in-not-renewed.md), the server waits while the keychain can still write the replacement. Shutdown bounds that wait, and database lock loss interrupts it. A later server can use a replacement that the keychain saved.

### What to do

After such a change, load the secret of each LLM profile while you're at the Mac. A request for the profile does that:

```sh
curl --unix-socket ~/Library/Application\ Support/dev.afakt/run/server.sock \
  http://localhost/api/v1/llm-profiles/claude-code:primary
```

If the window names `afakt`, and you changed the program since the last time, choose **Always Allow**. With **Allow**, macOS asks again after the server's next start. For an `agy` or `codex` profile, expect that at the next [renewal of the sign-in](sign-in-not-renewed.md) too, because it reads the keychain again. If nobody answers then, model requests fail with `sign-in-not-renewed` once the access token has expired.

Is the window gone? Wait a minute, and send the request again. That doesn't help a server without a desktop session, which needs a restart. With the built-in Temporal, a restart can also end a running agent launch. Without a folder for data, it [loses all launches and their results](agent-result-lost.md#what-to-do). Save the results that you need first. Then start the server again from a terminal on the Mac's desktop. With the built-in Temporal, follow [the steps for its launches and workers](agent-result-lost.md#what-to-do) after it.

### Not built yet

The plan is that builds of your own have a fixed signature too.
