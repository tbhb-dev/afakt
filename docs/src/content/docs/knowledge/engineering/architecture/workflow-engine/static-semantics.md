---
type: Architecture
title: Static semantics
description: Which mistakes the engine can detect before a workflow starts.
x-afakt-id: 01mb6k6zabffv8m86ghf12g4by
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T17:43:53Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Static semantics, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Static semantics

One branch produces a report and another skips the check. Can a later step read the report on both paths? What would a checker need to prove before it accepts the definition?
