---
type: Term
title: auto-suspend delay
x-afakt-id: 01majrkvr6f15vkyjgc8yrh3qz
description: A retired word for the time after a workload's last use before afakt suspends its workspace.
x-afakt-term-status: retired
tags: [workloads]
x-afakt-synonyms:
  - label: park delay
    status: deprecated
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-29"
---

Only a conversation stops when idle, and only between turns. Its field `spec.idleTimeout`, 5 minutes by default, says when afakt [saves its memory](saved-memory.md). Nobody has built it. See [idle conversations](../engineering/architecture/workloads/instances.md#idle-conversations).
