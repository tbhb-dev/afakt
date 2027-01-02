---
type: Term
title: workflow
x-afakt-id: 01mb6pkb2hfz4rg3gm6msjz6mq
description: A durable Temporal execution that moves a resource or piece of work through steps, waits, and restarts.
x-afakt-term-status: draft
tags: [workflows]
x-afakt-relations:
  distinct-from: [activity.md]
generated:
  by: antigravity/gemini-neon
  at: "2026-12-31T18:42:42Z"
---

Temporal replays workflow code after a restart, so that code must be deterministic and read settings only through its inputs. It delegates database reads, external requests, and retryable steps to [activities](activity.md). A waiting workflow doesn't need an operating system process, and it uses `ContinueAsNew` on long waits to bound its history.

In afakt's design, workflows run on the server's own Temporal worker with IDs derived from their subjects, such as `workload/<id>` or `work-item/<id>`, so at most one open run tracks each subject and new runs pick up from the database records. Examples include the [Workload workflow](workload-workflow.md) and the [agent dispatcher](agent-dispatcher.md). On `main`, `AgentLauncher` still runs on a worker's queue. See [Faults in workflows](../engineering/architecture/fdir/workflows.md) and [Common rules of the work management workflows](../engineering/architecture/work-management/workflows/common-rules.md).
