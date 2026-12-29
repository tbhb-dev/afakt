---
type: Architecture
title: Trust in the gateway
description: What the gateway for the Model Context Protocol (MCP) protects and what it can't stop, and which threats it adds to the threat model.
x-afakt-id: 01mb1cv6vhfam9xwj2jvsx1yme
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T17:30:00Z"
tags: [afakt, mcp, architecture, security]
sidebar: {label: Trust, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Trust in the gateway

This page is a proposal. **The gateway protects credentials and afakt's own operations. It doesn't decide where an agent can connect.**

## Protected

This is true even if an attacker controls the whole workload:

- **Credentials for MCP servers don't leave afakt's server,** except to the addresses stored with them. In a trial, a search of the disks and environments of 12 runs didn't find any.
- **Whoever wants to use such a credential has to go through the gateway.** Each use then has a decision and a record.
- **An agent needs a right for each of afakt's own operations,** and [the API checks it once more](../mcp/index.md#identity-and-rights).
- **A workload can't act as another one.** Its identity comes from the connection, and the request can't change it.

## Not protected

By default, a workload can connect to [every public address](../workloads/network-egress.md#built-in-deny-list). Without the gateway, an agent can then:

- **Use a public MCP server directly,** or another service. In a trial, that worked. afakt has a record of the connection, but not of the call. The agent doesn't have a credential of afakt's there.
- **Start an MCP server in the workload.** It's a program like any other. A repository can also bring one, and [not every harness has a switch against that](../agents/spec/rendering.md#tools-from-the-gateway).
- **Send a result anywhere.** Whoever lets an agent read private data also lets it publish that data, unless [network rules](../workloads/network-policies.md) prevent it.

An agent gets all its tools from the gateway only if its network rules forbid everything that its work doesn't need.

## Changes to the threat model

The [threat model](../../security/threat-model/index.md) describes what the code does. Each of these joins it with the build that makes it possible:

| Threat | Controls | Residual |
| --- | --- | --- |
| **Hostile answer:** a stranger's issue tells the agent to read a private repository and send it out | Grants for each tool, [limits on its arguments](calls.md#limits-on-arguments), and the virtual machine. A credential that only reads isn't enough, because [egress is open](#not-protected) | The agent can follow it with every right that it has, and send out all that it can read. With tools that write, it can also change its repositories, as the App. afakt doesn't scan answers, because a scan misses some |
| **Changed tool:** a server puts instructions into a description, or its tool does something else | Agents get the [accepted text](servers.md#accepted-tools), and the operator sees each difference | A tool can do something else under the same description |
| **Stolen credential:** somebody gets a token from afakt's server, or from the service | The value is only in the secret store, and goes only to the addresses stored with it. Each server has a token of its own | Whoever takes over afakt's server gets each token. It works until the operator ends it at the service. With an App's key, they can request new ones until the operator deletes the key at GitHub |
| **Credential in an answer:** a server quotes the token | For GitHub, a token that works for an hour, and that afakt revokes when somebody rotates or deletes the secret. For other servers, tokens with only the rights that the work needs | The agent can use that service without the gateway. On GitHub, that's everything that the App may do, until the hour is over |
| **Mistake in the gateway:** its decision lets a call through | One function for each decision, a refusal at each error, and a [record](calls.md#records) before the call | For a privileged credential, nothing else limits the call. The operator chose this for GitHub. The limits are only as good as the choice of [accepted tools](calls.md#limits-on-arguments) |
| **Way around a rule:** a call uses another spelling of an argument, or the older protocol | One decision for each version, and strict reading. The gateway sends only what it decided about | A server can read an argument in a way that nobody expects |
| **Address inside the network:** a server's name leads there | The deny list at each connection, without redirects | A service at a public address that trusts afakt's computer |
| **Too much use:** a workload calls without a pause | Limits for each launch, and pauses for each server | One agent can use up the limit of an account that others share |

**The model also gets a new boundary,** from the gateway to MCP servers on the internet. It's like the one to [model providers](../../security/boundaries/server-to-model-provider.md). On the way from a workload to the server, there's a second kind of request, which the server reads in full. The credentials join the [assets](../../security/assets/index.md).
