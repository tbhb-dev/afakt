---
type: Fault
title: GitHub limits the calls of the App
description: GitHub allows the App no more requests for some time.
x-afakt-id: 01mb2gs2yeewvsqzhbcwyd7zh5
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T03:45:00Z"
x-afakt-fault-step: app-token
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 1
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 3
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: internal/adapter/outbound/forge/github/github_internal_test.go#TestRefusals
    shows: stand-in
  - test: internal/adapter/outbound/forge/github/pulls_internal_test.go#TestCallRefusals
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/forge/github/github.go
    names: [refusal, allowedAgain]
---

# GitHub limits the calls of the App

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 1 | 3 | 3 | Read in code | Stand in |

GitHub answers a request for a token, or about a pull, with a rate limit.

## Effect

The server can't get a token or open a pull for a while. People keep their work. Severity is 1, because a later try works.

## Cause

The App has gone over GitHub's limit for an hour, or for a shorter time. The server makes two requests for each caller, because it doesn't keep tokens for later use. Services limit busy callers from time to time, so probability is 3, a guess.

## Prevention

None.

## Detection

The error is `the forge allows no more calls for now`.

## Handling

### What afakt does

It returns the error with the time that GitHub gives, or one minute from now without one. It doesn't try again.

### What to do

Wait, and try again. If GitHub still refuses, wait up to an hour.

### Not built yet

The plan has a limiter that holds calls back until that time, and a cache of tokens.
