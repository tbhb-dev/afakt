---
type: Security Control
title: "Only the chosen commit (C18)"
sidebar:
  order: 18
description: "A copied repository contains the files of one commit, without its history or settings."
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
    names: [CreateWithRepository, writeRepositoryMessage]
  - file: internal/app/agent/launch.go
    names: [Submit]
  - file: internal/app/agent/repositories.go
    names: [Repositories]
x-afakt-requirements:
  - id: nothing-else
    text: The copy leaves out files that aren't in the commit, older commits, other branches, stashes, and settings.
    evidence:
      - test: internal/adapter/outbound/gitbundle/bundle_internal_test.go#TestSecretsStay
        shows: stand-in
  - id: no-author
    text: The copy doesn't have the author's name or email address.
    evidence:
      - test: internal/adapter/outbound/gitbundle/bundle_internal_test.go#TestSecretsStay
        shows: stand-in
      - test: internal/adapter/outbound/gitbundle/bundle_internal_test.go#TestBundle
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
    text: A failed or canceled copy deletes the workload.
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

`afakt` makes a new commit with the same files and without a parent. Only that commit goes into the guest. Its message has the original commit's ID, and it keeps the original timestamp.

`create --repo` takes the checked-out commit. A request for an agent launch names a folder and the whole ID of a commit, and the server takes only that one. The launch's worker can fetch it once.

Before the virtual machine boots, `create` prints the commit's ID, the size of the copy, and the submodules that it left out.

## Requirements

| What must be true | Tests |
| --- | --- |
| The copy leaves out files that aren't in the commit, older commits, other branches, stashes, and settings. | `TestSecretsStay` |
| The copy doesn't have the author's name or email address. | `TestSecretsStay`, `TestBundle` |
| `create` shows what goes along before the workload starts. | `TestCreateRepository` |
| An agent launch gets only the commit that its request names by its whole ID. | `TestCommitName`, `TestRepositories` |
| A failed or canceled copy deletes the workload. | `TestCreateRepository` |
| A running guest gets this copy and nothing else from the repository. | None |

## Limits

- Every file of the commit goes in. `afakt` doesn't search them for secrets ([A2](../assumptions/no-secrets-in-guests.md)).
- The server can't tell whether the sender of a request has seen what goes along.
- A file of the commit can still have the author's name or address in it, such as `AUTHORS`.
- Deleting the workload after a failed copy can fail too. `create` then says so, and the workload or some of its files stay on the computer.
- After a `kill -9` of `create`, the workload can keep running, with a part of the copy or the whole copy.

## Source files

`makeBundle` and `bundle` in [`bundle.go`](../../../../../../../../internal/adapter/outbound/gitbundle/bundle.go) make the copy. `CreateWithRepository` and `writeRepositoryMessage` in [`repository.go`](../../../../../../../../internal/app/workload/repository.go) print the message, start the workload, and delete it after a failure. `Submit` in [`launch.go`](../../../../../../../../internal/app/agent/launch.go) checks the commit of a request, and `Repositories` in [`repositories.go`](../../../../../../../../internal/app/agent/repositories.go) gives it out.
