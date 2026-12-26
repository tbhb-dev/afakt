---
type: Asset
title: "The user's files and credentials (AF1)"
sidebar:
  order: 1
description: "The user's own files and credentials on the computer."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-26"
x-afakt-id: 01mafc4gsxfh9tj5m137106bys
x-afakt-label: AF1
x-afakt-asset-class: restricted
x-afakt-relations:
  protected-by:
    - ../controls/minimal-supervisor-environment.md
---

# The user's files and credentials (AF1)

The user's own files and credentials on the computer.

| Class | Crosses |
| --- | --- |
| Restricted | None |

## Location

The user's account ([Z3](../zones/user-account.md)). afakt sends a guest only what the user types or pipes to a command, and [the copy of a repository](repository-copy.md) that `create --repo` makes.

## When it's destroyed

afakt never destroys them.

## Controls

The supervisor gets none of the user's environment variables beyond two folders ([C8](../controls/minimal-supervisor-environment.md)). `afakt` and the supervisor can still read the files.
