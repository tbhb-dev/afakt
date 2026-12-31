---
type: Fault
title: GitHub doesn't have the new signing key yet
description: After a rotation of a signing key, commits that the new key signs show as unverified until a person adds the public key to GitHub.
x-afakt-id: 01mb28e1d4fxkay9m27ymkkxka
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:18:32Z"
x-afakt-fault-step: sign-commit
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: work-blocked
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/secretprovider/githubpackages/provider.go
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
---

# GitHub doesn't have the new signing key yet

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 2 | 2 | 4 | Assumed | No |

A person creates or rotates an `ssh-key`, and [the new key signs for each instance that starts afterward](../../rfcs/0010-secret-types/create.md#rotation). Instances that already run and can sign go on with the old key until they end (proposed). GitHub doesn't have the new public half yet.

## Effect

GitHub shows commits that the new key signs as unverified, and a repository that requires signatures refuses their push. Severity is 2, because work stops until a person adds the key, without loss.

## Cause

Adding the key to the account is a step by hand, which a person can forget or do late.

The probability is a guess.

## Prevention

None.

## Detection

None, because nothing can report it yet. A person sees commits without the mark for verified on GitHub.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan has the command print the public key and say to add it to the account now.
