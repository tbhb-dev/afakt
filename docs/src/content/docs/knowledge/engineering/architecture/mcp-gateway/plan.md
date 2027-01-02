---
type: Architecture
title: Plan for the gateway
description: The order of the builds for the Model Context Protocol (MCP) gateway and afakt's own MCP server, with trials, changes to other designs, and the draft records.
x-afakt-id: 01mb1cv6vnephattcr640jc8ht
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T17:30:00Z"
tags: [afakt, mcp, architecture]
sidebar: {label: Plan, order: 5}
x-afakt-relations:
  describes:
    - ../../../../../../requirements/server/request-without-launch.yaml
    - ../../../../../../requirements/server/tool-outside-rights.yaml
    - ../../../../../../requirements/server/tool-argument-limits.yaml
    - ../../../../../../requirements/server/tool-call-record.yaml
    - ../../../../../../requirements/server/mcp-profile-change.yaml
    - ../../../../../../requirements/server/accepted-tools.yaml
    - ../../../../../../requirements/server/tool-credential-one-address.yaml
    - ../../../../../../requirements/server/tool-credential-only-gateway.yaml
    - ../../../../../../requirements/server/tool-call-time-limit.yaml
    - ../../../../../../requirements/server/tool-call-once.yaml
    - ../../../../../../requirements/server/tool-acts-as-agent.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Plan for the gateway

This page is a proposal. It covers the gateway and [afakt's own MCP server](../mcp/index.md).

## Order of the builds

Each row is one pull request of at most 400 added lines of code. Nobody has measured these estimates.

| # | Build | Waits for |
| --- | --- | --- |
| 1 | `afakt mcp server check --url URL`. It lists the tools at an address that doesn't need a credential, how much text each adds, and their full names. afakt doesn't store them | Nothing |
| 2 | Servers and accepted tools in the database, their routes, and the commands `create`, `list`, `view`, `update`, and `delete` | 1 |
| 3 | Secrets of the types `mcp-token` and `mcp-github-app`, which only the gateway can use, and only for their address | 2, and trial 3 |
| 4 | The decision with Cedar and [limits on arguments](calls.md#limits-on-arguments), as a package of its own | Trial 4 |
| 5 | The gateway in both versions of the protocol. It finds the launch and lists its tools | 2, 4, trial 1, and [step 4 of the agents](../agents/spec/steps.md#steps), which puts launches into the database |
| 6 | Calls, with their rows, grants, and limits | 3 and 5 |
| 7 | `mcp.afakt.internal` in the workload's proxy | 5 |
| 8 | `mcpServers` in the agent spec, and the files for all three headless harnesses | 6, 7, and [step 5 of the agents](../agents/spec/steps.md#steps), which writes files |
| 9 | `GET /api/v1/mcp-calls`, and `afakt mcp call list` | 6 |
| 10 | afakt's own server, `afaktTools`, and tools [from the API's files](../mcp/tools.md#one-definition) | 8, and an operation for artifacts that accepts an agent as its caller |
| 11 | The daily comparison of tools, and the alarm | 6 |
| 12 | Sign-ins of the type `mcp-login` | 3 |
| 13 | Their renewal | 6 and 12 |
| 14 | The gateway over the Agent Client Protocol (ACP) | 8, trial 2, and step 8 of the agents |
| 15 | The routes and commands for [MCP profiles](calls.md#mcp-profiles) | 8 |

Approvals follow later, once the web UI has a place for the answer.

**The first build is useful by itself.** Before anybody grants a tool, it shows what a server offers, and how much of an agent's context that takes. From the eighth on, an agent can read an issue on GitHub. After the tenth, the whole [example](index.md#an-example) works.

**Artifacts need builds 2, 4 to 8, and 10** before an agent can use them as tools. The artifact store, its operations in the API, and [the command for files](../mcp/tools.md#large-content) don't have to wait for any of them.

## Trials

| # | Trial | Decides |
| --- | --- | --- |
| 1 | Each harness of afakt's image, against a gateway that doesn't announce changes and answers Codex's `GET` with 405 | Whether the gateway works without open connections. If not, it keeps one for each launch. Earlier trials showed that this works |
| 2 | Codex and `agy` over ACP. The server is in their file, with the time limit in one run and without it in another | How long a call can take there |
| 3 | GitHub's server, with the token of a GitHub App for a test organization | Whether it accepts such a token, which nobody has tried. Otherwise, a machine account's token takes its place. Also which version of the protocol it speaks, and which of its tools an ID or a text from a second repository leads out of the limits |
| 4 | The [rules for calls](calls.md#the-decision) in Cedar for Go. One call lacks an argument, and another has one of the wrong type | The types, and whether each error refuses |
| 5 | A list of allowed servers for `agy` in `/etc/antigravity/admin_settings.json`, and a server in the repository | Whether `agy` has a switch after all. Google documents this one, and nobody has tried it here |

## Changes to other designs

The operator has approved the design. These pages change next:

| Page | Change |
| --- | --- |
| [Runtime view](../06-runtime-view.md#tool-call) | The list has the accepted tools, and the gateway doesn't ask each server at the first request. It doesn't search results for credentials. Approvals come later |
| [Building block view](../05-building-block-view.md) | The gateway starts without approvals. `mcp.afakt.internal` opens with it, before the API has a sign-in. afakt's MCP server is a new part |
| [Fields of the agent spec](../agents/spec/fields.md), its [overview](../agents/spec/index.md), and [rendering](../agents/spec/rendering.md#tools-from-the-gateway) | `mcpServers` moves out of `harnessSettings` and gets tools. `afaktTools` is new. Trial 5 may give `agy` a switch |
| [Agent identity](../agents/identity.md#rights-fixed-at-creation), [agent profile](../agents/execution.md#the-agent-profile), and [later launches](../agents/spec/later-launches.md#choices-of-a-message) | Rights include tools and permissions in the API. A conversation's profile can add some. Without a launch, a request for a tool doesn't get `403` |
| The requirement on a [request without a launch](../../../../../../requirements/server/request-without-launch.yaml) | The same exception from `403` |
| [Secret types](../secrets/types.md#types), [providers](../secrets/providers.md#each-provider), [access](../secrets/access.md#grants), and [rotation](../secrets/rotation.md#sign-ins-that-change-in-use) | `mcp-token`, `mcp-login`, and `mcp-github-app`, which only the gateway can use, the purposes `tool-calls` and `tool-list`, and a renewal without a vendor's tool |
| [Failures](../secrets/failures.md) and [exposure](../secrets/exposure.md) of secrets | The gateway's errors, and what a stolen token opens |
| [Audited actions](../audit/actions.md) | `mcp-servers.create`, `mcp-servers.update`, `mcp-servers.delete`, and refused calls |
| [Network policies](../workloads/network-policies.md#open-questions) | An answer to the question about Cedar, and the types of `Mcp` |
| [Internal names](../workloads/network-egress.md#internal-names), [workload identity](../workloads/identity.md#who-may-use-a-workload), and [network credentials](../workloads/network-credentials.md#certificates-for-the-proxy) | When `mcp.afakt.internal` opens, and its certificate |
| [Agents and ports](../workloads/network-ingress.md#agents-and-other-programs-in-the-workload) | The tools for ports become a group. `ports_share` waits for approvals |
| [Cross-cutting concepts](../08-crosscutting-concepts.md#sources-of-truth) and [risks](../11-risks-and-technical-debt.md) | Servers and accepted tools are in the database. The risk about time limits refers to trial 2 |
| The terms [MCP gateway](../../../terms/mcp-gateway.md), [tool table](../../../terms/tool-table.md), [tool approval](../../../terms/tool-approval.md), and [agent profile](../../../terms/agent-profile.md) | The table has the accepted tools. Approvals come later, and from the operator |
| [Threats](../../security/threats/index.md), [boundaries](../../security/boundaries/index.md), and [assets](../../security/assets/index.md) | The [additions](trust.md#changes-to-the-threat-model), each with its build |

**The rights of an agent refer to the model of workloads.** The fields, names, and parents in [grants and records](calls.md) follow [workloads and their instances](../workloads/instances.md), and [tasks and conversations](../agents/tasks-and-conversations.md). Builds 5, 7, and 8 need that model. The others don't depend on it.

## Draft records

**Requirements** for the server: a call [outside the agent's rights](../../../../../../requirements/server/tool-outside-rights.yaml) or [its limits](../../../../../../requirements/server/tool-argument-limits.yaml) fails, and each one has [a record first](../../../../../../requirements/server/tool-call-record.yaml). A change to [an MCP profile](../../../../../../requirements/server/mcp-profile-change.yaml) applies at the next call. Agents get [the accepted tools](../../../../../../requirements/server/accepted-tools.yaml). A credential goes to [its own address](../../../../../../requirements/server/tool-credential-one-address.yaml), and [only through the gateway](../../../../../../requirements/server/tool-credential-only-gateway.yaml). The gateway answers [in time](../../../../../../requirements/server/tool-call-time-limit.yaml), and sends a call [once](../../../../../../requirements/server/tool-call-once.yaml). afakt's own tools [act as the agent](../../../../../../requirements/server/tool-acts-as-agent.yaml).

**Constraints:** [names of tools in `agy`](../../../../../../constraints/agy-tool-names.yaml), and [Codex's version of MCP](../../../../../../constraints/codex-mcp-session.yaml). Also the [time limits of the harnesses](../../../../../../constraints/harness-tool-time-limits.yaml).

**Needs and systems:** none. [Agents have what they need](../../../../../../needs/agents-have-what-they-need.yaml) covers the tools. Both parts belong to the [server](../../../../../../systems/server.yaml).

### Faults and alarm

The build that adds the code turns its row into a page:

| Fault | Leads to | Handled by | Response | Severity | Probability | Criticality |
| --- | --- | --- | --- | --- | --- | --- |
| An MCP server is down, or answers with errors | Work blocked | Server | Fail. After 5 in a row, calls fail at once for a while. It ends by itself | 2 | 3 | 6 |
| An MCP server refuses its credential, also after a renewal | Work blocked | Server | Fail, and raise the alarm | 2 | 2 | 4 |
| An MCP server has changed its tools | Work blocked | Server | Go on with the accepted ones, and show the difference | 1 | 3 | 3 |
| The server stops during a call | Work blocked | Server | Fail. The row says `interrupted`, and the call isn't repeated | 2 | 2 | 4 |
| The server can't write a row | Work blocked | Server | Fail. It doesn't send the call | 2 | 1 | 2 |

Existing faults such as [a locked keychain](../../faults/keychain-locked.md) and [a silent database](../../faults/database-silent.md) stop calls too.

**The design adds an alarm for [a server that needs a new credential](../../../../../../alarms/mcp-server-needs-credential.yaml),** because only a person can make one. For the other faults, an alarm wouldn't help: nobody here can repair somebody else's server, and agents go on working after a change of its tools.
