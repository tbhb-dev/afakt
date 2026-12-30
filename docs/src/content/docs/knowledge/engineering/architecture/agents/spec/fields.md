---
type: Architecture
title: Agent spec and routes
description: Each field of the agent spec, the routes that create an agent and stop it, what the server refuses, and the files that a launch starts with.
x-afakt-id: 01mb031s55e30b1mfws1h49zkq
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T05:05:00Z"
tags: [afakt, architecture, agents, workloads]
sidebar: {label: Spec and routes, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Agent spec and routes

Callers create an [agent](../../../../terms/agent.md), and afakt creates its [launches](../../../../terms/agent-launch.md), without a separate request for one. [Agent execution](../execution.md#launches-in-the-servers-database) has the dispatcher and the tables, and [States of a launch](states.md) has what a launch can be. This page has what a caller sends and gets.

## Fields of the agent spec

A spec has to name `harness`, `llmProfile`, and `prompt`. Each other one has a default that the last column of the first table names, and `harnessSettings` has a second table of its own right below, with the limit and the default of every key in it.

| Field | Type and limit | Left out |
| --- | --- | --- |
| `harness` | `claude`, `codex`, or `agy` | Refused |
| `llmProfile` | `PROVIDER:NAME`, of [the harness's provider](#providers) | Refused |
| `mode` | `acp` or `headless` | `acp`, once the server has it. Before that, `headless`, and `acp` gets `400` |
| `model` | 1 to 64 characters from letters, digits, and `. _ : / [ ] -`, of which the first is a letter or digit | The harness decides |
| `effort` | `low`, `medium`, `high`, `xhigh`, or `max` | The harness decides |
| `prompt` | Text, up to 256 KiB, or 184 KiB for `agy`, not empty, without NUL | Refused |
| `timeLimit` | A duration from `1m` to `2h`, for each launch | `30m` |
| `harnessSettings` | See the next table | Every default |
| `workload` | A workload spec with the accepted keys below | The defaults of the agent |

Files for `/input` or `/context` and a work key aren't part of the first build. They join the spec with [the run's folders](../execution.md#the-runs-folders) and with work management. Put the task in `prompt`.

| `harnessSettings` | Type and limit | Left out |
| --- | --- | --- |
| `instructions` | Text up to 32 KiB, added to the harness's own instructions (proposed) | None |
| `allowedCommands` | List of `{"command": …, "refusedOptions": […]}`, at most 8 KiB. `[]` allows none, and `null` gets `400` | Every command. See [Allowed commands](allowed-commands.md) |
| `deniedTools` | List of `web` and `subagents` | None denied |
| `mcpServers` | Names of Model Context Protocol (MCP) servers at the gateway. A list with names gets `400` until afakt has a gateway | None |
| `repositorySettings` | [`all`, `text`, or `none`](rendering.md#repository-settings) | `all`, but `text` with `allowedCommands`. The server refuses `all` together with `allowedCommands` |

`workload` accepts these keys (proposed):

| Key | Value | Left out |
| --- | --- | --- |
| `resources` | `vcpus` and `memory` | The defaults of a workload |
| `worker` | The worker's name. It goes once [the scheduler exists](../../workloads/scheduling.md#the-split) | Refused |
| `worker_selector`, `priority` | From the scheduler on, in place of `worker` | Any worker that fits, and `normal` |
| `repository` | `{"folder": …, "commit": …}`: an absolute path on the server's computer, and a whole commit ID | A [workspace without a repository](../../workspaces/contents.md#a-workspace-without-a-repository), which starts empty |
| `containers` | A list with one entry, `{"name": "main", "image": …}`, with the image by its digest | [afakt's image with the harnesses](../execution.md#the-image-with-the-harnesses). Until afakt publishes that one, a spec has to name it |

Any other key gets `400`, because afakt adds the harness's command, the files, and the time limit itself. The meaning of each key is in the [workload spec](../../workloads/spec/fields.md#fields-of-the-workload).

**With a `repository`, the workspace has the commit with its history,** on a detached `HEAD`. A `git diff` there compares it with an earlier commit of that history, so the prompt of a review can give the IDs of both commits. For a base that isn't in the history, or an agent that may not run `git diff`, put the change itself into the prompt. The prompt's limit of 256 KiB then also limits the change, until files in `/context` can take it. For a larger one, the caller has to split the review.

### Providers

| `harness` | Provider in `llmProfile` |
| --- | --- |
| `claude` | `claude-code` |
| `codex` | `codex` |
| `agy` | `agy` |

These are the sign-ins with a subscription. Providers with an API key come later.

### Restrictions and the image

`allowedCommands`, `deniedTools`, and `repositorySettings` with `text` or `none` only take something away. For a spec with one of them, **the image has to be one that afakt's tests of these restrictions ran with**. A release of afakt has the digests of these images (proposed). For any other image, the server answers `400` with the restriction's name. Why so strict? In another image, the harness could have another version, or a variable could move the folder of its settings. The restriction would then fail without an error.

`instructions` need such an image too, because afakt has to know the paths. An agent without restrictions and instructions can use any image that has the harness. That image's own variables then count, for example for the model.

## One launch for each agent

In the first build, creating an agent also creates its only launch. For another try or more work, a caller creates another agent. After its launch, an agent is idle, until somebody deletes it (proposed). A retention time may come later.

[Later launches](later-launches.md) has the design for more: messages, further profiles, and what a launch keeps from the one before.

## Routes

The routes are on the server's Unix socket, for the same caller as the routes for launches have today. They replace `POST /api/v1/agent-launch-requests` and the route for its result. afakt removes the old ones.

| Route | Body | Answer |
| --- | --- | --- |
| `POST /api/v1/agents` | The agent spec | `202` with `agentID` and `launchID`, and `Location` of the launch |
| `POST /api/v1/agents/{id}/stop` | None | `204`, also when no launch is open |
| `GET /api/v1/agents/{id}` | | The spec as sent, and with every default filled in. Also the entry of its newest launch |
| `GET /api/v1/agents/{id}/launches` | | The agent's launches, the newest first |
| `GET /api/v1/agents/{id}/launches/{launch}` | | The entry of the list of launches, and after the end also [the result](#the-result) |
| `GET /api/v1/agents/{id}/launches/{launch}/patch` | | From [step 6](steps.md#steps): the launch's patch unchanged, or `404` if it has none |
| `GET /api/v1/agents/{id}/launches/{launch}/workspace-files` | | From [step 10](steps.md#steps): the archive of the launch's files unchanged, or `404` if it has none |
| `GET /api/v1/agent-launches` | | The [list of launches](states.md#the-list-of-launches) of all agents |

A stop before the claim takes the launch off the waiting list, and nothing of it ever runs. A stop after that ends the workload. The outcome is `cancelled` in both cases, unless the harness had already ended.

While a launch waits, its `reason` says for what, and `createdAt` since when. Its place in the queue and a change of its priority belong to [its workload](../../workloads/scheduling.md), whose ID is in the entry.

## The result

| Field | Value |
| --- | --- |
| `answer` | The harness's final message, up to 256 KiB. The harness's [adapter](rendering.md#the-answer) takes it from the stored output |
| `exitCode`, `stderr` | The harness's own. afakt cuts `stderr` after 16 KiB, and the launch doesn't fail because of that. |
| `ranWith` | Harness, digest of the image, profile, model, effort, and the digests of the files and arguments that the harness got |
| `patch` | From [step 6](steps.md#steps): the size and SHA-256 digest of [the patch](../../workspaces/contents.md#the-patch-in-the-first-part). Missing without a `repository`, or without a whole patch |
| `workspaceFiles` | From [step 10](steps.md#steps): the size and SHA-256 digest of [the archive of the files](../../workspaces/contents.md#the-archive-of-the-files), and the guest's report on it. Missing with a `repository`, or without a whole archive |

**A launch without an answer has failed.** If the harness ends without an error and the final message is empty or only has spaces and line breaks, the outcome is `failed` with `output-missing`. A reached time limit stays `timed-out`. afakt can't tell yet whether an answer has the verdict that the prompt asked for. The caller checks that, until declared drafts exist.

**The server stores the complete output,** up to the workload's limit. For Codex and `agy` that's every event, so it's the transcript too. For Claude Code, it's only the answer in this mode.

**Changes of files come with [step 6](steps.md#steps),** as [the patch](../../workspaces/contents.md#the-patch-in-the-first-part). Before that step, a launch is for work whose result is an answer, such as a review, an audit, or a plan. A launch without a `repository` gives its files back from [step 10](steps.md#steps) on.

## Refused requests

The server checks the whole spec before it stores anything. For a bad value, it answers `400 invalid-request` with the field in `errors[].field`, such as `harnessSettings.deniedTools`. A key that the schema doesn't know also gets `400`, with the key as the field. For a `null` or a wrong JSON type, the `400` has no field. An unknown agent gets `404`.

On `main`, the launch route checks five settings with `ValidateExecutionSettings` in `internal/domain/agent/settings.go`: the harness, the provider of the profile, `model`, `effort`, and `allowedCommands`. A request with a bad one gets an error for the first of them in that order. The agent routes are to use the same function. A launch has no `mode`, and no other key of `harnessSettings`.

- **A restriction without a test** for this harness, mode, and image gets an error with the restriction's field.
- **An unknown field in a stored launch** ends it as `failed` with `invalid-launch`. Until step 4 of the [order of work](steps.md), the worker gets the launch through Temporal, which drops unknown fields when it decodes a typed value. For that reason, afakt's own decoder keeps the name of an unknown field, at any depth. The workflow then refuses the launch before it schedules anything, and the activity checks what it gets once more. A worker and a guest do the same with the fields of a workload, such as `files`.

## Files that afakt writes

To give the harness its settings, the workloads layer needs one general operation: [`files`](../../workloads/spec/volumes.md#files-of-a-launcher). Each has a path, an owner, and a reference to its content, and the guest writes it before the main process starts. Every launcher can use it.

The harness runs as the run user. It can't change or replace a file of `root` if every folder on its path belongs to `root` too. **afakt puts restrictions only into such a file or into the harness's arguments.** What's in the home folder only expresses a wish, because that folder belongs to the run user.
