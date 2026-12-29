---
type: Index
title: Architecture of the gateway for tools
description: How agents get tools through the Model Context Protocol (MCP) gateway, from servers such as GitHub's and from afakt itself. It decides about each call and adds the credential.
status: draft
updated: "2026-12-29"
tags: [afakt, mcp, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Architecture of the gateway for tools

The **MCP gateway** is the part of `afakt server` that gives agents their tools. The tools belong to servers that speak the Model Context Protocol, such as GitHub's or [afakt's own](../mcp/index.md). To an agent, they look like one server with the tools that it may use. For each call, the gateway first decides. Then it writes a record, and adds the credential on the way out.

**These pages are a proposal, and nobody has built any of this.** The operator has approved the design, and the table of [decisions](#decisions-of-the-operator) says for each question what the other answer would have meant for the gateway and its users.

| Page | Covers |
| --- | --- |
| [Servers and credentials](servers.md) | What afakt stores about a server, how the operator accepts its tools, and its credential |
| [Grants and records](calls.md) | Fields of the agent spec, the decision about a call, and its record |
| [Protocol and limits](protocol.md) | The needs of the three harnesses, limits, long calls, errors, and restarts |
| [Trust](trust.md) | What the gateway protects, what it can't stop, and new threats |
| [Plan](plan.md) | Builds, trials, changes to other designs, and draft records |

## The whole in five minutes

![An agent in a workload calls a tool at mcp.afakt.internal. The workload's supervisor passes the call to the MCP gateway in the server. The gateway finds the launch and its tools in the database, and decides with Cedar. It writes a row for the call. After that, it gets the credential from the secrets service and sends the call to GitHub's MCP server or another one. A call of afakt's own tools goes to afakt's MCP server, in the same process, with the agent's identity instead of a credential. From there it goes through the server's API.](./overview.d2)

- **Each agent has one address,** `https://mcp.afakt.internal/mcp`. Behind it, the gateway combines the servers that the agent may use.
- **Every tool is off by default.** The agent's spec lists the servers and their tools. Without such a list, the harness doesn't get an MCP server at all.
- **The operator accepts a server's tools once.** Agents only see the names and descriptions from that moment, also when the server changes them later.
- **Credentials don't enter the workload.** The harness doesn't send one either. The gateway knows the launch from the supervisor's connection and [the server's own records](../agents/identity.md#attribution-of-a-request).
- **The gateway decides at the list of tools, and again at each call.** The second time, a rule can also read the arguments.
- **The record comes first.** If the database can't take a row for the call, the call doesn't leave the server.

## An example

Two agents, one with Claude Code and one with Codex, each read an issue on GitHub and publish a page. For that, the operator first stores the key of a GitHub App, which can read and write in all repositories of `example`. Then they add GitHub's server:

```sh
afakt secret create mcp-github-app github-tools --account example --url https://api.githubcopilot.com/mcp/
afakt mcp server create github --url https://api.githubcopilot.com/mcp/ --secret github-tools --limit-by owner,repo --tools issue_read,list_issues
```

The second command shows these two tools, and the operator accepts them. Because of `--limit-by`, a spec has to say [which repositories](calls.md#limits-on-arguments) its tools may use.

Now each agent gets a spec. For the other agent, only `harness` and `llmProfile` differ:

```yaml
harness: claude
llmProfile: claude-code:primary
prompt: Read issue 12 of example/shop, and publish a page that explains it.
mcpServers:
  - name: github
    tools: [issue_read, list_issues]
    limits: [{owner: example, repo: shop}]
afaktTools: [artifacts]
```

`artifacts` is a short name for a [group of afakt's own tools](../mcp/index.md#groups). Before afakt stores the agent, it writes the group out, and always shows this long form. The names of the artifact tools here are only examples. Their own design picks them:

```yaml
mcpServers:
  - name: github
    tools: [issue_read, list_issues]
    limits: [{owner: example, repo: shop}]
  - name: afakt
    tools: [artifacts_list, artifacts_edit]
```

The agent then sees four tools, such as `github__issue_read` and `afakt__artifacts_list`. What if it calls `github__issue_write`, or reads an issue of `example/payroll`? The credential could do both. The gateway refuses, and GitHub doesn't hear of it. Afterward, `afakt mcp call list --agent ID` shows every call, the refused one too.

## The place of afakt's own server

**afakt's MCP server is one more server behind the gateway,** under the reserved name `afakt`. It has the same grants, decisions, and records as GitHub's.

What's different?

| | Another server | afakt's own |
| --- | --- | --- |
| What the gateway sends along | The stored credential | The identity of the launch and its agent |
| Its tools | Those that the operator accepted | Those of the running `afakt server`. Nobody has to accept them |
| Where it runs | On the internet, over HTTPS | In the server's own process |
| Who decides after the gateway | That server, by its credential | [afakt's API](../mcp/index.md#identity-and-rights), by the agent's rights |

The alternative is a second address beside the gateway. It would need grants, limits, and records of its own, and somebody could forget a check there. In a comparison of 16 gateways, eight had tools for their own product, and all but one of those treat them like any other server's.

## Later parts

The first version leaves these out:

| Left out | What it would need |
| --- | --- |
| [Approval of one call](calls.md#approvals-later) by a person | A place where the operator answers, with proof that it's them |
| Search over tools | Agents with hundreds of tools. Claude Code and `agy` already load tools on demand |
| Code that calls tools | A sandbox, and a decision for each call from inside it |
| A public registry of servers | A way to trust its entries. Until then, the operator types an address |
| Servers that afakt or a user starts as a program | A workload for each one. Beside the server, it could read the server's secrets |
| Servers on a private network, or [in another workload](../workloads/network-ingress.md#mcp-servers) | An exception to the [built-in deny list](../workloads/network-egress.md#built-in-deny-list) for one address, or published ports of the kind `mcp` |
| Limits on spending | A server that costs money for each call |
| Prompts, resources, and tasks of MCP | Harnesses that use them. `agy` ignores resources, and only Claude Code uses prompts |

## Decisions of the operator

The operator approved each of these recommendations:

| Question | Decision | With the other answer |
| --- | --- | --- |
| Is afakt's MCP server an ordinary server behind the gateway? | Yes | It needs grants and records of its own |
| Does a server belong to a project or to the whole installation? | To a project, like the [secret](../secrets/types.md#record-and-value) that it uses | All projects share one list, and a rule says which may use what |
| Does the operator accept a server's tools, and again after a change? | Yes. Agents keep the accepted text meanwhile | There's less to do, and a server can change what every agent reads |
| Do `mcpServers` and `afaktTools` go to the top of the agent spec? | Yes, because they're rights. Today's plan has `mcpServers` among the harness's settings | A right stands among wishes for the harness |
| Does a tool of afakt's own also give the permission in the API? | Yes, in both fields of the spec | The operator has to set both |
| Which credential does GitHub's server get? | A privileged one, because the gateway authorizes each tool. The gateway also [limits the repositories](calls.md#limits-on-arguments). It's a GitHub App's, and not a person's token. Pushes and merges are still [steps of afakt](../audit/actions.md#github) | With a weak token for each purpose, GitHub limits an agent a second time. The operator then has a token and a server entry for each set of rights |
| Can a spec use a reusable set of tools? | Yes, with optional [MCP profiles](calls.md#mcp-profiles). The operator proposed them. A spec can still list tools itself, and adds its own repositories | Each spec repeats its tools and limits |
| Does a call without a rule fail? In the approved requirement on [standing answers](../../../../../../requirements/server/standing-answer.yaml), the case `no-rule` expects a question | Yes, for tools behind the gateway, and only that case changes. Nobody can answer a question yet, and silence must not become a yes | The gateway needs approvals first |
| Does the first version have approvals? | No. The server refuses a spec with one | The first useful version comes later |
| May the operator's own Claude Code, outside a workload, use afakt's tools? | [Not at first](../mcp/index.md#clients-outside-a-workload) | The API needs a sign-in before that |
