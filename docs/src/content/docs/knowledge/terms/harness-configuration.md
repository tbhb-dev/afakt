---
type: Term
title: harness configuration
x-afakt-id: 01majw4zvzet1txds1vxvcfqeg
description: The settings rendered for one harness run.
x-afakt-term-status: approved
tags: [agents]
x-afakt-relations:
  distinct-from: [agent-profile.md]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-24"
---

These are files for hooks, permissions, Model Context Protocol (MCP) servers, and the like. An [agent profile](agent-profile.md) lasts across launches and sets the defaults, while this configuration exists for one run. afakt plans to render it for each launch, but doesn't write one today. The [network credentials](../engineering/architecture/workloads/network-credentials.md) page shows the model settings that a harness is to get.
