---
type: Architecture
title: Servers and credentials of the gateway
description: What afakt stores about each server of the Model Context Protocol (MCP), how the operator accepts its tools, and how a credential gets in and ends.
x-afakt-id: 01mb1cv6v5efyrxtxya7da4wvb
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-29T17:30:00Z"
tags: [afakt, mcp, secrets, architecture]
sidebar: {label: Servers and credentials, order: 1}
x-afakt-relations:
  describes:
    - ../../../../../../requirements/server/accepted-tools.yaml
    - ../../../../../../requirements/server/tool-credential-one-address.yaml
    - ../../../../../../requirements/server/tool-credential-only-gateway.yaml
    - ../../../../../../constraints/agy-tool-names.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Servers and credentials of the gateway

This page is a proposal. An agent can only use servers that the operator has added to the [MCP gateway](index.md). Each one is an object of a project in the API, under `/api/v1/mcp-servers`.

## The stored server

| Field | Meaning |
| --- | --- |
| `name` | 1 to 12 lowercase letters and digits. It's part of each tool's name and never changes. afakt keeps `afakt` for itself |
| `url` | An HTTPS address. For another one, delete the server and add it again |
| `secretId` | The credential. Some servers don't need one |
| `tools` | The accepted tools, each with its name, description, and input schema. Each accepted list has a number, and afakt never changes a stored list |
| `limitBy`, `withoutLimits` | Arguments that each spec has to [limit](calls.md#limits-on-arguments), and the tools that may go without |
| `toolsChangedAt` | Since when the server offers something other than the accepted list |
| `state` | `ready`, `needs-credential`, or `paused` after [errors in a row](protocol.md#limits) |

- **Only the operator adds, changes, or deletes a server.** At first, that goes through the server's Unix socket, as for [secrets](../secrets/access.md#reaching-the-server). A built-in rule denies it to every agent, and other rules can't override that.
- **The address has to be on the internet.** The gateway uses the same [built-in deny list](../workloads/network-egress.md#built-in-deny-list) as a workload's supervisor. It connects to the address that it checked, and doesn't follow redirects.
- **The version that a server reports is only its own word.** afakt shows it, and goes by the accepted list.

## Accepted tools

**A server can change its tools at any time, and an agent reads their descriptions as instructions.** For that reason, agents get the accepted text, and never what the server says at that moment.

1. `afakt mcp server create` connects to the server and lists its tools. The list shows how much text each one adds to an agent's context.
2. The operator accepts the list, or a part of it with `--tools`. A script can use `--yes`.
3. Once a day, afakt lists the tools again and compares them with the list that it saw last. A tool that the operator left out then doesn't count as new each day. `afakt mcp server check NAME` does it at once.
4. After a change, `list` and `view` say so. `afakt mcp server update NAME --accept-tools` shows the difference and stores a new list.

Until then, agents don't see a new tool. For a changed one, they see the old description, and a call that no longer fits gets the server's own error. On a server with `limitBy`, the gateway itself refuses a call with an argument that the accepted list doesn't have. **If a tool does something else under the same description, afakt can't notice.**

When afakt binds a launch, it notes the number of each server's list. Until its end, [the launch's list](calls.md#the-tools-of-a-launch) then never grows and keeps its texts, also after a restart of the server.

## Names of tools

A full name such as `github__issue_read` has the server's name, `__`, and the tool's own name. Each harness has other limits, and changes or drops a name that breaks them. The strictest are those of [`agy`](../../../../../../constraints/agy-tool-names.yaml), which leave 54 characters.

| The tool's own name | What afakt does |
| --- | --- |
| Fits, and has only letters, digits, and `_` | It keeps the name |
| Has another character, such as `-` or `.` | It puts `_` there, and adds `_` with 8 characters from the SHA-256 of the original |
| Is too long | It cuts the name, and adds the same 8 characters |
| Differs from another one only in upper and lower case | It leaves both out, and says so when the operator accepts the list |

Grants, rules, and records have the original name. To find it, the gateway looks the called name up in the launch's list. Do the harnesses take such names? In a trial, ones of 54 characters arrived whole in all three.

## Credentials

A credential is an ordinary [secret](../secrets/index.md) of one of these new types:

| Type | Value | Renewal |
| --- | --- | --- |
| `mcp-token` | A token, which goes out as `Authorization: Bearer`, or in the header that `--header` specifies | The operator [rotates](../secrets/rotation.md#rotation-by-a-person) it |
| `mcp-login` | A sign-in with OAuth, and the address for its renewal | The server renews it |
| `mcp-github-app` | The App's ID, its key, and the account where it's installed. The server requests a token with them, which works for an hour | The server requests the next one. The operator rotates the key |

**The address is part of the stored value.** It goes into the secret store beside the token, with the header's name. The gateway sends a value only if scheme, host, port, path, and query all match. Somebody who can write to the database then can't have the token sent to their own computer, or from `/mcp/readonly` to `/mcp/` on the same host.

- **The gateway needs a [grant](../secrets/access.md#grants) for the value.** Its purpose is `tool-calls` for the calls of a launch through one server, and `tool-list` for listing the tools.
- **These secrets work only through the gateway.** A list `credentials` is going to join the workload spec, for secrets that afakt's proxy adds to a workload's requests. The server [refuses](../../../../../../requirements/server/tool-credential-only-gateway.yaml) all secrets from this table there. Otherwise, a workload could use one past its grants and records.
- **An App for tools is an App of its own.** Reading and pushing with Git need fewer rights, and the credentials for them have the type `github-app` of RFC 0009. If both shared a type, a workload's spec could use the App for tools past the gateway.
- **The tokens of an App end with its key.** They're only in the memory of `afakt server`, which revokes them at GitHub after a rotation, or once the operator deletes the secret or the stored MCP server. Without an answer from GitHub, a token ends by itself, an hour after its start.
- **A GitHub App needs `--limit-by`.** Without it, `afakt mcp server create` fails. An operator who wants no limits says so with `--no-limits`.
- **To check a new credential,** its provider lists the server's tools with it. The same deny list as for calls applies, and the check follows no redirect.
- **All agents share the credential.** The other server sees one account, and only afakt's records tell which agent called. A credential can have more rights than each single agent, as on GitHub. The gateway then [limits the tools and their arguments](calls.md#limits-on-arguments).
- **The gateway never puts a credential into an answer.** It doesn't search the answers of a server for one either, [as with models](../workloads/network-credentials.md#the-answer).

### Sign-in

Harnesses can't finish a sign-in during a run. The `afakt` command signs in instead, as a client of its own and never as a vendor's program:

1. On their own computer, the operator runs `afakt secret create mcp-login NAME --url URL`. A browser opens with the service's sign-in.
2. For the client's ID, the command takes the one from `--client-id`, or registers itself if the service allows that.
3. Afterward, the browser comes back to the command, or the operator pastes the address. This sign-in uses Proof Key for Code Exchange (PKCE), and the command checks `state`.
4. Over the Unix socket, the server gets the result and the service's address for renewals. Neither appears on the screen.

**A renewal goes only to that stored address.** It's often on another host, and gets the most valuable part of the sign-in. For that reason, afakt never looks it up again. The deny list applies there too, and afakt follows no redirect.

### Expired credentials

| Situation | What afakt does |
| --- | --- |
| A sign-in has less than 5 minutes left | It renews the sign-in before the next call, once for all callers, and first saves the [new version](../secrets/rotation.md#versions) |
| The service refuses a sign-in with a `401` | It renews once and sends the call again. After a `401`, the service hasn't acted on the call |
| The renewal fails, or the service refuses a token | The state is `needs-credential`. Calls get an [error that says so](protocol.md#errors), and the operator gets an [alarm](plan.md#faults-and-alarm) |
| The credential is fine, and may not do this | The agent gets the service's answer |

Tools of other servers go on meanwhile. After `afakt secret rotate`, the next call uses the new version.
