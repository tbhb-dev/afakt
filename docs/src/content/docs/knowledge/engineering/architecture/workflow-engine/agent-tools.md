---
type: Architecture
title: Workflow tools for agents
description: How agents could author and operate workflows through the command line and the Model Context Protocol (MCP).
x-afakt-id: 01mb6nkgcxe14vmp8mdkz5gt93
x-afakt-architecture-status: wip
generated:
  by: codex/gpt-6.3-astra
  at: "2026-12-31T18:25:41Z"
tags: [afakt, workflows, architecture]
sidebar: {label: Agent tools, order: 23}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Workflow tools for agents

An agent edits a workflow file. What should the [`af` command](../05-building-block-view.md#workload-guest-components-level-2) return if the agent refers to a step that no longer exists?

Later, the agent needs to explain why an instance is waiting. Which [API operation](rest-api.md) would make a useful tool on [afakt's MCP server](../mcp/index.md#choice-of-tools)? What can the agent see under its own identity?
