---
type: Architecture
title: Extension points
description: How to add a kind of step and what the interpreter must know about it.
x-afakt-id: 01mb6kpv6rej4azqy2fg2cxhvk
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T17:52:33Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Extension points, order: 20}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Extension points

Suppose a team wants a new node type for a policy check. Could it register an operation with input and result types, or express the check in the [core language](core-language.md)? Which behavior would require a new rule in the interpreter?
