---
type: Architecture
title: Workflow instance history
description: How an operator can trace a decision across retries and changes of run.
x-afakt-id: 01mb778efxew9rxvjpsbg4rmvd
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T23:33:59Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Instance history, order: 13.3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflow instance history

An operator sees two completed checks and a pending question. Can the operator tell which results the join counted, which [step visits](../../../terms/workflow-step.md) produced them, and why the [instance](instance-lifecycle.md) still waits?

A worker can test a guard without issuing a Temporal command. An Activity can make two attempts during one visit. Which observations belong in the history that afakt shows? How can a reader connect them to Temporal Event History and to receipts from the service that acted?

After a change of run, can a reader still distinguish the answer that ended a wait from a later correction? What should the reader see if the evidence is incomplete?
