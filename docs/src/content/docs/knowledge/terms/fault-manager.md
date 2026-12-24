---
type: Term
title: fault manager
x-afakt-id: 01makgm46bfhm9xk6h7j017jrw
description: The part of the server that collects fault reports and responds to faults that affect more than one part of afakt.
x-afakt-term-status: draft
tags: [health]
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T07:53:37Z"
updated: "2026-12-24"
---

Each part of afakt handles its own [faults](fault.md) first, and reports them. Nobody has built the fault manager yet. The plan is in the design for [fault detection, isolation, and recovery](/knowledge/engineering/architecture/fdir/).
