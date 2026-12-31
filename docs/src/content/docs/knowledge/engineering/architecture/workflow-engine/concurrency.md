---
type: Architecture
title: Concurrency
description: How parallel branches start and join, and which orders of events matter.
x-afakt-id: 01mb6k6zabern8mkqvh5yx8qpc
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T17:43:53Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Concurrency, order: 11}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Concurrency

Both checks finish before the interpreter takes another step. May either result decide the outcome? When can the workflow move on if only one check has finished?
