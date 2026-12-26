---
type: Threat
title: "Code from a repository run on the computer (R12)"
sidebar:
  order: 12
description: "A repository gets its own code to run on the computer while afakt copies it."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mapsahjgf2jaddnn3deys0z7
x-afakt-label: R12
x-afakt-threat-severity: critical
x-afakt-threat-likelihood: unlikely
x-afakt-threat-risk: high
x-afakt-layers: [L4]
x-afakt-asi: [T11]
x-afakt-relations:
  carried-out-by:
    - ../actors/repository-author.md
---

# Code from a repository run on the computer (R12)

| Severity | Likelihood | Risk | Layers | Taxonomy | Actors |
| --- | --- | --- | --- | --- | --- |
| Critical | `Unlikely` | High | L4 | T11 | [TA5](../actors/repository-author.md) |

## Attack

The user runs `create --repo` on a repository that they don't trust. `afakt` starts the user's own Git there, before the virtual machine boots. A repository's settings can name programs for Git to start, such as a hook or a file filter. Its objects can also contain crafted bytes that look for a bug in Git.

## Controls

`afakt` only uses Git commands that start none of these programs, and allows Git no connection ([C17](../controls/no-programs-from-a-repository.md)).

## Residual

Git reads the repository's objects with all the user's rights and without a sandbox. Whoever finds a bug there gets the user's account. The user has to keep Git up to date.

This is about the copy only. If the user runs other Git commands in the same folder, the repository's settings apply to them.
