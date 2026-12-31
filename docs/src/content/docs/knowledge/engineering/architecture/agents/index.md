---
type: Index
title: Agent architecture
description: How afakt runs coding agents on top of workloads, and how it knows which agent asked, for people and agents who change that code.
status: draft
updated: "2026-12-30"
tags: [afakt, agents, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Agent architecture

The agents layer runs coding agents in workloads. Callers create an [agent task or conversation](tasks-and-conversations.md), and its agent has launches, one after another. For each launch, the layer writes the spec of a workload. The harness runs as the workload's main process. Afterwards, the layer keeps the result, and it attributes each request from the workload to the launch.

[One workflow](workflows/index.md) takes each launch from its start to its result (planned).

Workloads below it run any program. They never know that a program is an agent.

| Page | Covers |
| --- | --- |
| [Tasks and conversations](tasks-and-conversations.md) | `AgentTask` and `AgentConversation`, the agent behind them, their routes, crashes, profiles, and the continuation policy |
| [Agent execution](execution.md) | The agent spec, and one launch from its start to its result, on `main` and as planned. It includes the failure of each part |
| [Agent identity](identity.md) | Which identities agents and launches have, what a request from a workload counts as, and what `main` lacks |
| [The agent spec](spec/index.md) | The fields of an agent's spec, how afakt renders them for each harness, and the states of a launch, as planned |

## Layers

![Two layers. Agents, with launches, agents, sessions, agent profiles, harness adapters, and the attribution of requests, use workloads. A dashed line shows that the attribution reads the workload's proof of the workload and its boot. No arrow points up.](./layers.d2)

**Calls only go down.** The agents layer uses the API of workloads, which never calls it. A [workspace](../workspaces/volume.md) is a volume of a workload.

The agents layer uses these parts of workloads:

- **A workload from a template,** with an image, a command, a user, variables, ports, a security level, and a workspace. Each instance of it gets an LLM profile.
- **Its main process,** which the layer starts and waits for. On `main`, that's `Service.RunMain` in `internal/app/workload/start.go`.
- **Its [input and output](../workloads/input-output.md),** and its snapshots.
- **Its view and its deletion.**
- **Access to models,** through the LLM profile of the running instance. A raw `afakt workload run --llm-profile` has the same access, without a launch, as long as no agent has used the workload. After that, a request without a [bound launch](execution.md#the-binding) gets `403 launch-not-running`. For a launch, the server [picks the profile](execution.md#an-account-at-its-limit) from the agent's list.
- **The proof of each stream to the server.** It proves the workload and its boot.
- **A place on a worker.** The [scheduler](../workloads/scheduling.md) of the workloads layer chooses it. The agents layer passes on what the workload needs, and never names a worker.
- **A hold,** so that no workload runs before the agents layer has recorded [its agent](execution.md#from-the-agent-to-the-result).

A workspace starts from a repository or [without one](../workspaces/volume.md#sources). At the end of an instance, the layer gets the stored output, and the workspace's [patch](../workspaces/volume.md#the-patch) or the archive of its files. What becomes of them belongs to the agents layer.

| Access to models | Why |
| --- | --- |
| A capability of the workload, fixed at its creation (this design) | A raw workload with an LLM profile has access without a launch, until an agent uses it. When a launch runs, the agent's rights can only narrow it |
| A capability of the launch (the alternative) | A raw workload would need a launch for each model request. Otherwise it couldn't use a model |

Rulings settle the choice. A local workload specifies its LLM profile. An agent's rights contain its providers, and each instance has one of them.

**A workload never knows launches, harnesses, prompts, agents, their identities, sessions, or agent profiles** (proposed). The workload's record and spec have no field for any of them. [The boundary](#the-boundary) lists where `main` and the pages still mix them.

## How far each part is

| Part | State | Page |
| --- | --- | --- |
| Launch API on the server's Unix socket, for its own user | On `main` | [A launch on main](execution.md#a-launch-on-main) |
| `AgentLauncher` and `RunHarness` in Temporal, with one Mac worker | On `main` | [A launch on main](execution.md#a-launch-on-main) |
| Claude Code, Codex, and `agy` in `headless` mode, for up to 2 hours | On `main` | [A launch on main](execution.md#a-launch-on-main) |
| Model requests through the LLM gateway, for a workload but not a launch | On `main` | [What main lacks](identity.md#what-main-lacks) |
| `afakt agent exec` | Planned | [The command](execution.md#the-command-afakt-agent-exec) |
| Agents and their launches in the server's database | Planned | [Launches in the database](execution.md#launches-in-the-servers-database) |
| Agents that a workflow starts | Planned | [Agents in a workflow](execution.md#agents-in-a-workflow) |
| A commit of a repository on the server's computer, in the workspace | On `main` | [A launch on main](execution.md#a-launch-on-main) |
| A workspace that lasts as long as its workload, across instances | Planned | [The workspace volume](../workspaces/volume.md) |
| The input and output folders | Planned | [The run's folders](execution.md#the-runs-folders) |
| Every harness over the Agent Client Protocol (ACP) | Planned | [Codex and agy](execution.md#codex-and-agy) |
| Workers on Linux | Planned | [Workers on Linux](execution.md#workers-on-linux) |
| Sessions and `afakt agent start` | Planned, with a design of its own later | [Sessions](execution.md#sessions-and-agent-start) |
| IDs for agents and launches, and the attribution of requests | Planned | [Agent identity](identity.md) |
| More than one provider for an agent, one for each instance | Planned | [Providers](identity.md#providers) |
| The launch token | Planned, partly open | [The launch token](identity.md#the-launch-token) |

## The boundary

These places mix agents with workloads. Each row says which side the thing belongs to, and what this design proposes. Code paths are from `main`.

| Place | What it has | Side | Proposal |
| --- | --- | --- | --- |
| `internal/workflow`, `temporalworker`, `temporalserver/agent.go`, `httpapi/agent.go` | The workflow, the worker's queue, and the routes | Both | The agent dispatcher and routes run in the server. The worker takes reservations from the server through its reports. [Who does what](execution.md#who-does-what) has each part |
| `ValidWorkerName`, `CheckWorkerPlatform`, `ErrWorkerPlatform`, `ErrWorkerNoLaunches`, `ErrNotStarted`, the worker's slot, `LocalOptions.Worker` | The placement and start of a workload. Settings, the workload service, and the provider use them | Workloads | They stay there, and the [scheduler](../workloads/scheduling.md) replaces the slot and the name in a launch. `CheckWorkerPlatform` and its errors go |
| `LocalOptions.LLMProfile`, `AllowModel` in the supervisor | Access to models | Workloads | Unchanged. For a launch, the agents layer requests a workload with the right LLM profile |
| Migrations `0005` and `0006`: `workloads.type` allows `agent`, and `workload_execs.agent_launch_id` | Words for agents in two tables that no code used | Agents | None left. Migration `0019` drops both tables, and the files that created them stay. A launch points to its workload |
| `secret_audit_events.launch_id` | The launch of a use of a secret. Only `GrantModelRequests` sets it, and only tests call that. A check ties it to the purpose `model-requests` | Agents | The column, that function, and the check go in a change of their own. The column comes back when the server's join fills it |
| `llmlink` sends `Afakt-Workload-Id` and `Afakt-Profile`, and `supervisorlink` believes them | The workload's ID without proof | Workloads | The supervisor's connection proves the workload and its boot |
| `/result` in `internal/guest/runtime`, and `/input`, `/context`, `/output` in the Landlock rules | Folders for a run | Workloads mount them, agents fill them | [The run's folders](execution.md#the-runs-folders) |
| [Network credentials](../workloads/network-credentials.md), in the path, the limits, and the errors of a model request | The gateway's view of a launch | Workloads, except the step that finds the launch | Each of them counts for the workload's boot. The server's join adds the launch. `403 launch-not-running` comes from the agents layer's lookup |
| [Workload identity](../workloads/identity.md), in the table of keys and the tests from inside a guest | A token of the agents layer | Workloads | An opaque token from the server, which the supervisor adds without reading it |
| [Container hardening](../workloads/container-hardening.md), [Security presets](../workloads/security-presets.md), [Network policies](../workloads/network-policies.md), and [Container init](../workloads/container-init.md). They have rules and variables for agents | Settings that an agent needs | Workloads | The agents layer puts them into the spec. The workload applies them without knowing why |
| [Network ingress](../workloads/network-ingress.md), where tool calls from a port count as the launch's, and a preview keeps a launch running | Attribution and an idle timer | Agents for the attribution, workloads for the ports | The server's join attributes the calls. The agents layer reads the workload's open previews |
| [Runtime view](../06-runtime-view.md), in the model request, the tool call, and the restarts | The join, and the restart of a launch | Agents | They stay there, as views across the layers |

### Neutral parts of a workload

**Nothing, in the recommended design** (proposed). The server knows the workload and boot of a stream, and finds the open launch for them in its own records. A workload only has to number its boots, and to refuse streams from an older boot.

| Option | What the workload knows | Against it |
| --- | --- | --- |
| A join on the server (recommended) | Nothing from above | The server needs the proof of the workload and its boot, which workloads need anyway |
| An opaque owner, set at creation | One string that it never reads | A field for something above, and nothing reads it |
| Free labels, such as `spec.Labels` | Labels, for display only | Anybody who creates a workload can set them. Rights can't depend on them |
| Fields for agents, as on `main` | Launches and agents | It ties the layers together |

For telemetry, the agents layer passes a [trace context](https://www.w3.org/TR/trace-context/) when it creates the workload (proposed). The supervisor's spans then join the launch's trace without the launch's ID.

## Records

The design describes these records. This change brings the drafts for the agent commands, the run's folders, the principal of a boot, and the launch token.

- **Systems.** They're the [server](../../../../../../systems/server.yaml), the [worker](../../../../../../systems/worker.yaml), the [supervisor](../../../../../../systems/supervisor.yaml), the [workload](../../../../../../systems/workload.yaml), and the [agent commands](../../../../../../systems/agent-commands.yaml), whose requirements are in `requirements/command-line-tool/agent-commands/`.
- **Requirements of the server.** They're [accepted launch](../../../../../../requirements/server/accepted-launch.yaml), [launch without a result](../../../../../../requirements/server/launch-without-result.yaml), [result without a worker](../../../../../../requirements/server/result-without-worker.yaml), [cause of a failed start](../../../../../../requirements/server/cause-of-failed-start.yaml), [records after a restart](../../../../../../requirements/server/records-after-restart.yaml), [retried launch](../../../../../../requirements/server/retried-launch.yaml), [silent worker](../../../../../../requirements/server/silent-worker.yaml), [no worker fits](../../../../../../requirements/server/no-worker-fits.yaml), and [worker that fits](../../../../../../requirements/server/worker-that-fits.yaml).
- **Requirements of the server for the run's folders.** They're [drafts in the result](../../../../../../requirements/server/drafts-in-result.yaml), [invalid draft](../../../../../../requirements/server/invalid-draft.yaml), and [limit for the run's files](../../../../../../requirements/server/run-files-limit.yaml).
- **Requirements of the server for a boot and the token.** They're [launch of a stream](../../../../../../requirements/server/launch-of-a-stream.yaml), [request without a launch](../../../../../../requirements/server/request-without-launch.yaml), [new workload for another agent](../../../../../../requirements/server/other-agent-new-workload.yaml), and [token after its launch](../../../../../../requirements/server/token-after-launch.yaml).
- **Requirements of the worker.** They're [files of this launch](../../../../../../requirements/worker/files-of-this-launch.yaml) and [fresh input](../../../../../../requirements/worker/fresh-input.yaml).
- **Requirement of the workload.** It's [read-only run files](../../../../../../requirements/workload/run-files-read-only.yaml).
- **Requirement of the supervisor.** It's [launch token outside the guest](../../../../../../requirements/supervisor/launch-token-outside-guest.yaml).
- **Rules.** The rule `go-boundaries-016` in [Go boundaries](../../../../../../rules/engineering/go/boundaries.yaml) keeps agent packages out of workload packages.
- **Threats.** See [model credential misused](../../security/threats/model-credential-misuse.md). On `main`, whoever can connect to Temporal can also start agents, so [that service has to be one the user trusts](../../security/boundaries/server-and-workers-to-temporal.md). In the design, the server's own Temporal worker serves the agent dispatcher.

It doesn't need these kinds of new records:

- **Needs.** [Agents have what they need](../../../../../../needs/agents-have-what-they-need.yaml) already covers the layer.
- **Constraints.** The boundary is afakt's own choice, and no vendor or system forces it.
- **Security controls.** [One connection for each boot](../../security/controls/one-connection-per-boot.md) covers the boot, and a control for the join waits for its code.
- **Terms.** The glossary already has the agent launch and the agent harness, with the launch binding.

## Changes an earlier ruling

The design departs from these readings of the ruling that fixes an agent's rights when afakt creates it. The readings aren't the operator's own words.

- **A new launch always gets a new boot.** The reading lets the same agent launch again in the same boot. Here, the launch is the main process of an instance, and the virtual machine ends with it. A later launch of the same agent runs in a new instance of the same workload. The ruling's own words allow a new launch in the same workload, and that still holds. See [One principal for each boot](identity.md#one-principal-for-each-boot).
- **The server fixes the principal of a boot, and not the host.** The reading has the host fix it at the boot. Here, the host starts a virtual machine without knowing the agent, and only knows the instance's number. The server's records bind the launch to the workload before the boot, and the boot's first stream ties the boot to that launch. See [One principal for each boot](identity.md#one-principal-for-each-boot).

The run's folders also differ from the ruling on `/output` and `/input`. They're below `/mnt/workload`, each only if the workload enables it, and there's no folder for context. See [The run's folders](execution.md#the-runs-folders).

## Open questions

This question changes the design, and has a recommendation.

- **What's the subject of the launch token?** The token's design, which the operator approved, puts a token for each launch on the streams of the supervisor-server connection, with the subject `workload/ID/launch/ID` under the workload. Recommendation: the subject `agent/ID/launch/ID`. With either subject, the supervisor adds the token without reading it. Until a verifier outside the server needs the token, the server's records are enough.
  - **With a yes,** the token's subject has the agent and the launch, and no longer the workload. A claim binds it to the supervisor's certificate, and the server checks in its records that the launch runs in that certificate's workload.
  - **With a no,** the subject stays under the workload, and the workload's identities contain its launches. The supervisor still adds the token without reading it, and the agent comes only from the server's records.
