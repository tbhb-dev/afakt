---
type: RFC Page
title: Agent spec and routes
description: Each field of the agent spec, the routes that create an agent and give it more work, what the server refuses, and the files that a launch starts with.
x-afakt-id: 01mb031s55e30b1mfws1h49zkq
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:05:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, workloads]
sidebar: {label: Spec and routes, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Agent spec and routes

Callers create an [agent](../../terms/agent.md), and afakt creates its [launches](../../terms/agent-launch.md), without a separate request for one. [Agent execution](../../engineering/architecture/agents/execution.md#launches-in-the-servers-database) has the dispatcher and the tables, and [States of a launch](states.md) has what a launch can be. This page has what a caller sends and gets.

## Fields of the agent spec

A spec has to name `harness`, `llm_profile`, and `prompt`. Each other one has a default that the last column of the first table names, and `harness_settings` has a second table of its own right below, with the limit and the default of every key in it.

| Field | Type and limit | Left out |
| --- | --- | --- |
| `harness` | `claude`, `codex`, or `agy` | Refused |
| `llm_profile` | `PROVIDER:NAME`, of a provider that the harness accepts | Refused |
| `other_llm_profiles` | Up to 7 more profiles that a later message may pick (proposed) | None |
| `mode` | `acp` or `headless` | `acp`, once the server has it. Before that, `headless`, and `acp` gets `400` |
| `model` | 1 to 64 characters from letters, digits, and `. _ : / [ ] -`, of which the first is a letter or digit | The harness decides |
| `effort` | `low`, `medium`, `high`, `xhigh`, or `max` | The harness decides |
| `prompt` | Text, up to 256 KiB, not empty, without NUL | Refused |
| `time_limit` | A duration from `1m` to `2h`, for each launch | `30m` |
| `harness_settings` | See the next table | Every default |
| `carry_over` | `none`, `memory`, or `session`. The first build answers `400` to the last two. See [Later stages](index.md#later-stages) | `none` |
| `workload` | A workload spec with the accepted keys below | The defaults of the agent |

Files for `/input` or `/context` and a work key aren't part of the first build. They join the spec with [the run's folders](../../engineering/architecture/agents/execution.md#the-runs-folders) and with work management. Put the task in `prompt`.

| `harness_settings` | Type and limit | Left out |
| --- | --- | --- |
| `instructions` | Text up to 32 KiB, added to the harness's own instructions (proposed) | None |
| `allowed_commands` | List of `{"command": …, "refused_options": […]}`, at most 8 KiB. `[]` allows none, and `null` gets `400` | Every command |
| `denied_tools` | List of `web` and `subagents` | None denied |
| `mcp_servers` | Names of Model Context Protocol (MCP) servers at the gateway. A list with names gets `400` until afakt has a gateway | None |
| `repository_settings` | `all` or `none` | `all`, but `none` with `allowed_commands`. The server refuses `all` together with `allowed_commands` |

`workload` accepts these keys (proposed):

- `resources`, `worker_selector`, and `priority`. Until [the scheduler exists](../../engineering/architecture/workloads/scheduling.md#the-split), a spec has `worker` in place of the last two.
- `repository`, as `{"folder": …, "commit": …}`: an absolute path on the server's computer and a whole commit ID. Without it, the workspace is empty.
- One container with `name` and `image`.

Any other key gets `400`, because afakt adds the harness's command, the files, and the time limit itself. Without `image`, the agent gets [afakt's image with the harnesses](../../engineering/architecture/agents/execution.md#the-image-with-the-harnesses). Until afakt publishes that image, a spec has to name one by its digest (proposed). The fields and their meaning are those of the [workload model](../../engineering/architecture/workloads/model.md#fields-of-the-workload).

## What can change later

| Fixed with the agent | A message may choose | Recorded for each launch |
| --- | --- | --- |
| `mode`, `time_limit`, `harness_settings`, `workload`, and the list of profiles | `harness`, `llm_profile` from the list, `model`, `effort`, `carry_over` | Each of them, with the value that the launch ran with |

Rights, tools, MCP servers, and commands can only get narrower. In the first build, no route changes them, so each launch has those of the spec. `model` and `effort` are no rights, and may differ in both directions.

## Routes

The routes are on the server's Unix socket, for the same caller as the routes for launches have today. They replace `POST /api/v1/agent-launch-requests` and the route for its result. afakt removes the old ones.

| Route | Body | Answer |
| --- | --- | --- |
| `POST /api/v1/agents` | The agent spec | `202` with `agent_id` and `launch_id`, and `Location` of the launch |
| `POST /api/v1/agents/{id}/messages` | `prompt`, and any of `harness`, `llm_profile`, `model`, `effort`, `carry_over` | `202` with `agent_id` and the `launch_id` that gets the message |
| `POST /api/v1/agents/{id}/stop` | None | `204`, also when no launch is open |
| `GET /api/v1/agents/{id}` | | The spec as sent, and with every default filled in |
| `GET /api/v1/agents/{id}/launches` | | The agent's launches, the newest first |
| `GET /api/v1/agents/{id}/launches/{launch}` | | The entry of the list of launches, and after the end also `exit_code`, `stdout`, `stderr`, and what the launch ran with |
| `GET /api/v1/agent-launches` | | The [list of launches](states.md#the-list-of-launches) of all agents |

An agent has no end of its own. After a launch it's idle, until somebody deletes it or its retention time has passed (proposed). At most one launch of an agent is open at a time. A message has these effects:

| Launch | Message |
| --- | --- |
| None open | Starts a new launch. Each choice that it leaves out comes from the spec, and not from the launch before |
| Open over the Agent Client Protocol (ACP), message without choices | The session owner passes it on in its turn |
| Open over ACP with choices, or open and `headless` | `409 agent-busy` |

A message that changes `harness` needs an `llm_profile` for it. It takes no `model` from the spec, because names of models belong to one harness.

## Refused requests

The server checks the whole spec before it stores anything. For a bad value, it answers `400 invalid-request` with the field in `errors[].field`, such as `harness_settings.denied_tools`. A key that the schema doesn't know, a `null`, or a wrong JSON type also gets `400`, without the field. An unknown agent gets `404`.

- **Every profile counts.** For each profile on the list, the server takes the harness that its provider serves, in the agent's mode. That harness has to express every restriction of the spec. An agent with `allowed_commands` can't list a profile of `agy`, and needs `headless`. The field is the restriction.
- **Messages get the same check** before the server stores them.
- **An unknown field in a stored launch** ends it as `failed` with `invalid-launch`, so an older worker never drops a setting without a word.

## Home folder and files

Your spec decides one part of the home folder, the **files of afakt**, which afakt writes again before every start. Everything else there is **state of the harness**: conversations, caches, and memory.

New disks come first. Each launch of an agent starts with a home disk that's new from the image. A hook that an agent writes never reaches its next launch. In the first build, the state of the harness ends with its launch too.

To write those files, the workloads layer needs one general operation. Its spec gets `files`, with up to 32 entries and 1 MiB together (proposed). Each entry has a `path`, a reference to stored content, and an `owner`, which is `run` or `root`. The harness runs as `run` and can't change a file or folder of `root`. Claude Code's settings belong to `root`. The guest writes them before the main process starts and replaces what's there. The field isn't open to callers, and the workloads layer doesn't know which harness reads the files.

A launch records the SHA-256 of each file and of the command's arguments, so you can tell later what the harness got.
