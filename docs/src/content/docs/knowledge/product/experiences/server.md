---
type: Reference
title: Server
description: The first screen of the web UI. Shows whether the server's checks pass, and its version.
status: draft
tags: [web-ui, experiences, health]
sidebar: {order: 1}
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-28T15:33:51Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Server

**Is something wrong with this server, and which version does it have?** The person who runs afakt opens this screen to [see what's going on](../../../../../needs/see-whats-going-on.yaml), without asking an agent. It's the first screen of the web UI, because every server has something to show here.

| | |
| --- | --- |
| What the person decides | Whether to leave the server alone, and if not, where to look |
| How soon | Within minutes of a fault, because agent launches can stop |
| [Display level](../../design/foundations/display-levels.mdx) | 1: the health of the whole server |
| Alarms | None until afakt has alarms. Failed checks come first and stand out |

## Objects

| Object | On this screen | Defined as |
| --- | --- | --- |
| Server | The one that sent the page | [Server](../../../../../systems/server.yaml), a system, and [afakt server](../../terms/afakt-server.md), a term |

A check is an attribute of the server. Nobody does anything with a check alone, so it isn't an object.

## Relationships

| A server | How a person gets there |
| --- | --- |
| Keeps any number of [LLM profiles](llm-profiles.md) | The navigation, on every screen |

This screen always shows one server and never a list, because each server has a web UI of its own at its own address.

## Calls to action

| Action | Who | When |
| --- | --- | --- |
| Open the screen | Anyone who can open the address | First version |
| Refresh | The same people. The screen also does it when its window gets the focus again | First version |
| Restart the server when it's idle | The person who runs it, after a sign-in | Later |

## Attributes

The most important one comes first.

| Rank | Attribute | Why it's there | Comes from |
| --- | --- | --- | --- |
| 1 | Address | With more than one server, a person has to know which one this is | The address of the page |
| 2 | Checks | They say what the server can't do right now | `GET /api/v1/health` |
| 3 | Version | It's the first question after an update, and in a report about a fault | `GET /api/v1/version` |
| 4 | Time of the answer | An old answer says nothing about now | The browser's clock when the answer arrived |

### Checks

The answer has a name and `true` or `false` for each check. The screen turns the name into words. Failed checks come first, and the others follow in the order of this table.

| Name in the answer | On the screen | What it means when it fails | Where to find help |
| --- | --- | --- | --- |
| `database` | Database file | The file or its lock is gone, so the server may not be able to save anything | [Deleted files](../../engineering/faults/server-folder-deleted.md#what-to-do) |
| `postgresql` | PostgreSQL | The server can't read or save its records, and may stop soon | [PostgreSQL is away](../../engineering/faults/postgresql-down.md#what-to-do) |
| `temporal` | Temporal | No agent launch can start, and nobody can read a result | [A launch without an answer](../../engineering/faults/agent-launch-unacknowledged.md#what-to-do) |
| `nats` | NATS | The server has lost its message bus. The help says when it comes back by itself, and what to save before a restart | [NATS is away](../../engineering/faults/nats-down.md#what-to-do) |
| `socket` | Socket for commands | Commands such as `afakt llm profile create` can't get to the server | [Deleted files](../../engineering/faults/server-folder-deleted.md#what-to-do) |
| `model_socket` | Socket for workloads and workers | New connections for model requests and repository downloads fail | [The socket is missing](../../engineering/faults/model-socket-missing.md#what-to-do) |

- **A name that isn't in the answer** is a service or a file that this server doesn't check. The screen leaves it out, because that's no failure. A service inside the server and a database in memory have no check, because they stop together with the server.
- **A name that isn't in this table** still shows up, as the server wrote it.
- **Passed checks don't prove that the server works,** and the screen doesn't claim that. Some faults have no check, such as [a failed service inside the server](../../engineering/faults/built-in-service-fails.md#detection).

## States of the screen

| State | When | First line | Below it |
| --- | --- | --- | --- |
| Loading | No answer has arrived | Asking the server | Nothing. No check looks passed or failed yet |
| Passed | Every check is `true` | 3 of 3 checks pass | The checks |
| Failed | At least one check is `false`. The status is still 200 | 1 of 3 checks fails | The failed checks with their meaning and help, then the others |
| Empty | The answer is `{"status":"ok"}`, because the server has nothing to check | The server answers | It has no checks |
| Half | One of the two routes fails | The part that arrived | Version unknown, or checks unknown |
| Error | Both routes fail, and there's no older answer | The server doesn't answer | How to [start it](../../engineering/faults/server-crash.md#what-to-do) on its own computer |
| Stale | A refresh fails, and there's an older answer | No answer since 14:05 | The old results. They no longer have the marks for passed and failed |

A check that fails isn't an error of the screen. The server has answered, and its answer is what the person came for.
