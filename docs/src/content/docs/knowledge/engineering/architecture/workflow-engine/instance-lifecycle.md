---
type: Architecture
title: Workflow instance identity and lifecycle
description: How to identify a workflow instance when Temporal starts a new run.
x-afakt-id: 01mb778ef8edtv83mnjgzczq95
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T23:33:59Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Instance lifecycle, order: 13.1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflow instance identity and lifecycle

Start the same [definition](../../../terms/workflow-definition.md) twice. In the first [instance](../../../terms/workflow-instance.md), two checks finish while a third branch waits for an answer. The workflow continues as new. Which identifiers connect the two Temporal runs? What keeps the second instance from accepting the first one's answer?

If the caller has a result but a check can still write, who can stop that work? When does the instance finish? Compare the [configuration](configuration.md) before and after the handoff.
