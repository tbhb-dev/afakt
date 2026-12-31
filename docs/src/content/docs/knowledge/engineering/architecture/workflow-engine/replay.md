---
type: Architecture
title: Durability and replay
description: What the engine must keep across worker restarts and which choices replay must reproduce.
x-afakt-id: 01mb6k6zabfpq8krg2r8ptecyh
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T23:33:59Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Durability and replay, order: 14}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Durability and replay

A worker stops after the workflow chooses a branch but before the next step starts. Can a replacement worker recover that choice if the interpreter has changed?

Suppose two checks finish before the workflow [continues as new](temporal-foundations.md#carry-an-open-question-into-a-new-run). A third branch still waits. Which parts of the [configuration](configuration.md) must the next run receive? Which can it recover from a durable record? Try the same answer on both sides of the handoff and check the original deadline.

Distinguish the evidence needed to resume from the [history an operator needs](instance-history.md). What if replay returns the expected result but the interpreter would send different arguments to a child?
