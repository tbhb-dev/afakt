---
type: Term
title: activity
x-afakt-id: 01mb6pkbfye3drr9dctzq6tv55
description: One retryable step that a Temporal workflow calls to interact with records and outside systems, or to wait for a change.
x-afakt-term-status: draft
tags: [workflows]
generated:
  by: antigravity/gemini-neon
  at: "2026-12-31T18:42:42Z"
---

Because a [workflow](workflow.md) replays its own code across restarts, only activities call the app layer or reach databases and external services. An activity has to be safe to run twice, since a worker can finish it and crash before Temporal records the outcome.

Each activity sets its retry policy, per-try time limit, and fault mapping, and long-waiting activities such as `AwaitEnd` send heartbeats instead of bounding total retries. On `main`, `RunHarness` runs an agent launch on a worker. In the design, server activities such as `MayStart` and workload lifecycle calls run on the server's Temporal worker. Outside workflows, the audit schema also uses the word for an action kind within an event class. See [Faults in workflows](../engineering/architecture/fdir/workflows.md#the-rules-in-a-workflow) and [Activities of the Workload workflow](../engineering/architecture/workloads/workflows/workload/activities.md).
