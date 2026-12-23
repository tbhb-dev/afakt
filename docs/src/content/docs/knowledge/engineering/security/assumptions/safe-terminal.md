---
type: Security Assumption
title: "Safe terminal (A7)"
sidebar:
  order: 7
description: "A control sequence from a guest can't run code through the user's terminal."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-22"
x-afakt-id: 01mafc4gswedbrs5wft4tynwws
x-afakt-label: A7
x-afakt-relations:
  relied-on-by:
    - ../boundaries/guest-to-terminal.md
---

# Safe terminal (A7)

A control sequence from a guest can't run code through the user's terminal. [TB3](../boundaries/guest-to-terminal.md) relies on it.

## If it's wrong

Guest output can run code with the user's rights.
