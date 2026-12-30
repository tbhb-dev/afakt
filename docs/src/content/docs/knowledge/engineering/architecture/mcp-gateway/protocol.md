---
type: Architecture
title: Protocol and limits of the gateway
description: How a call of a tool gets through the Model Context Protocol (MCP) gateway, and what Claude Code, Codex, and agy need. Also limits, errors, long calls, and restarts.
x-afakt-id: 01mb1cv6vdfddvybhhzqcmd3a4
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T17:30:00Z"
tags: [afakt, mcp, architecture]
sidebar: {label: Protocol and limits, order: 3}
x-afakt-relations:
  describes:
    - ../../../../../../requirements/server/tool-call-time-limit.yaml
    - ../../../../../../requirements/server/tool-call-once.yaml
    - ../../../../../../constraints/codex-mcp-session.yaml
    - ../../../../../../constraints/harness-tool-time-limits.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Protocol and limits of the gateway

This page is a proposal. A *trial* here ran the real harnesses in virtual machines on three hypervisors. The model, the gateway, and the other server were stand-ins, and most cases ran once. The harnesses in afakt's image are newer now, so the [plan](plan.md#trials) has more trials.

## The way of a call

1. A harness connects to `mcp.afakt.internal`, port 443, as it does to [`llm.afakt.internal`](../workloads/network-credentials.md#a-model-request). The workload's proxy ends the encrypted session, with a certificate from the [workload's own authority](../workloads/network-credentials.md#certificates-for-the-proxy).
2. After removing `Authorization`, cookies, and API keys, the proxy sends one `POST /v1/mcp/requests` over the supervisor's connection.
3. In the server, the gateway finds the launch and [decides](calls.md). Then it writes the row.
4. For the other server, it makes a new request with the tool's original name and the credential. The harness's headers don't go along, and the trace ID doesn't either.
5. Then the result goes back to the harness, and the outcome into the row.

Unlike the LLM gateway, this one reads each request in full, and it's strict. It takes one request at a time, in UTF-8, with at most 64 levels. The headers have to agree with the body. Apart from the opening, a harness can list tools and call or cancel one. The gateway refuses every other method.

## The harnesses

afakt uses each harness's ordinary settings, and [Rendering](../agents/spec/rendering.md#tools-from-the-gateway) has the files.

| | Claude Code | Codex | `agy` |
| --- | --- | --- | --- |
| Version of MCP over HTTP | `2026-07-28` | `2025-06-18`, with a session | `2026-07-28` |
| What the model sees | `mcp__afakt__github__issue_read`, after a search for tools | `github__issue_read` in `mcp__afakt`. Each request to the model has every description | One tool for all calls, and a list of names |
| Gives up on a call | After 5 minutes without a sign of progress | After 5 minutes, or 16 with afakt's setting | After 3 minutes, or 16 with afakt's setting |

- **The gateway speaks both versions at one address.** For Codex, a session is a random number in the server's memory that belongs to the launch.
- **It doesn't announce changes,** because a launch's list never grows. Harnesses then don't have to keep a connection open for news. That's untested, and [the first trial](plan.md#trials) decides it.
- **Toward other servers, it tries the newest version first,** and then the older one. If that has a session, only one launch uses it.
- **Questions from a server end at the gateway.** Harnesses don't pass them on reliably. The gateway says from the start that it can't ask anybody. If a question comes anyway, it declines, and the agent gets an error.
- **Each result has text and structured data.** Claude Code shows the model only the structured part, and `agy` only the text. Where the text is missing, the gateway adds the data as text. It turns links to resources into text too.

## Limits

| What | Limit |
| --- | --- |
| Connections to the gateway | [16 for each workload](../workloads/network-egress.md#limits), apart from those for models |
| Calls of a launch | 8 at a time, and 600 in a minute |
| Size of a request | 1 MiB. [Larger content](../mcp/tools.md#large-content) goes another way |
| Size of a result | 8 MiB |
| Connecting to another server | 10 seconds |
| Errors in a row from one server | After 5, calls to it fail at once for 30 seconds, or for as long as it says |

## Long calls

**The gateway answers before the harness gives up.** Otherwise the harness reports an error of its own, and the row doesn't show how the call ended.

- **A call has 15 minutes.** After that, the gateway cancels it at the other server. The error tells the agent that the call may still have had an effect.
- **Every 15 seconds, the gateway reports progress.** That's enough for Claude Code. In a trial, it waited 7 minutes for a silent server.
- **Codex and `agy` need the longer limit in their files.** Without the Agent Client Protocol (ACP), trials showed that this setting is what helps.
- **Over ACP, a call of 7 minutes worked with the file too.** The trial had no run without the setting, so nobody knows whether the setting or the file did it. Until [the second trial](plan.md#trials), assume 165 seconds for `agy` and 285 for Codex.
- **If the harness gives up or the launch ends,** the gateway cancels the call at that server.

## Errors

**A `401` never goes to a harness.** After one, `agy` registers itself as a client at a service, and Claude Code tells the agent to sign in. None of the harnesses can finish that during a run.

| Situation | Answer to the harness |
| --- | --- |
| The agent doesn't have the tool | The protocol's error for an unknown tool. It doesn't say whether the tool exists |
| A rule or a limit refuses the call | A result marked as an error, with a short reason. The model reads it and can go on |
| The other server is down, or needs a new credential | The same, with the server's name. For a credential, it says that only the operator can help |
| The database or the secret store fails | The same. The call didn't go out |
| The workload has no running launch | Error `-32000` of the protocol with the text `launch-not-running`, in an answer with status 200. Codex's `GET` and `DELETE` get 405 |
| The gateway doesn't know the session | Status 404. Codex opens a new one and repeats the request |
| The request isn't readable | Status 400 |

For a missing launch, the answer isn't the [`403` of the LLM gateway](../agents/identity.md#attribution-of-a-request), because a harness can take that for a problem with its sign-in. The `405` matters too. In a trial, Codex took a `200` for its `GET` as an open stream, and connected again more than 370,000 times in under 3 minutes. With these answers, all three ended their turn.

## Restarts

- **When the server restarts, agents go on.** Codex gets a 404 and opens a new session, and the other two don't notice. In a trial, the next call worked with each of them.
- **A call that was open then fails,** and its row says `interrupted`. The gateway never repeats a call that may have had an effect. It does so only if the other server refused the call before it did anything, with a `401` or because of an unknown session.
- **Another server of afakt can take over.** The launch's list comes from the database, and that server works it out again.
