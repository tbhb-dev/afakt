---
type: Fault
title: Somebody renamed or moved a repository on GitHub
description: GitHub answers with a redirect to the new place, which afakt doesn't follow.
x-afakt-id: 01mb2gs2y3e3s8r4r89peb9ymw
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
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/forge/github/github.go
    names: [newClient, refusal]
---

# Somebody renamed or moved a repository on GitHub

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 2 | 4 | Read in code | Stand in |

A request has the old name or owner of a repository, and GitHub answers with the new address.

## Effect

The server can't get a token for the repository, or open a pull there. Severity is 2, because work on it stops until a person changes the name, without a loss.

## Cause

Somebody renamed the repository or moved it to another owner. A move is an unusual event, so probability is 2, a guess.

## Prevention

None.

## Detection

The error is `the repository was renamed or moved`.

## Handling

### What afakt does

It returns the error. It doesn't follow the redirect, because that would send the App's statement to an address that GitHub's answer chose.

### What to do

Give the repository's new owner and name where the old ones are.

### Not built yet

Nobody has decided whether afakt follows a repository that moved.
