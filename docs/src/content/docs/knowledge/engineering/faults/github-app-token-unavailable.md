---
type: Fault
title: GitHub doesn't answer a request for a token in a usable way
description: GitHub can't be reached, fails, or answers in a form that afakt can't read.
x-afakt-id: 01mb2gs2z1fzrbhvnxtwq7sgf0
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T03:45:00Z"
x-afakt-fault-step: app-token
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: fail
x-afakt-fault-severity: 2
x-afakt-fault-probability: 3
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: read-in-code
x-afakt-tests:
  - test: internal/adapter/outbound/forge/github/github_internal_test.go#TestRefusals
    shows: stand-in
  - test: internal/adapter/outbound/forge/github/github_internal_test.go#TestSilence
    shows: stand-in
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/forge/github/github.go
    names: [Token, send, refusal]
---

# GitHub doesn't answer a request for a token in a usable way

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 3 | 6, critical | Read in code | Stand in |

The server sends GitHub a request for a token, and doesn't get an answer that it can use.

## Effect

The server can't push or open a pull request. People keep their work. Severity is 2, because a person has to start the work again once GitHub answers.

## Cause

The network or GitHub is down, GitHub fails on its side, or an answer is longer than 256 KiB or lacks a value. Services on the internet have outages from time to time, so probability is 3, a guess.

## Prevention

Both requests together get 30 seconds. The server reads at most 256 KiB of an answer.

## Detection

The error is `the forge doesn't answer or failed`.

## Handling

### What afakt does

It returns the error with a time one minute from now, and doesn't try again. It leaves GitHub's answer and the network's error out of its own error, because either can contain a token or the App's statement. For that reason, the error doesn't say which cause applies.

### What to do

Check that the server's computer can reach `api.github.com` over HTTPS. Try again after a minute.

### Not built yet

The plan has a breaker that stops calls after repeated failures.
