---
type: Architecture
title: Control flow
description: How a workflow chooses a path, repeats a step, and finishes.
x-afakt-id: 01mb6k6zabe05bvpcz16v2p2mt
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T17:43:53Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Control flow, order: 7}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Control flow

A failed check leads back to a repair. What determines whether another attempt can start? What outcome can the caller observe when the workflow reaches a limit?
