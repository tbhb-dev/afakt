---
type: Architecture
title: Intermediate representation
description: What the interpreter needs from a checked definition and what it can derive for itself.
x-afakt-id: 01mb6k6zabe52bmwxjh1brs1q7
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T17:43:53Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Intermediate representation, order: 15}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Intermediate representation

A checker resolves a reference to an earlier step. What does the interpreter need to keep from that decision? How could it point back to the original reference if a value is missing?
