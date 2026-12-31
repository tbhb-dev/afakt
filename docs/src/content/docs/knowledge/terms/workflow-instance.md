---
type: Term
title: workflow instance
x-afakt-id: 01mb6ndyfpfpft0js2ers992af
description: One execution of a workflow definition, with its own identity and state.
x-afakt-term-status: draft
tags: [workflows]
x-afakt-relations:
  distinct-from: [temporal-workflow-execution.md, workload-instance.md]
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T18:22:39Z"
updated: "2026-12-31"
---

Start the same [definition](workflow-definition.md) twice with identical inputs. Each instance can receive a different answer. A [Temporal Workflow Execution](temporal-workflow-execution.md) identifies work at the Temporal layer. Whether a new Temporal run continues the same instance depends on the [execution model](../engineering/architecture/workflow-engine/execution-model.md). A [workload instance](workload-instance.md) means one boot of a virtual machine.
