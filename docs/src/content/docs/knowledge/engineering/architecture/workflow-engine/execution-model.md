---
type: Architecture
title: Execution model
description: How the interpreter and the Temporal workflow divide the work of running a definition.
x-afakt-id: 01mb6k6zabe4vshysxvx0w3at9
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T17:43:53Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Execution model, order: 16}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Execution model

The proposed module puts the runtime in `modules/workflows/internal/runtime` and the Temporal workflow in `modules/workflows/internal/workflows`. When a timer expires, what does the Temporal workflow pass to the runtime? What does it get back?
