---
type: Architecture
title: From an operation to a tool
description: How one definition gives the API, the commands, and the tools of afakt's Model Context Protocol (MCP) server the same form. Also what agents read, and how large content gets in and out.
x-afakt-id: 01mb1cv6vtfc8946d1w4798tyh
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T17:30:00Z"
tags: [afakt, mcp, agents, architecture]
sidebar: {label: Tools, order: 1}
x-afakt-relations:
  describes:
    - ../../../../../../requirements/server/tool-acts-as-agent.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# From an operation to a tool

This page is a proposal for whoever adds a tool to [afakt's MCP server](index.md), or an operation that should become one.

## One definition

In `api/server/v1/`, JSON files define the API's types and operations. From them, the generator `apigen` makes the Go types. **For a tool, its operation gets another entry in the same file,** beside the statement on audit records:

```json
"x-afakt-mcp": {
  "tool": "artifacts_create",
  "group": "artifacts",
  "description": "Creates an artifact in this project from text or from an upload."
}
```

| Part of the tool | Where `apigen` gets it |
| --- | --- |
| Input schema | The operation's parameters and the fields of its body. If both have the same name, that's an error |
| Output schema | The operation's successful answer |
| Permission that the [group](index.md#groups) gives | The operation's [`permission`](../audit/adding-an-action.md#statement-of-an-api-operation) |

**Each call of the tool becomes a request to the API's own router,** in memory. Whoever calls, the same handler answers, with the same limits, errors, decision, and audit record. That way, the tool and the API can't drift apart. `afakt` and `af` use the Go types from the same files. A test calls each tool as an agent, and fails if the operation doesn't accept agents or if the agent doesn't see one of its errors.

## Texts for agents

A model knows a tool only by its description. Reviews treat that text like code.

- **Names** are `GROUP_VERB`, with at most 47 characters from lowercase letters, digits, and `_`. A full name such as `afakt__artifacts_create` then fits [every harness](../mcp-gateway/servers.md#names-of-tools). `apigen` refuses other names.
- **Descriptions** have at most 1,000 characters. The first sentence says what the tool does, and the next ones say when to use it. Codex sends every description with each request to the model. A long one costs tokens each time.
- **Errors** have the API's `code` and the next step, for example `too-large: The limit for text is 256 KiB. Call artifacts_upload, and send the file to its address.` When a rule refuses, the error doesn't say which one.
- **Results** have the IDs that the next call needs, and the address that a person can open.

**An agent learns from its list of tools what it may use.** Any other call fails. The gateway's greeting explains the names in one sentence. Nobody has tried which harness shows that to its model, and nothing depends on it.

## Large content

A model writes each argument of a tool itself. A picture doesn't fit there, and a long page costs tokens. For every group, the server has these ways:

- **As an argument:** text up to 256 KiB, if the operation allows it.
- **Through an address:** anything else. A program in the workload sends the file there, or gets it from there.

An upload takes these steps:

1. The agent calls a tool such as `artifacts_upload`, and states the size and the type.
2. In the result, there's an address like `https://mcp.afakt.internal/uploads/ID`, the limit, and a complete `curl` command.
3. The agent runs the command in its workload. Its answer has the size and the SHA-256 digest of what arrived.
4. In its next call, the agent refers to the upload by the ID.

A download works the same way, under `/downloads/ID`.

**The address isn't a secret.** It works only over the connection of the same launch, and an upload works once, within 15 minutes. The proxy and the gateway pass the bytes on without storing them. As for models, one request can have [32 MiB](../workloads/network-credentials.md#limits). The group's own design says where the bytes go and how a larger file arrives. For artifacts, that's their own store.

| Other way | Why not |
| --- | --- |
| A command of afakt in the workload | The caller's own image may not have it. It can come later, on top of the address |
| The whole API at `api.afakt.internal` | It isn't open to workloads yet, and this needs only these paths |
| Parts of the file as arguments | The model would write every byte |

If an agent's [allowed commands](../agents/spec/allowed-commands.md) don't include `curl`, it can only send text.
