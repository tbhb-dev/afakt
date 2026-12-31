---
type: Fault
title: A signed commit shows as unverified
description: A commit has a signature, but GitHub shows it as unverified because of the committer address.
x-afakt-id: 01mb28e1dpezn98s7aagmaydtn
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:18:32Z"
x-afakt-fault-step: sign-commit
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: wrong-answer
x-afakt-fault-response: none
x-afakt-fault-severity: 3
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 6
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/adapter/outbound/secretprovider/githubpackages/provider.go
x-afakt-relations:
  handled-by: [../../../../../systems/server.yaml]
---

# A signed commit shows as unverified

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Server](../../../../../systems/server.yaml) | None | 3 | 2 | 6, critical | Assumed | No |

A [`gitSigning`](../../rfcs/0009-credential-brokering/signing.md#gitsigning) entry has a committer address that doesn't belong to the account with the key.

## Effect

GitHub shows the commits as unverified, although they have a signature. Severity is 3, because a person has to repair the entry and may have to make the commits again.

## Cause

Whoever creates the workload writes the address, and nothing compares it with the account.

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

Nobody has decided on a check of the address. A trial still has to show how GitHub treats such a commit.
