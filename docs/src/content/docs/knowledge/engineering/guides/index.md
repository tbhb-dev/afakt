---
type: Index
title: Engineering guides
sidebar:
  label: Overview
description: How to follow the engineering rules, with commands, steps, and examples.
tags: [afakt, engineering]
status: stable
updated: "2026-12-24"
---

# Engineering guides

The [rules](/knowledge/engineering/rules/) say what to do and how to verify it. A guide explains how, where a rule needs more than a sentence.

- [How to check fault handling](fault-handling.md): which automatic check each rule gets, and what stays with a reviewer.
- [How to check Go code](go.md): which checks read which code, and how to lint only your changed packages.
- [How to test Go code](go-testing.md): properties, real boundaries, time, and coverage.
- [How to check for secrets](security.md): what each scan reads, and what to do after a push with a secret.
- [How to handle a known vulnerability](vulnerabilities.md): the deadline for each case, and how to look a version up.
