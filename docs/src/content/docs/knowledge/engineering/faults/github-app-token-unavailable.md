---
type: Fault
title: afakt can't get a token from a GitHub App
description: The server can't get an installation token from GitHub for a request of a workload.
x-afakt-id: 01mb28e1a6eevs56xecdz6v34e
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:18:32Z"
x-afakt-fault-step: request-token
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: internal/adapter/outbound/forge/github/github_internal_test.go#TestRefusals
    shows: stand-in
  - test: internal/adapter/outbound/forge/github/github_internal_test.go#TestSendsNothing
    shows: stand-in
  - test: internal/adapter/outbound/forge/github/github_internal_test.go#TestSilence
    shows: stand-in
x-afakt-code:
  - file: internal/adapter/outbound/forge/github/github.go
    names: [Token, sign, send, refusal]
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
---

# afakt can't get a token from a GitHub App

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

An entry of the kind [`githubAppInstallationToken`](../../rfcs/0009-credential-brokering/rules.md) or a `gitPush` with a `github-app` matches, and GitHub doesn't give the server a token.

## Effect

The clone or the push that needs the token can't go on with it. Severity is 2, because work stops until GitHub answers or a person fixes the App, without loss.

## Cause

GitHub doesn't answer, or the App's key in the secret is wrong. The App may also have no installation at the repository's owner, or its installation lacks a permission that afakt requests.

GitHub also refuses a good key when the computer's clock is wrong, because the statement that the server signs has times in it. A statement counts from one minute before the server makes it until eight minutes after. On December 30, 2026, GitHub also didn't take a made-up key for an App ID that doesn't exist: it answered 404 with `Integration not found`.

The probability is a guess.

## Prevention

Both requests to GitHub together get 30 seconds, and the server reads at most 256 KiB of each answer.

## Detection

The part that gets a token returns one of these errors. For a key that GitHub refuses, or that the server can't sign with, it's `the forge refused the App's key`. For a missing or suspended installation, a missing repository, or a missing permission, it's `the forge refused: check that the App has the repository and permissions`. Without a usable answer, it's `the forge doesn't answer or failed`. People can't see these errors yet, because afakt doesn't call that part.

## Handling

### What afakt does

The part that gets a token returns the error and doesn't try again. It leaves the key, the statement, the token, and GitHub's answer out of the error. afakt doesn't call that part yet.

### What to do

Nobody can reach this path today. With the error in hand:

1. For a refused key, check the computer's clock. Then check that the App ID and the key belong to the same App, and make a new key in the App's settings if GitHub no longer lists the old one.
2. For a refusal of the repository or permissions, check the repository's name. Then open the App's installations on GitHub, and install it, lift a suspension, or approve the permissions that wait for approval.
3. Without a usable answer, check that the server can reach `api.github.com` over HTTPS, and try again after a minute.

### Not built yet

Nobody has decided what the request gets then, or what the server records. In the plan for the forge port, the port tells the refusals apart and says when the clock is wrong. After repeated failures, it holds calls back.
