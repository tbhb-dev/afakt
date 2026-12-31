---
type: Architecture
title: Workflow configuration
description: What the interpreter needs to determine which transitions an instance can take next.
x-afakt-id: 01mb778efmfh194k4mbv4vvtgg
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T23:33:59Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Configuration, order: 13.2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflow configuration

A [program](intermediate-representation.md) specifies two checks and a question. In one [instance](instance-lifecycle.md), both checks have finished and a third branch waits for the answer.

| Part of the configuration | What the next step depends on |
| --- | --- |
| Control | Which branches wait at the join? |
| Data | Can the join use both results? |
| Waits | What question and deadline still apply? |
| Outstanding work | Could a retry still write to the workspace? |

Deliver the same answer on both sides of a change of run. Compare the [permitted transitions](computational-model.mdx#computation) before and after [recovery](replay.md). What evidence lets the interpreter count the answer once?
