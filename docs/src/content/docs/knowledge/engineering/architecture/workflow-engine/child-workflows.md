---
type: Architecture
title: Child workflows
description: How a workflow starts another workflow and who can act on a child's behalf when its parent finishes.
x-afakt-id: 01mb6k6zabercsb4fagmxxacmp
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T17:43:53Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Child workflows, order: 13}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Child workflows

A parent finishes while a child still runs. Who can cancel the child or collect its result? Does the answer change if the parent continues in a new Temporal run?
