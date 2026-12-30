---
type: Fault
title: GitHub refuses a token of the App for a repository
description: The App isn't installed on the repository, is suspended, or lacks a permission.
x-afakt-id: 01mb2gs2xhf3y8yps4804dhe6g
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
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
x-afakt-code:
  - file: internal/adapter/outbound/forge/github/github.go
    names: [Token, refusal]
---

# GitHub refuses a token of the App for a repository

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | Fail | 2 | 3 | 6, critical | Read in code | Stand in |

GitHub accepts the App's key, but doesn't give a token for this repository with these permissions.

## Effect

The server can't push to the repository or open a pull request there. People keep their work. Severity is 2, because this work stops until a person acts.

## Cause

Nobody has installed the App on the repository, somebody has suspended or removed the installation, or the installation lacks a permission that the request names. A repository that doesn't exist looks the same. People forget an installation from time to time, so probability is 3, a guess.

## Prevention

None.

## Detection

The error is `the forge refused: check that the App has the repository and permissions`.

## Handling

### What afakt does

It returns the error, and doesn't try again. For each of these causes, the error reads the same, also when a permission is what's missing.

### What to do

1. Check that the repository's name is right.
2. On GitHub, open the installations of the App. Install it on the repository, lift a suspension, or approve the permissions that wait for approval.

### Not built yet

The plan tells a suspended installation, a missing repository, and a missing permission apart, and says which permission if GitHub does.
