---
type: Security Control
title: "No programs from a repository (C17)"
sidebar:
  order: 17
description: "While afakt copies a repository, Git doesn't start the programs that it names, or connect to a remote."
tags: [afakt, security, controls]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mapsahjmf4694pt25nt8msm0
x-afakt-label: C17
x-afakt-tested: automated
x-afakt-relations:
  mitigates:
    - ../threats/repository-code-on-the-host.md
x-afakt-code:
  - file: internal/adapter/outbound/gitbundle/git.go
    names: [find, runTo]
  - file: internal/adapter/outbound/gitbundle/head.go
    names: [head]
  - file: internal/adapter/outbound/gitbundle/bundle.go
    names: [bundle]
x-afakt-requirements:
  - id: no-named-program
    text: Git doesn't start a program that the repository's settings name.
    evidence:
      - test: internal/adapter/outbound/gitbundle/head_internal_test.go#TestNothingRuns
        shows: stand-in
  - id: no-connection
    text: Git doesn't use a remote, even if the repository allows it or an object is missing.
    evidence:
      - test: internal/adapter/outbound/gitbundle/git_internal_test.go#TestRunProtects
        shows: stand-in
      - test: internal/adapter/outbound/gitbundle/bundle_internal_test.go#TestMissingObject
        shows: stand-in
  - id: absolute-path
    text: A Git program in the current folder doesn't start.
    evidence:
      - test: internal/adapter/outbound/gitbundle/git_internal_test.go#TestFindRefusesRelativeEntries
        shows: stand-in
---

# No programs from a repository (C17)

| Satisfies | Mitigates | Tested |
| --- | --- | --- |
| None | [R12](../threats/repository-code-on-the-host.md) | Yes |

## How it works

In the repository itself, `afakt` runs only `git rev-parse`, which reads the commit's ID and the place of the objects. Everything else happens in a temporary folder. `afakt` makes a new, empty repository there, which can read the first one's objects but doesn't have its settings.

`afakt` turns off every protocol of Git, which means that Git can't fetch anything. It also removes the `GIT_` variables of the user's shell, and refuses a Git older than 2.45.0.

## Requirements

| What must be true | Tests |
| --- | --- |
| Git doesn't start a program that the repository's settings name. | `TestNothingRuns` |
| Git doesn't use a remote, even if the repository allows it or an object is missing. | `TestRunProtects`, `TestMissingObject` |
| A Git program in the current folder doesn't start. | `TestFindRefusesRelativeEntries` |

## Limits

- `TestNothingRuns` tries a fixed list of settings. A newer Git can have others.
- `git rev-parse` still reads the settings in the user's own `~/.gitconfig`. No test covers programs that those name.
- Git itself has no sandbox ([R12](../threats/repository-code-on-the-host.md)).

## Source files

`find` and `runTo` in [`git.go`](../../../../../../../../internal/adapter/outbound/gitbundle/git.go) choose the Git program and its environment. `head` in [`head.go`](../../../../../../../../internal/adapter/outbound/gitbundle/head.go) runs in the repository, and `bundle` in [`bundle.go`](../../../../../../../../internal/adapter/outbound/gitbundle/bundle.go) in the temporary one.
