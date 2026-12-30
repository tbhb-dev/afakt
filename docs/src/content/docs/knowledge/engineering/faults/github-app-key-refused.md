---
type: Fault
title: GitHub refuses the key of the App
description: The server can't sign in to GitHub as its App, and can't get a token.
x-afakt-id: 01mb2gs2wxeqervecjqm07xckz
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T03:45:00Z"
x-afakt-fault-step: app-token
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
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/forge/github/github.go
    names: [Token, sign, refusal]
---

# GitHub refuses the key of the App

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

To get a token, the server signs a statement with the private key of its GitHub App. Either it can't sign with the key, or GitHub doesn't accept the statement.

## Effect

Calls that need a token of the App fail for every repository. People keep their work. Severity is 2, because work that needs GitHub stops until a person acts.

## Cause

The key isn't an RSA key in Privacy Enhanced Mail (PEM) format, it belongs to another App ID, or somebody has deleted it on GitHub. GitHub also refuses a good key when the computer's clock is wrong, because the statement has times in it: it starts a minute in the past and ends eight minutes later than now. For an App ID that doesn't exist, GitHub answered 404 with `Integration not found` to a made-up key, on December 30, 2026. Tests use a stand-in. Nobody has seen it with a real App, so probability is 2, a guess.

## Prevention

The statement starts a minute in the past, for a computer that's a little ahead of GitHub.

## Detection

The error is `the forge refused the App's key`.

## Handling

### What afakt does

It returns the error, and doesn't try again. The error leaves out the key and the statement.

### What to do

1. Check the computer's clock, and set it if it's wrong.
2. Check that the App ID and the key belong to the same App. In the App's settings on GitHub, make a new key if GitHub no longer lists the old one.

### Not built yet

The plan has a mark on the connection that stops its calls, a try every ten minutes, and an error that says when the clock is wrong.
