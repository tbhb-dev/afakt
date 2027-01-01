---
type: Architecture
title: Effects
description: How a workflow requests work outside the interpreter and receives the result.
x-afakt-id: 01mb6k6zabejq8htt5dt629pnw
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T17:43:53Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Effects, order: 9}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Effects

A service returns a valid answer without confirming that it finished the work. What does the activity promise to report? How can the workflow distinguish the answer from evidence of completion?
