---
type: Fault
title: A workspace can't get its first files from the repository
description: The first fill of a workspace fails, because the repository or a ref in the spec is refused or missing.
x-afakt-id: 01mb27cd3wf7g8c1re7h5azfma
x-afakt-fault-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T01:00:10Z"
x-afakt-fault-step: create
x-afakt-fault-dormant: true
x-afakt-fault-leads-to: cannot-start
x-afakt-fault-response: none
x-afakt-fault-severity: 2
x-afakt-fault-probability: 2
x-afakt-fault-criticality: 4
x-afakt-fault-evidence: assumed
x-afakt-tests: []
x-afakt-code:
  - file: internal/guest/runtime/checkout_linux.go
x-afakt-relations:
  handled-by: [../../../../../systems/workload.yaml]
---

# A workspace can't get its first files from the repository

| System | Response | Severity | Probability | Criticality | Evidence | Tested |
| --- | --- | --- | --- | --- | --- | --- |
| [Workload](../../../../../systems/workload.yaml) | None | 2 | 2 | 4 | Assumed | No |

The first instance of a workload [fills its workspace](../architecture/workspaces/volume.md#the-first-instance-only) from a Git repository, before the first container starts. That can fail.

## Effect

The command never runs, so nobody loses work. Severity is 2, because a person has to change the spec or the repository before a new workload gets past it.

## Cause

- afakt refuses the repository.
- A ref, a branch, or a commit in the spec isn't there.
- The files don't fit on the disk of the workspace.

The probability is a guess.

## Prevention

None.

## Detection

None, because nothing can report it yet. The design gives each case a reason on the instance: `RepositoryRefused`, `RefNotFound`, `BranchNotFound`, `CommitNotFound`, or `WorkspaceFull`.

## Handling

### What afakt does

Nothing yet, because this part isn't built.

### What to do

Nothing yet, because nobody can reach this path.

### Not built yet

The plan ends the instance as `Failed` with its reason, and keeps the workload until its retention time deletes it. If a fill stops halfway, the guest empties the workspace and does it again.
