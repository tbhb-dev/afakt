---
type: Architecture
title: Tasks and conversations
description: AgentTask, AgentConversation, and AgentProfile, their names and routes, and what happens after a crash or a profile change.
x-afakt-id: 01mb1aay5je2jvehh22terxntc
x-afakt-architecture-status: draft
x-afakt-relations:
  derived-from: [../../../rfcs/archived/0008-workload-objects/index.md]
  describes:
    - ../../../../../../requirements/server/interrupted-turn.yaml
    - ../../../../../../requirements/server/agent-goes-on.yaml
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-29T16:31:28Z"
tags: [afakt, agents, workloads, architecture]
sidebar: {order: 0.5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Tasks and conversations

## Two types

| | `AgentTask` | `AgentConversation` |
| --- | --- | --- |
| For | One piece of work, such as a review | Work that goes on with further messages |
| Ends | With a result | When somebody deletes it |
| Profile | Nobody can change it | Can change, and can add rights. One provider for each instance |
| Mode of the harness | The Agent Client Protocol (`ACP`) or `Headless` | `ACP`, or `Headless` with a new instance for each message |
| Instances | One, and one more after a crash or a provider's limit | A new one after a long break, a change that needs it, or a crash, and with `Headless` for each message |

Each task and each conversation has **one agent**. A reviewer is another task or conversation, as a [review needs another agent](identity.md#providers).

Take a script that creates a task and later reads `status.result`. With a conversation, you can leave it for a day. Your next message gets an instance with the files, packages, and conversation from before.

## The agent behind both

Inside the server, an **`Agent`** has what both types share. The agents layer works with it, and most of its code doesn't need to know which type a launch belongs to.

| The agent has | The task or conversation has |
| --- | --- |
| Its own ID, the one in `agent/ID` of its identity and its commits | The name, the prompt or messages, and the limits |
| Its rights, and the profile in force with its version | The spec that a caller wrote |
| Its workload and launches, with their use of models | The phase, and a task's result |

**It has no route and no spec of its own.** Callers create a task or a conversation, and the server creates the agent in the same step. The answer to a new task has the ID of its first launch as well. A conversation gets its first launch with a message, whose answer then has the ID. They see its state at `status.agent` of either type: its ID, workload, newest launch, harness, LLM profile, model, and the version of the spec that's running.

## Names below the types

Both types nest the agent's settings and the workload the same way, so a script that builds one can build the other, as this example of a task shows.

```yaml
# An AgentTask
metadata: {name: review-change}
spec:
  agent:
    profile: {name: reviewer}
  prompt: Review the commit in /workspace.
  timeLimit: 30m
  workload:
    template:
      spec:
        workspace: {folder: {path: /Users/me/src/example, commit: FULL_COMMIT_ID}}
        containers: [{name: main}]
```

| Name | Value |
| --- | --- |
| `spec.agent.profile` | The `name` of an `AgentProfile`. A `generation` picks one of its versions |
| `spec.agent.spec` | An `AgentProfileSpec` |
| `spec.workload.template` | A whole [`WorkloadTemplate`](../workloads/instances.md#the-template). The workload that the server creates from it has [the defaults](../workloads/instances.md#spec-and-status) for what it leaves out |

**A spec has either `agent.profile` or `agent.spec`, never both.** The server doesn't copy a named profile into the task or conversation. It keeps each version of a profile that one of them uses. Without a `generation`, it picks the newest at creation, and `status.agent.profile` has the name and version in force. A later change of the profile doesn't affect the object. To narrow a named profile, send an inline spec instead (proposed), because a rule for merging two specs would be easy to get wrong.

`AgentProfileSpec` has the harness fields: `harness`, `llmProfiles`, `mode`, `model`, `effort`, `harnessSettings`, and `security` with its `default` and `max`. [The agent spec](spec/fields.md) has the rules for each field, and the server still refuses a restriction without a test.

A workload template must fit within its profile. A level above `max` gets `400`, and so does a provider that the profile doesn't have.

## LLM profiles

An LLM profile is one account at a provider, such as `claude-code:primary`. The agent's profile has a list of them in `llmProfiles`, all for its harness, and **the server picks one from the list for each new instance.** Suppose that a conversation started on `claude-code:primary` and then went idle. By the time of the next message, that account has reached its limit. For the next instance, the server picks `claude-code:secondary`.

- **The list is a limit.** An agent never gets an account that isn't on it. A profile for security work can have a list of one.
- **A task or conversation can ask for one account** in `spec.agent.llmProfile`, which has to be on the list. The server then never takes another, and waits while that account is at its limit.
- **The choice isn't in any spec.** The instance's `status.llmProfile` has the name and the reason, and `status.agent.llmProfile` has the name for the newest launch. A workload template with an `llmProfile` gets `400` in a task or conversation.

The server keeps the last account while it has room, because the harness's own conversation works best there. [An account at its limit](execution.md#an-account-at-its-limit) has the rules for picking one. For now, a list only has accounts for one harness.

## Fields

| What | Task | Conversation |
| --- | --- | --- |
| The harness, its model, `effort`, `harnessSettings`, and `mode` | `spec.agent.spec`, or the profile behind `spec.agent.profile` | The same |
| The accounts that the agent may use | `llmProfiles` in the profile | The same |
| One of them that it has to be | [`spec.agent.llmProfile`](#llm-profiles) | The same |
| What the agent should do | `spec.prompt` | The text of each message |
| The time limit | `spec.timeLimit`, for all its launches together | `spec.turnTimeLimit`, for each turn |
| `resources`, `workerSelector`, `priority`, `containers`, and `workspace` | `spec.workload.template.spec` | The same |
| What a new launch keeps | [`spec.continuationPolicy`](#continuation-policy), for a launch after an interruption | The same field, for a launch after a change that restarts the harness |
| How often a task continues after a crash | `spec.interruptionLimit`, 1 by default | None |
| When an idle conversation gives up its slot | None | `spec.idleTimeout`, `5m` by default |

A task's time limit counts the time that its launches run, without the time that it waits for a worker.

## Routes

Tasks and conversations each have routes of their own on the server's socket, and their launches are below them. `main` has none of these routes yet. It starts and reads launches through `/api/v1/agent-launch-requests` and `/api/v1/agent-launches/{id}`, which go with the build of these.

| What | Task | Conversation |
| --- | --- | --- |
| Create | `POST /api/v1/agent-tasks` | `POST /api/v1/agent-conversations` |
| Read one, or a list | `GET /api/v1/agent-tasks/{id}` and `/agent-tasks` | `GET /api/v1/agent-conversations/{id}` and `/agent-conversations` |
| Change the spec | None | `PUT /api/v1/agent-conversations/{id}`, with the expected `generation` |
| Stop the work | `POST /api/v1/agent-tasks/{id}/cancel` | `POST /api/v1/agent-conversations/{id}/interrupt` |
| Send or read messages | None | `POST` and `GET /api/v1/agent-conversations/{id}/messages` |
| Delete | `DELETE /api/v1/agent-tasks/{id}` | `DELETE /api/v1/agent-conversations/{id}` |
| Launches | `/launches`, `/launches/{launch}`, and its `/patch` and `/workspace-files`, below the task | The same below the conversation |

`GET /api/v1/agent-launches` lists the launches of both types.

`GET /api/v1/workloads/{id}/instances` and `GET /api/v1/workload-instances/{id}` let callers read instances. `GET` and `PUT /api/v1/agent-profiles/{name}` manage profiles.

A creation answers `202` with the object and the `Location` of the new one. Suppose that a script doesn't get an answer, perhaps because the server restarted while the script waited. It can then send the same request again with the same idempotency key, and it gets the task that the first request made instead of a second review of the same change. Tasks take no messages.

## Launches

A **launch** is one run of the harness, as the main process of one instance. The agents layer records it with its task or conversation, instance, harness, model, and the messages that it handled. Its states, outcomes, and reasons don't change from [the design](spec/states.md), apart from the [reasons of a failed output](../workloads/input-output.md#output).

Over the Agent Client Protocol, one launch can take more than one message. A headless launch takes one, so each message of a headless conversation gets a new instance. After a resume from memory, a launch also goes on. Results differ. A task's result is that of its last launch, so a continuation after a crash replaces what the interrupted launch had, while a conversation keeps one answer for each turn on the launch that gave it. `status.result` has the answer, the exit code, the patch, the files, and the [output](../workloads/input-output.md#for-agents). In a conversation, the message has the output of its turn. The launch has everything else from today's result, such as the error output and the settings that it ran with.

## Root

A task sets `spec.root` to run as root, and a message sets `root` in its body. Either needs a `max` of `Standard` or higher in the profile. The request applies to the launches that it starts, and a later message without it runs as the run user. What if two messages in a row differ in it? The second one waits for the end of the turn, and gets a new instance.

A task's automatic continuation keeps the request (proposed). It's the same work.

## After a crash

Tasks and conversations differ here on purpose, since nobody may be watching a task while somebody reads each answer of a conversation and can say what to do next.

**A conversation waits.** Its running turn becomes `Interrupted`, and afakt never sends that message again. With the next message, or one already in the queue, the server starts an instance. The prompt that the harness gets says that the last turn stopped.

**A task continues by itself,** `interruptionLimit` times, once by default. With the default [continuation policy](#continuation-policy), the new instance loads the conversation. Its prompt is like this: "Something interrupted you. Check what's already done before you do more." If the harness can't load the conversation, the prompt also repeats the task. An agent that hadn't started yet starts over with its own prompt, which doesn't count against the limit. The workload's three tries to start still bound it. After the limit, the task is `Failed` with the reason `Interrupted`.

A server that takes over a session in the middle of a turn follows these rules too. Its [requirement](../../../../../../requirements/server/interrupted-turn.yaml) says that afakt doesn't send that turn's message again, apart from a task's `spec.prompt` where the new conversation doesn't hold the task. A task may get one new message about the interruption.

Hitting a provider's limit doesn't count as a crash. If a turn ends because of one, a new launch continues the work on [another account of the list](#llm-profiles), unless the task or conversation asked for one account in `spec.agent.llmProfile`. In that case, or with no other account free, it [continues](../../../../../../requirements/server/agent-goes-on.yaml) when the provider answers again. Neither counts against the limit.

With a lost host, somebody decides first, as [Crashes](../workloads/instances.md#crashes) says.

## Changes of a conversation's profile

- **Who.** The operator or the conversation's creator, never the agent itself. The server refuses such a request from a workload. It also checks the new profile against the rights of the caller, so nobody can grant more than they have.
- **Record.** Each change is a new `metadata.generation`, and the server keeps every version.
- **A newer version of the same profile** needs a change too. The caller writes its `generation` into the spec.
- **When.** The running turn ends first. Then the server ends the instance. It creates the next one at once if a message waits, and otherwise with the next message, so that no machine boots for nobody.
- **Taking rights away** acts at once. The gateway and the network rules change under the running instance. Where the change is to a restriction that the harness gets when it starts, the server ends the instance and marks the turn `Interrupted`. This also applies to a change that adds some rights and takes others away.
- **The status says what's in force.** `status.agent.observedGeneration` is the version that the running instance has, and the condition `RestartRequired` says that a change waits.

**A change of `harness`, `model`, or `effort` always needs a new instance,** because the harness has to restart. A change of `llmProfile` or `llmProfiles` needs one only if the running instance has an account that's no longer allowed.

**Nobody can change a task's profile.** A change of a policy, or a revocation, still narrows what the task may do, as for [rights today](identity.md#rights-fixed-at-creation).

## Continuation policy

What does a new launch know about the ones before it? `spec.continuationPolicy` decides that. Tasks and conversations both have it, and `Session` is the default for both.

- **For a task,** it applies after a crash, a provider's limit, or an outage. Nobody can change it after the creation.
- **For a conversation,** it applies after a change that restarts the harness, and a caller can change it together with the profile. It never matters after a break or a crash, because the same harness then loads its own conversation again. It doesn't matter for a new account either. The conversation then [always goes on](#between-two-accounts), because the server may have picked that account by itself.

| `continuationPolicy` | The new launch gets |
| --- | --- |
| `Session`, the default | Everything that the harnesses before it left behind, and the conversation so far |
| `Memory` | What those harnesses noted for themselves, in a new conversation |
| `None` | A new conversation. afakt first removes the conversations and notes of every harness from the home folder |

With `None` or `Memory`, an interrupted task starts over with its own prompt, among the files that it had already changed. It also does the lost work again, so neither is the default. Take a review, though: it shouldn't build on a half-finished one, and `None` gives it a clean start.

**The state adds up over all harnesses that the conversation has ever had,** and not only the last one. Each harness keeps its files in its own folder of the home folder, which stays with the workload. The repository's files and installed packages stay at every level.

### Between two harnesses

No harness can load another one's conversation. **For that case, afakt writes a file with the part that the new harness hasn't seen,** from its own transcript on the server. The first prompt has the path of that file, and of the folders with the other harnesses' notes (proposed).

Suppose that a conversation goes from Claude Code to Codex and back:

1. Codex starts a new conversation. Its file has all turns with Claude Code.
2. Back in Claude Code, the harness loads its own earlier conversation. Its file has the turns with Codex.

With `Session`, after a change of the model or effort alone, the harness loads its conversation, and there's no such file.

### Between two accounts

**The harness first tries to load its own conversation under the new account,** in the way that it offers for this. Claude Code stops before it goes on with a conversation from another account, and has [an option](https://code.claude.com/docs/en/cli-reference) that lets a headless run continue. The provider can still refuse. According to [Anthropic's documentation](https://platform.claude.com/docs/en/build-with-claude/preserved-thinking), Claude Code can get an error 403 for a conversation from another organization, and newer models don't get their earlier thinking back. [OpenAI's API](https://developers.openai.com/api/docs/guides/reasoning) also removes the reasoning of another organization.

If the harness or the provider refuses, the agent goes on as it does [between two harnesses](#between-two-harnesses). It starts a new conversation, and gets the transcript in a file. The files of the workspace and the home folder are there in both cases. Nobody has tried this yet, so it's one of the [trials](../workloads/instance-trials.md).

## Room for later

Each message has a `sender` with a type and an ID, which the server sets from the caller. A task or conversation can have a `spec.parent`, a type and an ID that the server sets. Coordination between agents, and an agent's own request for more rights, come later.
