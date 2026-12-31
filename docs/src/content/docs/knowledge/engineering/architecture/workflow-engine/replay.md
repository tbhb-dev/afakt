---
type: Architecture
title: Durability and replay
description: What the engine must keep across worker restarts and which choices replay must reproduce.
x-afakt-id: 01mb6k6zabfpq8krg2r8ptecyh
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T17:43:53Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Durability and replay, order: 14}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Durability and replay

A worker stops after the workflow chooses a branch but before the next step starts. What evidence lets a replacement recover that choice? Which changes to a definition or interpreter could change the result on replay?
