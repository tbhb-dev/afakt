---
type: Fault
title: The check of a new secret panics
description: The server's code for a vendor panics while it looks at a new value, and the request fails without a reason.
x-afakt-id: 01maykzj87e8b8r78d29rs31v0
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-28T15:24:00Z"
x-afakt-fault-step: create-secret
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: reproduced
x-afakt-tests:
  - test: "internal/app/secrets/secrets_test.go#TestCheck"
    shows: stand-in
  - test: "internal/app/secrets/secrets_test.go#TestCompletePanic"
    shows: stand-in
  - test: "internal/app/secrets/creator_test.go#TestCreatorProviderFailures"
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/app/secrets/secrets.go
    names: [Complete, Check, Prepare, guarded]
  - file: internal/support/safego/safego.go
    names: [Run, Go, Place]
  - file: internal/adapter/inbound/httpapi/secrets.go
    names: [secretProblem]
---

# The check of a new secret panics

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Reproduced | Stand in |

Before the server stores a new secret, its code for the vendor looks at the value and checks it. For a Claude or GitHub token, that asks the vendor. A defect in that code can panic. The server catches the panic, so it goes on running.

## Effect

The new secret doesn't exist, and you can use its name again. While the same input panics, nobody can add a secret of that type. Other secrets still work. Severity is 2, because a person has to wait for a fix or store the value without a check.

## Cause

A defect in the code for a vendor, or an answer from the vendor that the code doesn't expect. Nobody has seen one, so probability is 2, a guess. Reproduced at `f4a7102c8` on Linux with a real server, a stand-in for the keychain, and a stand-in for the Claude code that panicked while it cleaned the value, prepared the check, and checked. The server answered `/healthz` with status 200 after each. A test in the repository causes the same with a panic in a second goroutine.

## Prevention

None.

## Detection

The request to create the secret, or its dry run, gets `internal-error` with HTTP status 500. The message is only `the server's log says what failed`, which gives a person nothing to act on until they open the log of the server and look for the lines of that request. There, `recovered a panic` has the place in the code, and a `request failed` line has `internal-error`. afakt leaves out the value of the panic, which may quote a secret. [`afakt llm profile create`](../../../manual/reference/commands/afakt/afakt-llm-profile-create.1.md) shows the same code and message.

From reading the code, a panic in the renewal of an `agy` or Codex sign-in shows in the log line [`sign-in-not-renewed`](sign-in-not-renewed.md#detection) instead.

## Handling

### What afakt does

afakt catches the panic and stops the call. It also deletes the folder of the check. It doesn't store a secret.

### What to do

Report the place in the code from the server's log to afakt's maintainer, without the value. A Claude or `agy` secret can skip the check, if you send it to the API with `"skipCheck": true`. That doesn't help with a panic while the server cleans the value, because it always does that. A GitHub token needs the check.

### Not built yet

Nobody has decided how the answer should say that the server's code failed.
