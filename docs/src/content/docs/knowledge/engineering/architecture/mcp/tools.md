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

In `api/server/v1/`, JSON files define the API's types and operations. From them, `apigen` makes one OpenAPI document, and `oapi-codegen` makes the Go types from it. **For a tool, its operation gets another entry in the same file,** beside the statement on audit records:

```json
"x-afakt-mcp": {
  "tool": "artifacts_list",
  "group": "artifacts",
  "description": "Lists the artifacts of this project. To create one from a file or a folder, run af artifact create PATH --title TITLE."
}
```

| Part of the tool | Where `apigen` gets it |
| --- | --- |
| Input schema | The operation's parameters and the fields of its body. If both have the same name, that's an error |
| Output schema | The operation's successful answer |
| Permission that the tool gives, also through its [group](index.md#groups) | The operation's [`permission`](../audit/adding-an-action.md#statement-of-an-api-operation). Without one, `apigen` refuses the entry |

**Each call of the tool becomes a request to the API's own router,** in memory. Whoever calls, the same handler answers, with the same limits, errors, decision, and audit record. That way, the tool and the API can't drift apart. `afakt` and `af` use the Go types from the same files. A test calls each tool as an agent, and fails if the operation doesn't accept agents or if the agent doesn't see one of its errors.

## Texts for agents

A model knows a tool only by its description. Reviews treat that text like code.

- **Names** are `GROUP_VERB`, with at most 47 characters from lowercase letters, digits, and `_`. A full name such as `afakt__artifacts_list` then fits [every harness](../mcp-gateway/servers.md#names-of-tools). `apigen` refuses other names.
- **Descriptions** have at most 1,000 characters. The first sentence says what the tool does, and the next ones say when to use it. Codex sends every description with each request to the model. A long one costs tokens each time.
- **Errors** have the API's `code` and the next step, for example `VersionOutdated: Version 4 is the newest. View it, and edit again.` When a rule refuses, the error doesn't say which one.
- **Results** have the IDs that the next call needs, and the address that a person can open.

**An agent learns from its list of tools what it may use.** Any other call fails. The gateway's greeting explains the names in one sentence. Nobody has tried which harness shows that to its model, and nothing depends on it.

## Large content

A model writes each argument of a tool itself. A picture doesn't fit there, and a long page costs tokens. How does a file get to afakt then?

- **As an argument:** only text up to 256 KiB, if the operation allows it.
- **With a command:** every file. An agent finds the command of `af` in the tool's description, for example `af artifact upload`, and runs it in its workload.

That command sends the files to `api.afakt.internal`. From the supervisor's connection, the API knows the launch, so nobody needs a credential in the workload. It decides as for a tool, and writes the same audit record. Downloads work the same way. For the commands, the limits, and the store, see the group's own design.

**Files have only this one way in,** because each entrance needs checks of its own. `mcp.afakt.internal` takes requests for tools and nothing else.

| Other way | Why not |
| --- | --- |
| An address for uploads at `mcp.afakt.internal` | It would be a second entrance for the same files |
| Parts of the file as arguments | The model would write every byte |

Until `api.afakt.internal` is open to workloads, an agent can only send text. When the command hook is active, a harness call to upload a file with `af` needs an entry in its [list of allowed commands](../agents/spec/allowed-commands.md). The server checks permission on each upload.
