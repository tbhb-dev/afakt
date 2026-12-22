---
type: Trust Zone
title: "The user's account (Z3)"
sidebar:
  order: 3
description: "afakt, each supervisor, the state folder, and the terminal."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gspebdr7gjrrwnt11n4
x-afakt-label: Z3
---

# The user's account (Z3)

`afakt`, each supervisor, the state folder, and the terminal.

| Trust |
| --- |
| Trusted |

It's one zone, because these processes and the user's other programs all have the same rights.

## Boundaries

- Guest to supervisor ([TB2](../boundaries/guest-to-supervisor.md))
- Guest to `afakt` and the terminal ([TB3](../boundaries/guest-to-terminal.md))
- Local process to supervisor ([TB4](../boundaries/local-process-to-supervisor.md))
- `afakt` to the registry ([TB5](../boundaries/command-to-registry.md))
