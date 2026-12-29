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
| Mode of the harness | The Agent Client Protocol (`acp`) or `headless` | `acp`, or `headless` with one launch for each message |
| Instances | One, and one more after a crash | A new one after each idle stop, change, or crash |

Each task and each conversation is **one agent**, which has its own ID, rights, and attribution. `agent/ID` in its identity is that ID. afakt has no separate `Agent` object (proposed). A reviewer is another task or conversation, as a [review needs another agent](../../engineering/architecture/agents/identity.md#providers).

Take a script that creates a task and later reads `status.result`. With a conversation, you can leave it for a day. Your next message gets an instance with the files, packages, and conversation from before.

## Names below the types

Both types nest the agent's settings and the workload the same way, so a script that builds one can build the other, as this example of a task shows.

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

| Name | Value |
| --- | --- |
| `spec.agent.profile` | The name of an `AgentProfile`, and after creation also its `generation` |
| `spec.agent.spec` | An `AgentProfileSpec` |
| `spec.workload.template` | A [`WorkloadTemplate`](workloads.md#the-template) |

**A caller gives one of `agent.profile` and `agent.spec`, never both.** For a profile name, the server copies that profile's spec into `agent.spec` and fills in the defaults. It also records the name and version. One place then says what runs, and a later change of the profile leaves this object alone. To narrow a named profile, send an inline spec instead (proposed), because a rule for merging two specs would be easy to get wrong.

Today's harness fields move into `AgentProfileSpec`: `harness`, `llm_profile`, `mode`, `model`, `effort`, `harness_settings`, and `security` with its `default` and `max`. The rules for each field don't change from [the agent spec](../../engineering/architecture/agents/spec/fields.md), and the server still refuses a restriction without a test.

A workload template must fit within its profile. A level above `max` gets `400`, and so does a provider that the profile doesn't have.

## Fields of today's spec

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

A task's time limit counts the time that its launches run, without the time that it waits for a worker.

## Routes

The routes on the server's socket that the design planned under `/api/v1/agents` split in two. Each launch route moves below its type, and the old paths go.

| Today or planned | Task | Conversation |
| --- | --- | --- |
| `POST /api/v1/agents` | `POST /api/v1/agent-tasks` | `POST /api/v1/agent-conversations` |
| `GET /api/v1/agents/{id}` | `GET /api/v1/agent-tasks/{id}`, and a list | `GET /api/v1/agent-conversations/{id}`, and a list |
| `POST /api/v1/agents/{id}/stop` | `POST /api/v1/agent-tasks/{id}/cancel` | `POST /api/v1/agent-conversations/{id}/interrupt` |
| `POST /api/v1/agents/{id}/messages` | None | `POST` and `GET /api/v1/agent-conversations/{id}/messages` |
| Planned deletion | `DELETE /api/v1/agent-tasks/{id}` | `DELETE /api/v1/agent-conversations/{id}` |
| None | None | `PUT /api/v1/agent-conversations/{id}`, with the expected `generation` |
| `GET /api/v1/agents/{id}/launches`, `/{launch}`, `/{launch}/patch`, `/{launch}/workspace-files` | The same below `/agent-tasks/{id}` | The same below `/agent-conversations/{id}` |
| `GET /api/v1/agent-launches`, the list of all | Unchanged | Unchanged |
| `POST /api/v1/agent-launch-requests` and `GET /api/v1/agent-launches/{id}/result`, on `main` | Removed | Removed |

`GET /api/v1/workloads/{id}/instances` and `GET /api/v1/workload-instances/{id}` let callers read instances. `GET` and `PUT /api/v1/agent-profiles/{name}` manage profiles.

A creation answers `202` with the object and the `Location` of the new one. Suppose that a script doesn't get an answer, perhaps because the server restarted while the script waited. It can then send the same request again with the same idempotency key, and it gets the task that the first request made instead of a second review of the same change. Tasks take no messages.

## Launches

A **launch** is one run of the harness, as the main process of one instance. The agents layer records it with its task or conversation, instance, harness, model, and the messages that it handled. Its states, outcomes, and reasons don't change from [the design](../../engineering/architecture/agents/spec/states.md).

Over the Agent Client Protocol, one launch can take more than one message, and a headless launch takes one. Results differ. A task's result is that of its last launch, so a continuation after a crash replaces what the interrupted launch had, while a conversation keeps one answer for each turn on the launch that gave it.

## Root

A task sets `spec.root` to run as root, and a message sets `root` in its body. Either needs a `max` of `standard` or higher in the profile. The request applies to the launches that it starts, and a later message without it runs as the run user. A task's automatic continuation keeps the request, because it's the same work (proposed). [A profile with restrictions can't use it](security.md#programs-from-the-kept-layer).

## After a crash

Tasks and conversations differ here on purpose, since nobody may be watching a task while somebody reads each answer of a conversation and can say what to do next.

**A conversation waits.** Its running turn becomes `interrupted`, and afakt never sends that message again. With the next message, or one already in the queue, the server starts an instance. The prompt that the harness gets says that the last turn stopped.

**A task continues by itself,** `interruption_limit` times, once by default. The new instance loads the conversation and gets a prompt like this: "Something interrupted you. Check what's already done before you do more." If the harness can't load the conversation, the prompt also repeats the task. An agent that hadn't started yet starts over with its own prompt, which doesn't count against the limit. The workload's three tries to start still bound it. After the limit, the task is `failed` with the reason `interrupted`.

A server that takes over a session in the middle of a turn follows these rules too. Its [requirement](../../../../../requirements/server/interrupted-turn.yaml) then needs two statements. afakt doesn't send that turn's message again. A task may get one new message about it.

Hitting a provider's limit doesn't count as a crash. If a turn ends because of one, a new launch [continues](../../../../../requirements/server/agent-goes-on.yaml) when the provider answers again. It doesn't count against the limit.

With a lost host, somebody decides first, as [Crashes](workloads.md#crashes) says.

## Changes of a conversation's profile

- **Who.** The operator or the conversation's creator, never the agent itself. The server refuses such a request from a workload. It also checks the new profile against the rights of the caller, so nobody can grant more than they have.
- **Record.** Each change is a new `metadata.generation`, and the server keeps every version.
- **When.** The running turn ends first. Then the server ends the instance. It creates the next one at once if a message waits, and otherwise with the next message, so that no machine boots for nobody.
- **Taking rights away** acts at once. The gateway and the network rules change under the running instance. Where the harness enforces a restriction, the server ends the instance and marks the turn `interrupted`. This also applies to a change that adds some rights and takes others away.
- **The status says what's in force.** `status.observed_generation` is the version that the running instance has, and the condition `RestartRequired` says that a change waits.

A new `harness` starts a new harness conversation from the workload's files and notes, because a conversation doesn't move between harnesses. afakt keeps the old transcript (proposed).

**Nobody can change a task's profile.** A change of a policy, or a revocation, still narrows what the task may do, as for [rights today](../../engineering/architecture/agents/identity.md#rights-fixed-at-creation).

## Room for later

Each message has a `sender` with a type and an ID, which the server sets from the caller. A task or conversation can have a `spec.parent`, a type and an ID that the server sets. Coordination between agents, and an agent's own request for more rights, aren't part of this RFC.
