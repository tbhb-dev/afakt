---
type: Trust Zone
title: "Temporal service (Z9)"
sidebar:
  order: 9
description: "The service that hands agent runs to workers."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-28"
x-afakt-id: 01maxjf8hhept8naavsvp84spx
x-afakt-label: Z9
---

# Temporal service (Z9)

The service that hands agent runs to the workers. It's built into `afakt-server`, unless the user gives the server the address of another one.

| Trust |
| --- |
| Trusted |

It has no sign-in. The model trusts everybody who can connect to it ([A1](../assumptions/trusted-computers.md)). For a service at another address, its operator decides who can.

## Boundaries

- Server and workers to Temporal ([TB12](../boundaries/server-and-workers-to-temporal.md))
