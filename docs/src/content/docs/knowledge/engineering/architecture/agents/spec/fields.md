---
type: Architecture
title: Agent spec and routes
description: Each field of the agent spec, the routes that create a task and cancel it, what the server refuses, and the files that a launch starts with.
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

Callers create an [agent task or conversation](../tasks-and-conversations.md), and afakt creates the [launches](../../../../terms/agent-launch.md) of its [agent](../../../../terms/agent.md), without a separate request for one. [Agent execution](../execution.md#launches-in-the-servers-database) has the dispatcher and the tables, and [States of a launch](states.md) has what a launch can be. This page has what a caller sends and gets.

## Fields of the agent spec

An `AgentProfileSpec` has to name `harness` and `llmProfiles`, and a task has to have a `prompt`. Each other field has a default that the last column of the first table names, and `harnessSettings` has a second table of its own right below, with the limit and the default of every key in it.

| Field | Type and limit | Left out |
| --- | --- | --- |
| `harness` | `claude`, `codex`, or `agy` | Refused |
| `llmProfiles` | 1 to 8 values of `PROVIDER:NAME`, each for [the harness's provider](#providers) | Refused |
| `mode` | `ACP` or `Headless` | `ACP`, once the server has it. Before that, `Headless`, and `ACP` gets `400` |
| `model` | 1 to 64 characters from letters, digits, and `. _ : / [ ] -`, of which the first is a letter or digit, without `//` | The harness decides |
| `effort` | `Low`, `Medium`, `High`, `XHigh`, or `Max` | The harness decides |
| `harnessSettings` | See the second table | Every default |
| `security` | `default` and `max`, each `Strict`, `Standard`, or `Privileged`. See [The agent profile](../execution.md#the-agent-profile) | `default` is `Strict` |

A task or conversation has these beside it:

| Field | Type and limit | Left out |
| --- | --- | --- |
| `spec.agent.llmProfile` | One of the profile's `llmProfiles` | The server [picks one](../tasks-and-conversations.md#llm-profiles) |
| `spec.prompt` of a task, or a message's `text` | Text, up to 256 KiB, or 184 KiB for `agy`, not empty, without NUL | Refused |
| `spec.timeLimit` of a task, or `spec.turnTimeLimit` of a conversation | A duration from `1m` to `2h` | `30m` |
| `spec.interruptionLimit` of a task | How often the task [continues after a crash](../tasks-and-conversations.md#after-a-crash) | 1 |
| `spec.idleTimeout` of a conversation | When the [idle conversation gives up its slot](../tasks-and-conversations.md#fields) | `5m` |
| `spec.root` of a task, or a message's `root` | A request to [run as root](../tasks-and-conversations.md#root), which needs a `max` of `Standard` or higher | The run user |
| `spec.workload.template` | A whole [`WorkloadTemplate`](../../workloads/instances.md#the-template). The first build accepts only the keys below | The defaults of the agent |
| `spec.continuationPolicy` | `Session`, `Memory`, or `None`. A task and a conversation [apply it on different occasions](../tasks-and-conversations.md#continuation-policy) | `Session` |

Uploaded files and a work key aren't part of the first build. Files come with the RFC on volumes, and a work key with work management. Put the task in `prompt`.

| `harnessSettings` | Type and limit | Left out |
| --- | --- | --- |
| `instructions` | Text up to 32 KiB, added to the harness's own instructions (proposed) | None |
| `allowedCommands` | List of `{"command": …, "refusedOptions": […]}`, at most 8 KiB. `[]` allows none, and `null` gets `400` | Every command. See [Allowed commands](allowed-commands.md) |
| `deniedTools` | List of `Web` and `Subagents` | None denied |
| `mcpServers` | Names of Model Context Protocol (MCP) servers at the gateway. A list with names gets `400` until afakt has a gateway | None |
| `repositorySettings` | [`All`, `Text`, or `None`](rendering.md#repository-settings) | `All`, but `Text` with `allowedCommands`. The server refuses `All` together with `allowedCommands` |

`spec.workload.template` exposes the whole `WorkloadTemplate`, so a caller can set any field of a workload, also its [`credentials`](../../workloads/spec/fields.md#fields-of-the-workload). The first build is a step toward that, and its `spec.workload.template.spec` accepts only these keys (proposed):

| Key | Value | Left out |
| --- | --- | --- |
| `resources` | `vcpus` and `memory` | The defaults of a workload |
| `workerSelector`, `priority` | Which workers can take the workload, and its urgency | Any worker that fits, and the default priority |
| `workspace` | [`folder`](../../workspaces/volume.md#folder), with an absolute path on the server's computer and a whole commit ID | An empty folder, without Git |
| `containers` | A list with one entry, `{"name": "main", "image": …}`, with the image by its digest | [afakt's image with the harnesses](../execution.md#the-image-with-the-harnesses). Until afakt publishes that one, a spec has to name it |

In the first build, any other key gets `400`, because afakt adds the harness's command, the files, and the time limit itself. At every step, a template that contradicts the agent's profile gets `400` too, such as one with a level above the profile's `max` or with [any `llmProfile`](../tasks-and-conversations.md#llm-profiles). The meaning of each key is in the [workload spec](../../workloads/spec/fields.md#fields-of-the-workload).

**An agent can't give itself a credential,** because an entry of `credentials` takes the [right to use its secret](../../../../rfcs/0009-credential-brokering/rules.md#limits-of-each-part), and the server's policy [denies agents every permission on secrets](../../secrets/access.md#who-can-do-what). In the first build, a caller can't set `credentials` in this template either.

**With `workspace.folder`, the workspace has the commit with its history,** on a detached `HEAD`. A `git diff` there compares it with an earlier commit of that history, so the prompt of a review can give the IDs of both commits. For a base that isn't in the history, or an agent that may not run `git diff`, put the change itself into the prompt. The prompt's limit of 256 KiB then also limits the change. Until a design covers caller uploads, split a review whose change doesn't fit.

### Providers

| `harness` | Provider in `llmProfiles` |
| --- | --- |
| `claude` | `claude-code` |
| `codex` | `codex` |
| `agy` | `agy` |

These are the sign-ins with a subscription. Providers with an API key come later.

### Restrictions and the image

Any image with the harness can use a restriction that passes the new server's [checks for the harness and mode](rendering.md). Image digests play no part in that decision. Before publishing afakt's agents image, the build tests the command hook with Claude Code and Codex on `arm64` and `amd64` (proposed).

Another image can have a different harness version or set a variable that moves the harness's settings folder. Restrictions and `instructions` can fail without an error if the harness looks for them at different paths. That's acceptable because these settings guide a cooperating agent. Variables from the image can also affect the model and effort.

## One launch for each agent

In the first build, creating a task also creates its only launch. For another try or more work, a caller creates another task. After its launch, the agent is idle, until somebody deletes the task (proposed). [Deletion by age](../../workloads/storage.md#deletion-by-age) takes only files.

[Later launches](later-launches.md) has the design for more: messages, and what a launch keeps from the one before.

## Routes

Callers use the server's Unix socket, as for launches today. These routes replace `POST /api/v1/agent-launch-requests` and the route for its result. Afterward, nothing answers at the old ones. [Tasks and conversations](../tasks-and-conversations.md#routes) lists the new ones, and what a creation answers.

For one launch and for the list, these rules come on top:

| Route | Answer |
| --- | --- |
| `GET …/launches/{launch}` | Its entry in the list of launches, and after the end also [the result](#the-result) |
| `GET …/launches/{launch}/patch` | From [step 6](steps.md#steps): the launch's patch unchanged, or `404` if it has none |
| `GET …/launches/{launch}/workspace-files` | From [step 10](steps.md#steps): the archive of the launch's files unchanged, or `404` if it has none |
| `GET /api/v1/agent-launches` | A [list of launches](states.md#the-list-of-launches) of all tasks and conversations |

A cancel before the claim takes the launch off the waiting list, and nothing of it ever runs. A cancel after that ends the instance. Both have the outcome `Cancelled`, unless the harness had already ended.

While a launch waits, its `reason` says for what, and `createdAt` since when. Its place in the queue and a change of its priority belong to [its workload](../../workloads/scheduling.md), whose ID is in the entry.

## The result

| Field | Value |
| --- | --- |
| `answer` | Final message of the harness, up to 256 KiB. Its [adapter](rendering.md#the-answer) takes it from the stored output |
| `exitCode`, `stderr` | From the harness itself. afakt cuts `stderr` after 16 KiB, and the launch doesn't fail because of that. |
| `ranWith` | Harness, digest of the image, profile, model, effort, and the digests of the files and arguments that the harness got |
| `patch` | From [step 6](steps.md#steps): the size and SHA-256 digest of [the patch](../../workspaces/contents.md#the-patch-in-the-first-part). Missing without `workspace.folder`, or without a whole patch |
| `workspaceFiles` | From [step 10](steps.md#steps): the size and SHA-256 digest of [the archive of the files](../../workspaces/contents.md#the-archive-of-the-files), and the guest's report on it. Missing with `workspace.folder`, or without a whole archive |
| `output` | Files from the [output folder](../../workloads/input-output.md#for-agents), if the template enables it |

**A launch without an answer has failed.** If the harness ends without an error and the final message is empty or only has spaces and line breaks, the outcome is `Failed` with `AnswerMissing`. At a time limit, it stays `TimedOut`. Whether an answer has the verdict that the prompt asked for, only the caller can check today. For a result that the server checks, the agent writes `results.json`, with a [`resultsSchema`](../../workloads/input-output.md#output).

**The server stores the complete output,** up to the workload's limit. That's every event of Codex and `agy`, so it's the transcript too. Claude Code gives only the answer in this mode.

**Changes of files come with [step 6](steps.md#steps),** as [the patch](../../workspaces/contents.md#the-patch-in-the-first-part). Before that step, a launch is for work whose result is an answer, such as a review, an audit, or a plan. Without `workspace.folder`, a launch gives its files back from [step 10](steps.md#steps) on.

## Refused requests

The server checks the whole spec before it stores anything. For a bad value, it answers `400 invalid-request` with the field in `errors[].field`, such as `spec.agent.spec.harnessSettings.deniedTools`. A key that the schema doesn't know, a `null`, or a wrong JSON type also gets `400`, without the field. An unknown task or conversation gets `404`.

On `main`, the launch route checks five settings with `ValidateExecutionSettings` in `internal/domain/agent/settings.go`: the harness, the provider of the profile, `model`, `effort`, and `allowedCommands`. A request with a bad one gets an error for the first of them in that order. The routes for tasks and conversations are to use the same function. A launch has no `mode`, and no other key of `harnessSettings`.

- **A restriction without a test** for this harness and mode gets an error with the restriction's field.
- **An unknown field in a stored launch** ends it as `Failed` with `InvalidLaunch`. On `main`, Temporal drops unknown fields when it decodes a typed value. afakt's decoder keeps the name of an unknown field at any depth, so the server can refuse the launch before it schedules anything. A worker and a guest do the same with fields of a workload, such as `files`.

## Files that afakt writes

To give the harness its settings, the workloads layer needs one general operation: [`files`](../../workloads/spec/volumes.md#files-of-a-launcher). Each has a path, an owner, and a reference to its content, and the guest writes it before the main process starts. Every launcher can use it.

The harness runs as the run user. It can't change or replace a file of `root` if every folder on its path belongs to `root` too. **afakt puts restrictions only into such a file or into the harness's arguments.** What's in the home folder only expresses a wish, because that folder belongs to the run user.
