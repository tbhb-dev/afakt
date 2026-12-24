---
type: Term
title: ACP adapter
x-afakt-id: 01majw4zwvesv9d11e6v6njnpt
description: The harness program that speaks ACP over its input and output.
x-afakt-term-status: approved
tags: [sessions, agents]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

afakt plans to run it in a workload container as the command of a launch. The [session owner](session-owner.md) speaks the [Agent Client Protocol](agent-client-protocol.md) with it, while the supervisor and the worker only pass the bytes on. afakt can't run a harness that way yet. The [VM control API](../engineering/architecture/workloads/vm-control-api.md) has the rules for the program.
