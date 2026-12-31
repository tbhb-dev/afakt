---
type: Security Control
title: "Only the chosen commit (C18)"
sidebar:
  order: 18
description: "A workload gets the chosen commit of a repository with its history, without other branches, uncommitted changes, or the host's Git settings."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-28"
x-afakt-id: 01mapsahjqfqetnxwz7raf0seb
x-afakt-label: C18
x-afakt-tested: partial
x-afakt-relations:
  mitigates:
    - ../threats/data-sent-out-by-a-guest.md
x-afakt-code:
  - file: internal/adapter/outbound/gitbundle/bundle.go
    names: [makeBundle, bundle]
  - file: internal/app/workload/repository.go
    names: [createWithRepository, writeRepositoryMessage]
  - file: internal/app/agent/launch.go
    names: [Submit]
  - file: internal/app/agent/repositories.go
    names: [Repositories]
x-afakt-requirements:
  - id: nothing-else
    text: The copy leaves out what the commit and its history don't have, such as uncommitted files, other branches, stashes, and settings.
    evidence:
      - test: internal/adapter/outbound/gitbundle/bundle_internal_test.go#TestSecretsStay
        shows: stand-in
  - id: message-first
    text: "`create` shows what goes along before the workload starts."
    evidence:
      - test: internal/app/workload/repository_internal_test.go#TestCreateRepository
        shows: stand-in
  - id: named-commit
    text: An agent launch gets only the commit that its request names by its whole ID.
    evidence:
      - test: internal/adapter/outbound/gitbundle/head_internal_test.go#TestCommitName
        shows: stand-in
      - test: internal/app/agent/repositories_test.go#TestRepositories
        shows: stand-in
  - id: failed-copy
    text: On `main`, a failed or canceled copy deletes the workload.
    evidence:
      - test: internal/app/workload/repository_internal_test.go#TestCreateRepository
        shows: stand-in
  - id: in-the-guest
    text: A running guest gets this copy and nothing else from the repository.
    evidence: []
---

# Only the chosen commit (C18)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R8](../threats/data-sent-out-by-a-guest.md) | In part |

## How it works

`afakt` puts the chosen commit and its history into a Git bundle with one ref. That commit keeps its ID. In the guest, `HEAD` points straight at it, and Git there doesn't have a branch. For a shallow repository, or one that lacks objects of the history, `afakt` doesn't make a copy. A [`folder` workspace](../../architecture/workspaces/volume.md#folder) of the design gets the same.

`create --repo` takes the checked-out commit. A request for an agent launch has a folder and the whole ID of a commit, and the server takes only that one. The launch's worker can fetch it once.

Before the virtual machine boots, `create` prints the commit's ID, the size of the copy, and the submodules that it left out.

The guest also has [`workspace.checkout`](../../architecture/workloads/vm-control-api.md#checkout-of-a-commit), which hosts don't use yet. It takes one bundle of the size that the host announces. `TestCheckout` and `TestCheckoutFails` run it with a stand-in for containerd. They show that the workspace then has the files of the requested commit, or that the workload never starts its command. The host's side isn't part of them, so the requirement about a running guest still has no test.

## Requirements

| What must be true | Tests |
| --- | --- |
| The copy leaves out what the commit and its history don't have, such as uncommitted files, other branches, stashes, and settings. | `TestSecretsStay` |
| `create` shows what goes along before the workload starts. | `TestCreateRepository` |
| An agent launch gets only the commit that its request names by its whole ID. | `TestCommitName`, `TestRepositories` |
| On `main`, a failed or canceled copy deletes the workload. | `TestCreateRepository` |
| A running guest gets this copy and nothing else from the repository. | None |

## Limits

- Every file of the commit and of each earlier commit goes in. `afakt` doesn't search them for secrets ([A2](../assumptions/no-secrets-in-guests.md)). **A secret in any earlier commit, also one that a later commit removed, goes into the guest,** and a guest with open egress can send it out ([R8](../threats/data-sent-out-by-a-guest.md)).
- Each commit's message, and the name and email address of each author and committer, go in too. A guest can send them out the same way.
- The sender of a request doesn't have to see what goes along.
- In the design, a workload stays after a failed copy, and a person can look at it.
- On `main`, deleting the workload after a failed copy can fail too. `create` then says so, and the workload or some of its files stay on the computer.
- After a `kill -9` of `create`, the workload can keep running, with a part of the copy or the whole copy.

## Source files

`makeBundle` and `bundle` in [`bundle.go`](../../../../../../../../internal/adapter/outbound/gitbundle/bundle.go) make the copy. `createWithRepository` and `writeRepositoryMessage` in [`repository.go`](../../../../../../../../internal/app/workload/repository.go) print the message, start the workload, and delete it after a failure. `Submit` in [`launch.go`](../../../../../../../../internal/app/agent/launch.go) checks the commit of a request, and `Repositories` in [`repositories.go`](../../../../../../../../internal/app/agent/repositories.go) gives it out.
