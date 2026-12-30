---
type: Term
title: workload template
x-afakt-id: 01mb24efzwfesrk8easyvvv516
description: The metadata and workload specification from which the server creates a workload.
x-afakt-term-status: draft
tags: [workloads]
x-afakt-relations:
  derived-from: [../rfcs/archived/0008-workload-objects/index.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T00:08:53Z"
updated: "2026-12-29"
---

A `WorkloadTemplate` is part of another object's spec, at `spec.workload.template` of an [agent task](agent-task.md) or [agent conversation](agent-conversation.md). A caller can set any field of a [workload](workload.md) there, and the server refuses a value that contradicts the type. It has no name or version of its own, because afakt doesn't store templates. Nobody has built it. See [the template](../engineering/architecture/workloads/instances.md#the-template).
