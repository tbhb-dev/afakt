---
type: Security Control
title: "Only the checked-out commit (C18)"
sidebar:
  order: 18
description: "A copied repository contains the files of one commit, without its history or settings."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mapsahjqfqetnxwz7raf0seb
x-afakt-label: C18
x-afakt-tested: partial
x-afakt-relations:
  mitigates:
    - ../threats/data-sent-out-by-a-guest.md
x-afakt-code:
  - file: internal/adapter/outbound/gitbundle/bundle.go
    names: [New, bundle]
  - file: internal/bootstrap/localworkload/repository.go
    names: [createRepository, writeRepositoryMessage]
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
    text: The user sees what goes along before the workload starts.
    evidence:
      - test: internal/bootstrap/localworkload/repository_test.go#TestCreateRepository
        shows: stand-in
  - id: failed-copy
    text: A failed or canceled copy deletes the workload.
    evidence:
      - test: internal/bootstrap/localworkload/repository_test.go#TestCreateRepository
        shows: stand-in
  - id: in-the-guest
    text: A running guest gets this copy and nothing else from the repository.
    evidence: []
---

# Only the checked-out commit (C18)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R8](../threats/data-sent-out-by-a-guest.md) | In part |

## How it works

`afakt` makes a new commit with the same files and without a parent. Only that commit goes into the guest. Its message has the original commit's ID, and it keeps the original timestamp.

Before the virtual machine boots, `create` prints the commit's ID, the size of the copy, and the submodules that it left out.

## Requirements

| What must be true | Tests |
| --- | --- |
| The copy leaves out files that aren't in the commit, older commits, other branches, stashes, and settings. | `TestSecretsStay` |
| The copy doesn't have the author's name or email address. | `TestSecretsStay`, `TestBundle` |
| The user sees what goes along before the workload starts. | `TestCreateRepository` |
| A failed or canceled copy deletes the workload. | `TestCreateRepository` |
| A running guest gets this copy and nothing else from the repository. | None |

## Limits

- Every file of the commit goes in. `afakt` doesn't search them for secrets ([A2](../assumptions/no-secrets-in-guests.md)).
- A file of the commit can still have the author's name or address in it, such as `AUTHORS`.
- Deleting the workload after a failed copy can fail too. `create` then says so, and the workload or some of its files stay on the computer.
- After a `kill -9` of `create`, the workload can keep running, with a part of the copy or the whole copy.

## Source files

`New` and `bundle` in [`bundle.go`](../../../../../../../../internal/adapter/outbound/gitbundle/bundle.go) make the copy. `createRepository` and `writeRepositoryMessage` in [`repository.go`](../../../../../../../../internal/bootstrap/localworkload/repository.go) print the message, start the workload, and delete it after a failure.
