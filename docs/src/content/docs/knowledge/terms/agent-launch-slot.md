---
type: Term
title: agent launch slot
x-afakt-id: 01majrkvr6edqs2fsg1v47g57t
description: One of the limited places that a worker has for agent launches, held by one launch at a time.
x-afakt-term-status: approved
tags: [deployment, agents]
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T00:53:29Z"
updated: "2026-12-24"
---

afakt plans for each worker's number of slots to move between configured bounds. A launch waits for a slot before [placement](placement.md) picks its worker. Slots aren't built. The [runtime view](../engineering/architecture/06-runtime-view.md) shows where a launch waits.
