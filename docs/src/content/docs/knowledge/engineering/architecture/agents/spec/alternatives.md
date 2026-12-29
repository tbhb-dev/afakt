---
type: Architecture
title: Alternatives and rulings
description: What the design takes over from the older design of agent profiles, what it changes and drops, and the rules that bind it.
x-afakt-id: 01mb031s5xefcbgzzn42qn552p
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:05:00Z"
tags: [afakt, architecture, agents]
sidebar: {label: Alternatives, order: 8}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Alternatives and rulings

## Rules that bind the design

- Callers create agents, never launches, and a launch is one object without a separate request.
- A launch runs in one virtual machine.
- afakt never alters a harness. It only puts the token in place.
- The default for every harness is the Agent Client Protocol (ACP), beside a supported headless mode.
- Each workload uses one model provider from the agent's list, which only the creation sets.
- There's no code for older versions.

## What stays from the older design

| Part | What it says |
| --- | --- |
| Profiles only narrow | A profile can set a default or a lower limit, and never a right that the caller doesn't have |
| Reserved variables | The server refuses names that look like credentials and names that afakt sets. The first build has no field for variables |
| Typed objects | afakt writes each file of a harness from typed values, once, and never fills a template with text |
| Fresh configuration | afakt writes the files again before every start |
| Digests | Each launch records what the harness got |
| Model Context Protocol (MCP) | Only through the gateway, as one server, without a credential in the guest |

## Changed

| Part | Before | Now |
| --- | --- | --- |
| Where settings live | Profiles from a catalog and a repository | Fields of the agent spec. A profile gives defaults and limits |
| Root | `run_as` in the profile, for every launch of the agent | A choice for each launch, if the [profile's `max`](../execution.md#the-agent-profile) allows it. The first build has no field for it |
| Server of the gateway over ACP | In `session/new` for all | In a file for Codex and `agy`, because `session/new` can't set a time limit |
| Check of loaded extensions | An inventory before each start refused unknown sources | Each harness's own switch, and tests that plant them. `agy` has no switch |

## Dropped

Limits of turns and money, a catalog of profiles, a harness's own settings, and plugins aren't dropped. They come [later](index.md#other-parts-of-the-older-design).

| Part | Why |
| --- | --- |
| Templates | Text that a repository or an issue supplies could change a file of the harness |

## Other options

| Option | For | Against |
| --- | --- | --- |
| Ignore a setting that a harness can't express | Every spec works everywhere | A review would run without its limits, and nobody would see it |
| The rules of each harness for commands | afakt has no check to maintain | None works the same way in all, and some let a command through |
| The same home folder for all launches of an agent | Conversations survive without any further build | An agent could leave a hook for its next launch, where a list of commands then doesn't hold |
| Separate requests for launches | A request could wait before admission | A launch can already wait, and end as `refused` |
