---
type: Term
title: agent harness
x-afakt-id: 01majw4zvwe8yveesay3qhk58m
description: The program that runs an agent.
x-afakt-term-status: approved
tags: [agents]
x-afakt-synonyms:
  - label: harness
    status: admitted
    note: Where the context is clear.
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-24T01:55:16Z"
updated: "2026-12-29"
---

Claude Code, Codex, and Antigravity (agy) are harnesses. In afakt's plan, one runs in a workload container as the main process of an [agent launch](agent-launch.md), and gets no more trust than the rest of the guest. Today, only a named [`afakt worker`](afakt-worker.md) on a Mac takes agent launches from Temporal. It runs them one at a time. A caller can start a launch through the server's Unix socket, but no `afakt` command does that yet. The result comes back on the same socket. To afakt, a harness that you run with `exec` is a command like any other. The [building block view](../engineering/architecture/05-building-block-view.md) shows where it sits.
