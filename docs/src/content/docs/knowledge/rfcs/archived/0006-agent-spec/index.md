---
type: RFC
title: The agent spec and how afakt renders it
description: Proposed that a caller sends one spec for an agent, and that afakt renders it for Claude Code, Codex, or Antigravity.
x-afakt-id: 01mb031s4df5m9kyjwcssbbp2z
x-afakt-label: RFC-0006
x-afakt-rfc-status: retired
x-afakt-rfc-outcome: completed
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:05:00Z"
tags: [agents, workloads, sessions]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The agent spec and how afakt renders it

Reviewers from two providers approved this design. The operator had said beforehand that afakt builds it once they do. The design is now in the architecture, and only those pages get updates:

| Part of the proposal | Page |
| --- | --- |
| The agent spec, the main points, the later stages, and what changes | [The agent spec](../../../engineering/architecture/agents/spec/index.md) |
| The fields of the spec, the routes, and what the server refuses | [Agent spec and routes](../../../engineering/architecture/agents/spec/fields.md) |
| What each harness gets | [Rendering for each harness](../../../engineering/architecture/agents/spec/rendering.md) |
| The list of shell commands and how the check works | [Allowed commands](../../../engineering/architecture/agents/spec/allowed-commands.md) |
| The states, outcomes, and reasons of a launch | [States of a launch](../../../engineering/architecture/agents/spec/states.md) |
| Examples of a spec and what afakt renders from it | [Examples](../../../engineering/architecture/agents/spec/example.md) |
| More than one launch for an agent | [Later launches of an agent](../../../engineering/architecture/agents/spec/later-launches.md) |
| The order of work and the trials | [The order of work](../../../engineering/architecture/agents/spec/steps.md) |
| What the design takes over, changes, and drops, and the rules that bind it | [Alternatives and rulings](../../../engineering/architecture/agents/spec/alternatives.md) |
