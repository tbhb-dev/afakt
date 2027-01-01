---
type: Architecture
title: Integration with afakt
description: Where the workflow engine needs other parts of afakt and how to justify each dependency.
x-afakt-id: 01mb6kpv6regttcnzp13pt5npy
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T17:52:33Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Integration with afakt, order: 21}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Integration with afakt

Keep the interpreter's dependencies on afakt small. What would justify a direct dependency instead of an adapter in the workflows module?

Suppose a step needs permission to change a [project](../project-management/index.md). Which part should consult the planned policy engine that uses [Cedar](../../../terms/cedar.md)? What should the interpreter see if the policy denies the change?

Could the same adapter report [faults](../../../terms/fault.md) and raise [alarms](../alarms/index.md)? Which events would it need for the [audit log](../audit/index.md) and [observability](../observability/index.md)?
