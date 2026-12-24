---
type: Term
title: workspace resume
x-afakt-id: 01majrkvr6f2mbwkepj03xqcyb
description: Bringing a suspended workspace back by giving its stored disks to a new workload.
x-afakt-term-status: approved
tags: [workloads]
x-afakt-synonyms:
  - label: resume
    status: admitted
    note: Where the context is clear.
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

The new workload has its own ID and gets the saved files, but nothing that was in the old one's memory. afakt plans to use the same container image digest as before the [suspension](workspace-suspension.md), and not to run the setup script again. Resume isn't built. See [suspend and resume](../engineering/architecture/workloads/lifecycle.md).
