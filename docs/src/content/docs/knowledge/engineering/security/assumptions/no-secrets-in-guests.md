---
type: Security Assumption
title: "No secrets in guests (A2)"
sidebar:
  order: 2
description: "The user doesn't paste or pipe secrets into a guest."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-23"
x-afakt-id: 01mafc4gswex6tkkdhypqjh0ep
x-afakt-label: A2
x-afakt-relations:
  relied-on-by:
    - ../boundaries/local-process-to-supervisor.md
---

# No secrets in guests (A2)

The user doesn't paste or pipe secrets into a guest. [TB4](../boundaries/local-process-to-supervisor.md) relies on it.

## If it's wrong

Hostile code in that guest can read them, though it has no network to send them over.
