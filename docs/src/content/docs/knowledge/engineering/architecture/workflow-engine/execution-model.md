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

The [Temporal execution foundations](temporal-foundations.md) describe what the Go interpreter can use. When a timer expires while an answer waits in a Signal channel, how does the interpreter choose the next transition? Which commands does it issue, and which choices must replay reproduce?
