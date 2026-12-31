---
type: Architecture
title: Workflow management through the REST API
description: Which operations afakt should expose for workflow definitions and instances.
x-afakt-id: 01mb6nkgcxfv9tw0wf1pkn1h14
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T18:25:41Z"
tags: [afakt, workflows, architecture]
sidebar: {label: REST API, order: 22}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflow management through the REST API

An author edits a [workflow definition](../../../terms/workflow-definition.md) while an earlier revision still runs. What should afakt's [REST API](../04-solution-strategy.md#structure) let the author check or publish?

Consider a caller who needs to start a specific revision. How can the caller inspect or stop one [instance](../../../terms/workflow-instance.md)? Which operations, if any, also apply to [system workflows](../../../terms/system-workflow.md)?
