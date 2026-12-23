---
type: Security Assumption
title: "One person per account (A1)"
sidebar:
  order: 1
description: "One person uses the Mac account that runs afakt."
tags: [afakt, security, threat-model]
status: draft
updated: "2026-12-23"
x-afakt-id: 01mafc4gswfzbv5z51mmpbp7c6
x-afakt-label: A1
x-afakt-relations:
  relied-on-by:
    - ../boundaries/local-process-to-supervisor.md
---

# One person per account (A1)

One person uses the Mac account that runs afakt. [TB4](../boundaries/local-process-to-supervisor.md) relies on it.

## If it's wrong

Someone else could control that person's workloads.
