---
type: RFC Page
title: Tasks and conversations
description: AgentTask, AgentConversation, and AgentProfile, their names and routes, and what happens after a crash or a profile change.
x-afakt-id: 01mb1aay5je2jvehh22terxntc
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T16:31:28Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents]
sidebar: {order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Tasks and conversations

## Two types

| | `AgentTask` | `AgentConversation` |
| --- | --- | --- |
| For | One piece of work, such as a review | Work that goes on with further messages |
| Ends | With a result | When somebody deletes it |
| Profile | Frozen at creation | Can change, and can add rights |
| Mode of the harness | `acp` or `headless` | `acp`, or `headless` with one launch for each message |
| Instances | One, and one more after a crash | A new one after each idle stop, change, or crash |

Each task and each conversation is **one agent**: it has its own ID, rights, and attribution, and `agent/ID` in its identity is that ID. No `Agent` object exists beside them (proposed). A reviewer is another task or conversation, as a [review needs another agent](../../engineering/architecture/agents/identity.md#providers).

A script creates a task, waits for its end, and reads `status.result`. A person starts a conversation, leaves it for a day, and sends another message. The next instance has the same files, installed packages, and conversation.

## Names below the types

```yaml
# An AgentTask
metadata: {name: review-change}
spec:
  agent:
    profile: {name: reviewer}
  prompt: Review the commit in /workspace.
  time_limit: 30m
  workload:
    template:
      spec:
        workspace: {folder: /Users/me/src/example, commit: FULL_COMMIT_ID}
        containers: [{name: main}]
```

| Name | What it holds |
| --- | --- |
| `spec.agent.profile` | The name of an `AgentProfile`, and after creation also its `generation` |
| `spec.agent.spec` | An `AgentProfileSpec` |
| `spec.workload.template` | A [`WorkloadTemplate`](workloads.md#the-template) |

**A caller gives exactly one of `agent.profile` and `agent.spec`.** For a profile name, the server copies its spec into `agent.spec`, fills in the defaults, and keeps the name and version. So one place says what runs, and a later change of the profile doesn't reach this object. Narrowing a named profile takes an inline spec (proposed). A rule for merging two specs would be easy to get wrong.

`AgentProfileSpec` has the fields of today's agent spec for the harness: `harness`, `llm_profile`, `mode`, `model`, `effort`, `harness_settings`, and `security` with its `default` and `max`. The rules for each field stay as in [the agent spec](../../engineering/architecture/agents/spec/fields.md), with the server refusing a restriction without a test.

The workload template must stay within the profile. A template that asks for a higher level than `max`, or a provider that the profile doesn't name, gets `400`.

## Where today's fields go

| Field today | Task | Conversation |
| --- | --- | --- |
| `harness`, `llm_profile`, `model`, `effort`, `harness_settings`, `mode` | `spec.agent.spec` | The same |
| `prompt` | `spec.prompt` | The text of each message |
| `time_limit`, `time_limit_seconds` | `spec.time_limit`, for all its launches together | `spec.turn_time_limit`, for each turn |
| `workload.resources`, `worker_selector`, `priority` | `spec.workload.template.spec` | The same |
| `worker`, on `main` | Dropped. The scheduler picks a worker, and `worker_selector` narrows the choice | The same |
| `image_digest`, `workload.containers` | `spec.workload.template.spec.containers` | The same |
| `repository` | `spec.workload.template.spec.workspace` | The same |
| `other_llm_profiles`, `carry_over`, choices of a message | [Dropped](replaced.md) | [Dropped](replaced.md) |
| New: a limit of continuations | `spec.interruption_limit`, 1 by default | None |
| New: an idle delay | None | `spec.idle_timeout`, `5m` by default |

A task's time limit counts the time that its launches run. Waiting for a worker doesn't count.

## Routes

The routes on the server's socket that the design planned under `/api/v1/agents` split in two. Each launch route moves below its type. Nothing keeps the old paths.

| Today or planned | Task | Conversation |
| --- | --- | --- |
| `POST /api/v1/agents` | `POST /api/v1/agent-tasks` | `POST /api/v1/agent-conversations` |
| `GET /api/v1/agents/{id}` | `GET /api/v1/agent-tasks/{id}`, and a list | `GET /api/v1/agent-conversations/{id}`, and a list |
| `POST /api/v1/agents/{id}/stop` | `POST /api/v1/agent-tasks/{id}/cancel` | `POST /api/v1/agent-conversations/{id}/interrupt` |
| `POST /api/v1/agents/{id}/messages` | None | `POST` and `GET /api/v1/agent-conversations/{id}/messages` |
| Planned deletion | `DELETE /api/v1/agent-tasks/{id}` | `DELETE /api/v1/agent-conversations/{id}` |
| None | None | `PUT /api/v1/agent-conversations/{id}`, with the expected `generation` |
| `GET /api/v1/agents/{id}/launches`, `/{launch}`, `/{launch}/patch`, `/{launch}/workspace-files` | The same below `/agent-tasks/{id}` | The same below `/agent-conversations/{id}` |
| `GET /api/v1/agent-launches`, the list of all | Stays | Stays |
| `POST /api/v1/agent-launch-requests` and `GET /api/v1/agent-launches/{id}/result`, on `main` | Removed | Removed |

`GET /api/v1/workloads/{id}/instances` and `GET /api/v1/workload-instances/{id}` let callers read instances. `GET` and `PUT /api/v1/agent-profiles/{name}` manage profiles.

A creation answers `202` with the object and the `Location` of the new one. A request can repeat with an idempotency key, and then finds what the first one made.

## Launches

A **launch** is one run of the harness, as the main process of one instance. The agents layer records it with its task or conversation, instance, harness, model, and the messages that it handled. Its states, outcomes, and reasons stay as [the design has them](../../engineering/architecture/agents/spec/states.md).

Over ACP, one launch can take more than one message. A headless launch takes one. A task's result is the result of its last launch. A conversation has one answer for each turn, on the launch that gave it.

## Root

A task asks for root with `spec.root`, and a message with `root` in its body. Either needs a `max` of `standard` or higher in the profile. The request holds for the launches that it starts, and a later message without it runs as the run user. A task's automatic continuation keeps the request, because it's the same work (proposed). [A profile with restrictions can't ask](security.md#what-the-mounts-dont-cover).

## After a crash

**A conversation waits.** Its running turn is `interrupted`, and afakt never sends that message again. The next message, or one that was already queued, starts an instance. The prompt that the harness gets says that the last turn stopped.

**A task continues by itself,** `interruption_limit` times, once by default. The new instance loads the conversation and gets a prompt like this: "You were interrupted. Check what's already done before you do more." If the harness can't load the conversation, the prompt also repeats the task. If the agent hadn't started yet, the task starts over with its own prompt. That doesn't count, and the three tries to start a workload still bound it. After the limit, the task is `failed` with the reason `interrupted`.

The same applies when a server takes over a session in the middle of a turn. The [requirement for that](../../../../../requirements/server/interrupted-turn.yaml) has to say that afakt doesn't send the turn's message again, and that a task may get one new message that says so.

A limit of a provider isn't a crash. If a turn ends because of one, a new launch [continues](../../../../../requirements/server/agent-goes-on.yaml) when the provider answers again, and doesn't count.

The same rules hold when the host is gone, except that somebody decides first, as [Crashes](workloads.md#crashes) says.

## Changes of a conversation's profile

- **Who.** The operator or the conversation's creator, never the agent itself. A request from a workload is refused. Nobody grants more than they have: the server checks the new profile against the rights of the caller.
- **Record.** Each change is a new `metadata.generation`, and the server keeps every version.
- **When.** The running turn ends first. Then the server ends the instance, and creates the next one at once if a message waits, or with the next message. afakt doesn't boot a machine that nobody waits for.
- **Taking rights away** acts at once. The gateway and the network rules change under the running instance. A restriction that the harness enforces ends the instance, and the turn is `interrupted`. When a change both adds and takes away, it acts at once.
- **The status says what's in force.** `status.observed_generation` is the version that the running instance has, and the condition `RestartRequired` says that a change waits.

A new `harness` starts a new harness conversation from the workload's files and notes, because a conversation doesn't move between harnesses. afakt keeps the old transcript (proposed).

**A task's profile is frozen,** so no request changes it. A change of a policy, or a revocation, still narrows what it may do, as for [rights today](../../engineering/architecture/agents/identity.md#rights-fixed-at-creation).

## Room for later

Each message has a `sender` with a type and an ID, which the server sets from whoever called. A task or conversation can have a `spec.parent`, a type and an ID that the server sets. Coordination between agents, and an agent's own request for more rights, aren't designed here.
