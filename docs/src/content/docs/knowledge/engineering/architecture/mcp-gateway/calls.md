---
type: Architecture
title: Grants and records of tool calls
description: How an agent gets a tool through the Model Context Protocol (MCP) gateway, how the gateway decides about each call, and what afakt keeps of it.
x-afakt-id: 01mb1cv6v9fsptshtq6xg85fpx
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T17:30:00Z"
tags: [afakt, mcp, agents, audit, architecture]
sidebar: {label: Grants and records, order: 2}
x-afakt-relations:
  describes:
    - ../../../../../../requirements/server/tool-outside-rights.yaml
    - ../../../../../../requirements/server/tool-argument-limits.yaml
    - ../../../../../../requirements/server/mcp-profile-change.yaml
    - ../../../../../../requirements/server/tool-call-record.yaml
    - ../../../../../../requirements/server/standing-answer.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Grants and records of tool calls

This page is a proposal. It follows a tool from the agent's spec to the record of a call.

## Fields of a spec and a profile

These fields join the [agent spec](../agents/spec/fields.md). `mcpServers` moves there from `harnessSettings`, because it gives a right:

| Field | Type and limit | Left out |
| --- | --- | --- |
| `mcpServers` | A list with one entry for each server, at most 16 | The profile's list, or none |
| `mcpServers[].name` | A server of the project, or `afakt` | Refused |
| `mcpServers[].tools` | 1 to 128 tools by their original names. No sign stands for every tool | Refused |
| `mcpServers[].limits` | A list of allowed combinations of [arguments](#limits-on-arguments), at most 32 | Any argument is fine, unless the server has `limitBy`. Then the spec gets `400` |
| `mcpServers[].approve` | Those of the tools that need an [approval](#approvals-later). Until approvals exist, a list with names gets `400` | None |
| `afaktTools` | [Groups](../mcp/index.md#groups) of afakt's own tools | The profile's list, or none |
| `mcpProfiles` | A list of [MCP profiles](#mcp-profiles), at most 8. Each entry has a `name`, and `limits` for its servers if they need some | The agent profile's list, or none |

- **The server checks both fields when a caller creates a [task or conversation](../agents/tasks-and-conversations.md),** which creates its agent. For an unknown server or group, or a tool that nobody accepted, the answer is `400` with the field, and afakt doesn't create the task or conversation.
- **An entry `afakt` in `mcpServers` replaces the profile's groups.** With `artifacts_list` alone there, the agent gets that one tool. The groups come along only if `afaktTools` names them too.
- **Each server has at most one entry.** For a second one with the same name, the answer is `400`.
- **afakt writes groups out into tools** and stores the result with the agent's [rights](../agents/identity.md#rights-fixed-at-creation). A tool that joins the group later isn't among them. For each server, the rights have its ID, so another one under the same name later gives nobody a right.
- **A tool of afakt's own also gives the permission that it needs in the API,** from a group or by its name under `afakt`. Tools of other servers never do.
- **An agent profile has the same fields,** once [profiles](../agents/execution.md#the-agent-profile) exist. They're the default for its agents, and also the limit. A spec with more gets `400`.
- **A launch gets the tools of the profile in force,** also with another harness. A task's profile never changes. A conversation's can, and may add tools for later launches. Each of those gets a new [instance](../workloads/instances.md#effect-of-a-change) of the workload.

## MCP profiles

An **MCP profile** is a named set of tools for more than one agent. It's optional, because a spec can also list its tools itself. The operator creates one from a file:

```yaml
name: issue-reader
mcpServers:
  - name: github
    tools: [issue_read, list_issues]
afaktTools: [artifacts]
```

A spec then needs only the name, and the repositories that this agent may use:

```yaml
mcpProfiles:
  - name: issue-reader
    limits:
      github: [{owner: example, repo: shop}]
```

- **The profile can have the limits itself.** A spec can then leave them out, or take some of them away. If a server needs limits and neither has them, the answer is `400`.
- **Everything adds up.** An agent gets the tools of all its MCP profiles, and those in `mcpServers` and `afaktTools`. If two of them list the same tool, a call has to fit the limits of one. When one of them loses the tool, the other still gives it.
- **afakt writes the profile out into the agent's rights** at its creation, as it does with groups. That doesn't change the spec. The rights also have the profile's ID and version.
- **A change can only take something away from existing agents.** If the operator removes a tool or a limit's entry, the next call fails. A tool that joins is only for new agents. After a deletion, the profile gives nobody a right.
- **Only the operator creates, changes, or deletes one,** as with [servers](servers.md#the-stored-server). Each change goes into the audit log.
- **A profile doesn't name other profiles.** One look at it shows everything that it gives.

An [agent profile](../agents/execution.md#the-agent-profile) is something else: it has the defaults and limits for a whole agent. It can list MCP profiles, and its agents then can't use another one.

## The tools of a launch

The list has the tools from the agent's rights, with the [accepted text](servers.md#accepted-tools), as both were when afakt bound the launch. What the current rules forbid isn't on it. A slow server can't hold an agent up, because the gateway makes the list alone.

**The list never grows during a launch,** because [Codex reads it only once](../../../../../../constraints/codex-mcp-session.yaml). It can shrink, for example when the operator deletes a server or takes a tool out of the profile. A harness may go on showing such a tool, but its next call fails.

A tool on the list *may* be callable. Whether one call goes through can depend on its arguments.

## The decision

The same function decides for the list and for a call, in each version of the protocol. [Cedar](../workloads/network-policies.md#cedar) evaluates the rules, in the namespace `Mcp`:

| | Value |
| --- | --- |
| Principal | The launch. Its agent and its workload are the parents |
| Action | `Mcp::Action::"list"` or `Mcp::Action::"call"` |
| Resource | `Mcp::Tool`, whose parent is its `Mcp::Server` |
| Context, only for `call` | `arguments` has the text, whole numbers, and Boolean values at the top level. `otherArguments` has the names of the rest |

Each tool of a spec becomes a `permit`. An operator can add a `forbid`. If both fit, the `forbid` counts:

```text
// From the spec of one agent.
permit (principal in Agent::"agent_…",
        action in [Mcp::Action::"list", Mcp::Action::"call"],
        resource == Mcp::Tool::"mcp_server_…/issue_read");

// From the operator: on GitHub, only the repositories of one owner.
forbid (principal, action == Mcp::Action::"call", resource in Mcp::Server::"mcp_server_…")
unless { context.arguments has owner && context.arguments.owner == "example" };
```

- **The profile's current list also counts for each call.** If somebody takes a tool out of the profile, the next call of a running launch fails, even with the tool in the agent's spec.
- **Each entry of `limits` becomes a condition of the `permit`.** A call has to fit one entry in full.
- **An error refuses the call,** as in [network policies](../workloads/network-policies.md#context).
- **The gateway sends on the arguments that it decided about.** It refuses a call with the same key twice, or with `Owner` where the tool has `owner`. Some servers take those for the same key, and a rule doesn't.
- **A rule about an argument that no accepted tool has doesn't load.** Cedar can't find that mistake by itself, because each tool has other arguments.
- **What a server says about its tools never decides.** A tool can call itself read-only and still write.
- **Without a launch, a workload has no tools.** That includes each one with `--local`.

## Limits on arguments

A credential often allows more than one agent should do. The operator gives GitHub's server a privileged one on purpose, so **only the gateway stands between an agent and everything that the credential can do.** The name of a tool isn't enough for that, because `issue_read` can read every repository.

For such a server, the operator lists arguments in `limitBy`, such as `owner` and `repo`. Then these rules apply:

- **Each spec needs `limits` for the server,** and each entry has a value for every argument in `limitBy`. Otherwise, the answer is `400`. An agent profile can have the entries, and a spec can only take some away.
- **Upper and lower case count.** GitHub also accepts `Shop` for `shop`, and the gateway refuses it.
- **A call without one of these arguments fails,** also where the tool would allow that. The exceptions are the tools in `withoutLimits`, described next.
- **A tool that lacks one of these arguments in its schema can't be in a spec,** such as a search in all repositories. To allow one, the operator lists it in the server's `withoutLimits`. An agent then gets it only from an MCP profile or its agent profile, and with it everything that the credential allows.
- **The operator sees every other argument before they accept a tool.** An ID such as `sub_issue_id` can lead to another repository, and so can the text of a search. The gateway can't see that. If the server later adds an argument to a tool, a call that has it fails until the operator accepts the new list.
- **These settings count at each call,** also for agents from before a change. If an agent's rights have no value for a new argument in `limitBy`, its calls fail.

**For GitHub, afakt's guide lists the tools that passed a trial.** The trial calls each one with IDs from a second repository. Whether GitHub's server checks those against `owner` and `repo` isn't known yet, and until then only tools that passed belong in the accepted list.

On GitHub, the operator also leaves out the tools that push, merge, or change settings. afakt does the first two itself, [after its checks](../audit/actions.md#github).

## Records

| Where | What | How long |
| --- | --- | --- |
| The table `mcp_calls` | One row for each call, also for a refused one | 30 days, as for [model requests](../08-crosscutting-concepts.md#records-and-events) |
| The [audit log](../audit/index.md) | Each change to a server and its accepted tools, and each grant of a credential. Also refused calls, which [count together](../audit/actions.md#refusals) when they repeat | A year |

The gateway writes the row before it sends anything, and completes it at the end. **If it can't write the row, it refuses the call.** A row has:

- the launch, its agent and workload, and the trace ID
- the server, the number of its accepted list, and the tool. If the tool isn't on the launch's list, the row has only the name that the harness sent, cut at 128 characters
- the decision, the rules behind it, and their version
- the [grant](../audit/record.md#the-grant-of-a-credential) of the credential, and later the approval
- the names and types of the arguments that the tool's schema has, and the number of others
- the sizes and digests of the arguments and the result
- the outcome and the times
- the harness's own ID for the call, marked as a [claim](../audit/claims.md)

**The values of arguments and results aren't in it.** If the digests of some calls are equal, so were their arguments. The server makes a digest with a [key of its own](../secrets/types.md#secrets-outside-the-model). Otherwise, somebody with a copy of the database could guess a short value, such as the number of an issue.

| Outcome | Meaning |
| --- | --- |
| `succeeded`, `tool-failed` | The server answered. With the second one, it reported a failure of the tool |
| `refused` | afakt decided against the call, and didn't send it |
| `server-failed` | The server didn't give a usable answer |
| `timed-out`, `cancelled` | afakt's time limit ended it, or else the harness or the end of the launch |
| `interrupted` | afakt stopped while the call was open. Nobody knows whether it had an effect |

`GET /api/v1/mcp-calls` lists the rows by agent, launch, or server, and `afakt mcp call list` shows them. These rows don't send an [event](../events/index.md).

## Approvals, later

The first version refuses a spec with `approve`. Harnesses don't wait long enough for a person, so the design is approve and repeat. A trial with all three showed that it works:

1. The agent calls a tool that its spec lists under `approve`. The gateway shows the operator a question with the arguments, and holds the call.
2. If the answer comes before [the time limit](protocol.md#long-calls), the call goes on or fails.
3. Otherwise, the agent gets an error. It says that the call waits for approval, and that the agent can repeat it unchanged later. The operator can still answer for 30 minutes.
4. After a yes, the repeated call goes through once. The next one needs another approval.

**An approval is for one call of one launch, with these arguments.** It never adds a tool. Only the operator answers, in afakt itself, with [proof that they're there](../web-ui/auth.md). A harness can't pass an answer on, because an unattended program could make one up. Afterward, afakt deletes the arguments and keeps the digest, and the audit log gets [`tool-calls.approve`](../audit/actions.md#operations-of-the-api).
