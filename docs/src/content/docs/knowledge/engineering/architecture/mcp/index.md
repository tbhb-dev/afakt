---
type: Index
title: Architecture of afakt's own tools for agents
description: Which operations afakt offers to agents over the Model Context Protocol (MCP), and with whose rights they run.
status: draft
updated: "2026-12-29"
tags: [afakt, mcp, agents, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Architecture of afakt's own tools for agents

With **afakt's MCP server**, an agent can use afakt itself, for example to publish a page as an artifact. Some operations of afakt's API become tools there. Agents get to it through the [MCP gateway](../mcp-gateway/index.md) and not in another way, because it's a server like any other. **Everything here is a proposal, and none of it exists yet.**

![An agent calls a tool that creates an artifact. The gateway checks the agent's grant and writes a row. Then it hands the call to afakt's MCP server, with the identity of the agent and its launch. That server turns the call into a request to the API, inside the same process. The API checks the agent's rights and writes its own audit record before it acts. For files, a command in the workload sends a request to the API itself, which makes the same checks.](./overview.d2)

[Tools](tools.md) says how an operation becomes a tool, what agents read, and how large content gets in and out. The builds are in [the gateway's plan](../mcp-gateway/plan.md#order-of-the-builds).

## Choice of tools

**Each tool is one operation that the API has already,** with the same input, result, and errors. An operation can become a tool under these conditions:

- An agent needs it for ordinary work.
- It acts on something of the agent or of its project.
- Its input and its result are small, apart from [content](tools.md#large-content).

| Way | For |
| --- | --- |
| A tool | Steps that the model chooses, such as creating an artifact |
| A command in the workload | Files, and steps of a script. [`af`](../05-building-block-view.md) uses the same operations, once `api.afakt.internal` is open to workloads |
| Only the API and `afakt` | Whatever controls agents, such as secrets, rules, MCP servers, agent profiles, workers, and the audit log. **These never become tools** |

## Identity and rights

**A tool acts as the agent, and never as the person who started it.** The gateway knows the launch from its connection, and hands this identity over. A call doesn't have a field for another one.

The API then decides again. The gateway has checked whether this agent may call this tool. The API checks whether it may do this with this artifact, in this project. That second check also covers other ways to the API, such as `af`.

- **An agent can't widen its rights with a tool.** They come from its profile, and no tool changes that.
- **An agent that starts another one can't give it more than it has itself,** such as further tools or LLM profiles. This is for later, because no tool of the first version starts agents.
- **In the [audit record](../audit/record.md#the-actor) of the operation, the launch is the actor.** The trace ID connects it to the gateway's row.

## Groups

A group is a short name for some tools, for [`afakt_tools`](../mcp-gateway/calls.md#fields-of-a-spec-and-a-profile) in a spec. The first version has only `artifacts`:

| Group | For | When |
| --- | --- | --- |
| `artifacts` | Pages and files that an agent makes for others. Their own design picks the tools | First |
| `ports` | [Showing and publishing ports](../workloads/network-ingress.md#agents-and-other-programs-in-the-workload) of the agent's workload | Next (proposed) |
| `work` | Work items of the project | Later |
| `questions` | A question to the operator | Later |
| `agents` | Starting other agents, and reading their results | Later |

For single tools, a spec uses `mcp_servers` with the name `afakt`, which gives the same permissions as a group. A profile also has `artifacts.read` and `artifacts.write`. Where they and the tools differ, the narrower one counts.

## Clients outside a workload

The operator's own Claude Code can't use this server at first. Outside a workload, a program doesn't have a supervisor that proves who's calling. The API would need a sign-in with a token for each program, and the operator would have to decide what each may do. Until then, the `afakt` command does the same work.
