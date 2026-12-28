---
type: Index
title: Agent architecture
description: How afakt runs coding agents on top of workloads, and how it knows which agent asked, for people and agents who change that code.
status: draft
updated: "2026-12-28"
tags: [afakt, agents, architecture]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Agent architecture

The agents layer runs coding agents in workloads. It takes a request for a launch and picks a harness and a workload for it. The harness runs as the workload's main process. Afterwards, the layer keeps the result, and it attributes each request from the workload to the launch.

Workloads below it run any program. They never know that a program is an agent.

| Page | Covers |
| --- | --- |
| [Agent execution](execution.md) | One launch from the request to the result, on `main` and as planned. It includes the failure of each part |
| [Agent identity](identity.md) | Which identities agents and launches have, what a request from a workload counts as, and what `main` lacks |

## Layers

![Three layers. Agents, with launches, agents, sessions, agent profiles, harness adapters, and the attribution of requests, use workspaces and workloads. Workspaces use workloads. A dashed line shows that the attribution reads the workload's proof of the workload and its boot. No arrow points up.](./layers.d2)

**Calls only go down.** The agents layer uses the APIs of workspaces and workloads, and they never call it.

The agents layer uses these parts of workloads:

- **A workload from a spec,** with an image, a command, a user, variables, ports, a security level, an LLM profile, and a workspace.
- **Its main process,** which the layer starts and waits for. On `main`, that's `Service.RunMain` in `internal/app/workload/start.go`.
- **Its files,** to write `/input` and `/context` with `writeRunFiles`, and the copy of `/output` that it sends when its main process ends (proposed).
- **Its view and its deletion.**
- **Access to models,** through the LLM profile that the workload gets at its creation. A raw `afakt workload run --llm-profile` has the same access, without a launch. The table below has the alternative.
- **The proof of each stream to the server.** It proves the workload and its boot.
- **A place on a worker.** Workers, their names, and their slots belong to workloads.

| Access to models | Why |
| --- | --- |
| A capability of the workload, fixed at its creation (this design) | A raw workload with an LLM profile has access without a launch. When a launch runs, the agent's rights can only narrow it |
| A capability of the launch (the alternative) | A raw workload would need a launch for each model request. Otherwise it couldn't use a model |

**A workload never knows launches, harnesses, prompts, agents, their identities, sessions, or agent profiles** (proposed). The workload's record and spec have no field for any of them. [The boundary](#the-boundary) lists where `main` and the pages still mix them.

## How far each part is

| Part | State | Page |
| --- | --- | --- |
| Launch API on the server's Unix socket, for its own user | On `main` | [A launch on main](execution.md#a-launch-on-main) |
| `AgentLauncher` and `RunHarness` in Temporal, with one Mac worker | On `main` | [A launch on main](execution.md#a-launch-on-main) |
| Claude Code in `headless` mode, for up to 5 minutes | On `main` | [A launch on main](execution.md#a-launch-on-main) |
| Model requests through the LLM gateway, for a workload but not a launch | On `main` | [What main lacks](identity.md#what-main-lacks) |
| `afakt agent exec` | Planned | [The command](execution.md#the-command-afakt-agent-exec) |
| Launches in the server's database | Planned | [Launches in the database](execution.md#launches-in-the-servers-database) |
| A repository in the workspace, and more than 5 minutes | Planned | [A repository](execution.md#a-repository-and-more-than-five-minutes) |
| The run's folders | Open | [The run's folders](execution.md#the-runs-folders) |
| Codex and `agy` | Planned | [Codex and agy](execution.md#codex-and-agy) |
| Workers on Linux | Planned | [Workers on Linux](execution.md#workers-on-linux) |
| Sessions and `afakt agent start` | Planned, partly open | [Sessions](execution.md#sessions-and-agent-start) |
| IDs for agents and launches, and the attribution of requests | Planned | [Agent identity](identity.md) |
| The launch token | Planned, partly open | [The launch token](identity.md#the-launch-token) |

## The boundary

These places mix agents with workloads. Each row says which side the thing belongs to, and what this design proposes. Code paths are from `main`.

| Place | What it has | Side | Proposal |
| --- | --- | --- | --- |
| `internal/domain/workload/agent.go`, `internal/app/workload/agent.go` | The launch's types, and the run of the harness | Agents | `internal/domain/agent` and `internal/app/agent`, which call the workload service through a port |
| `internal/app/launch` | Admission and the trust of a result | Agents | It goes into `internal/app/agent` |
| `internal/workflow`, `temporalworker`, `temporalserver/agent.go`, `httpapi/agent.go` | The workflow, the worker's queue, and the routes | Agents | They stay, and workload code never imports them |
| `internal/domain/agentrun` | `Outcome`, and types that only `agentstore` uses | Agents | `Outcome` stays with the agents. No package imports `agentstore`, so it goes with the rest of `agentrun` |
| `.go-arch-lint.yml` | `domain_workload` and `app_workload` may depend on `domain_agentrun` | Agents | No workload or workspace package imports an agent package |
| `ValidWorkerName`, `CheckWorkerPlatform`, `ErrWorkerPlatform`, `ErrNotStarted`, the worker's slot, `LocalOptions.Worker` | The placement and start of a workload. Settings, the workload service, and the provider use them | Workloads | Unchanged. The agents layer only picks the worker |
| `LocalOptions.LLMProfile`, `AllowModel` in the supervisor | Access to models | Workloads | Unchanged. For a launch, the agents layer requests a workload with the right LLM profile |
| Migration `0005`: `workloads.type` allows `agent` | A type for workloads of agents | Agents | It goes with the unused table, which a change in progress drops. A launch points to its workload |
| Migration `0006`: `workload_execs.agent_launch_id` | A launch's ID, which no code writes | Agents | It goes with its table in the same change |
| `secret_audit_events.launch_id` | The launch of a use of a secret. Only `GrantModelRequests` sets it, and nothing calls that | Agents | It can go with that function, and comes back when the server's join fills it |
| `llmlink` sends `Afakt-Workload-Id` and `Afakt-Profile`, and `supervisorlink` believes them | The workload's ID without proof | Workloads | The supervisor's connection proves the workload and its boot |
| `/result` in `internal/guest/runtime`, and `/input`, `/context`, `/output` in the Landlock rules | Folders for a run | Workloads mount them, agents fill them | [The run's folders](execution.md#the-runs-folders) |
| [Workload model](../workloads/model.md), with the type `agent`, a field `profile`, `run_files`, a main process that comes from a launch, and the states `idle` and `busy` | Words for launches and profiles | Workloads | A workload is `busy` while its main process runs. The type and the field go, and whoever creates the workload supplies the command and the folders |
| [Network credentials](../workloads/network-credentials.md), in the path, the limits, and the errors of a model request | The gateway's view of a launch | Workloads, except the step that finds the launch | Each of them counts for the workload's boot. The server's join adds the launch. Errors such as `403 launch-not-running` become errors of the boot |
| [Workload identity](../workloads/identity.md), in the table of keys and the tests from inside a guest | A token of the agents layer | Workloads | An opaque token from the server, which the supervisor adds without reading it |
| [Container hardening](../workloads/container-hardening.md), [Security presets](../workloads/security-presets.md), [Network policies](../workloads/network-policies.md), and [Container init](../workloads/container-init.md). They have rules and variables for launches | Settings that a launch needs | Workloads | The agents layer puts them into the spec. The workload applies them without knowing why |
| [Network ingress](../workloads/network-ingress.md), where tool calls from a port count as the launch's, and a preview keeps a launch running | Attribution and an idle timer | Agents for the attribution, workloads for the ports | The server's join attributes the calls. The agents layer reads the workload's open previews |
| [Command execution](../workloads/command-execution.md), where `{exec_id}` can be a launch's ID | A launch's ID in a workload route | Agents | `afakt` resolves a launch to its workload first. The workload API only takes workload IDs |
| [Runtime view](../06-runtime-view.md), in the model request, the tool call, and the restarts | The join, and the restart of a launch | Agents | They stay there, as views across the layers |

### Neutral parts of a workload

**Nothing, in the recommended design** (proposed). The server joins the proven workload and boot of a stream to the running launch in its own records. A workload only has to number its boots, and to refuse streams from an older boot.

| Option | What the workload knows | Against it |
| --- | --- | --- |
| A join on the server (recommended) | Nothing from above | The server needs the proof of the workload and its boot, which workloads need anyway |
| An opaque owner, set at creation | One string that it never reads | A field for something above, and nothing reads it |
| Free labels, such as `spec.Labels` | Labels, for display only | Anybody who creates a workload can set them. Rights can't depend on them |
| Fields for agents, as on `main` | Launches and agents | It ties the layers together |

For telemetry, the agents layer passes a [trace context](https://www.w3.org/TR/trace-context/) when it creates the workload (proposed). The supervisor's spans then join the launch's trace without the launch's ID.

## Records

The design describes these records. This change brings the drafts for the agent commands.

- **Systems.** They're the [server](../../../../../../systems/server.yaml), the [worker](../../../../../../systems/worker.yaml), and the [agent commands](../../../../../../systems/agent-commands.yaml), whose requirements are in `requirements/command-line-tool/agent-commands/`.
- **Requirements of the server.** They're [accepted launch](../../../../../../requirements/server/accepted-launch.yaml), [launch without a result](../../../../../../requirements/server/launch-without-result.yaml), [result without a worker](../../../../../../requirements/server/result-without-worker.yaml), [cause of a failed start](../../../../../../requirements/server/cause-of-failed-start.yaml), [records after a restart](../../../../../../requirements/server/records-after-restart.yaml), [retried launch](../../../../../../requirements/server/retried-launch.yaml), [silent worker](../../../../../../requirements/server/silent-worker.yaml), [no worker fits](../../../../../../requirements/server/no-worker-fits.yaml), and [worker that fits](../../../../../../requirements/server/worker-that-fits.yaml).
- **Requirement of the worker.** It's [files of this launch](../../../../../../requirements/worker/files-of-this-launch.yaml).
- **Rules.** The rule `go-boundaries-016` in [Go boundaries](../../../../../../rules/engineering/go/boundaries.yaml) keeps agent packages out of workload packages.
- **Threats.** They're [agent runs through Temporal](../../security/threats/agent-runs-through-temporal.md) and [model credential misused](../../security/threats/model-credential-misuse.md).

It doesn't need these kinds of new records:

- **Needs.** [Agents have what they need](../../../../../../needs/agents-have-what-they-need.yaml) already covers the layer.
- **Constraints.** The boundary is afakt's own choice, and no vendor or system forces it.
- **Security controls.** [One connection for each boot](../../security/controls/one-connection-per-boot.md) covers the boot, and a control for the join waits for its code.
- **Terms.** The glossary already has the agent launch and the agent harness, with the launch binding.

## Open questions

These change the design. Each has a recommendation.

- **What's the subject of the launch token, and may the workload read it?** The ruling puts a token for each launch on the outer streams, and decided the subject `workload/ID/launch/ID`, under the workload. Recommendation: the subject `agent/ID/launch/ID`, and the supervisor adds the token without reading it. Until a verifier outside the server needs the token, the server's records are enough.
- **Who fixes the principal of a boot?** The reading of the ruling on rights fixed at creation says that the host fixes it, and that the same agent may launch again in the same boot. In this design, each launch boots a new virtual machine, which the host starts without knowing the agent. Recommendation: the server fixes it in its records when the boot's first stream opens, and the host only numbers boots. A new launch of the same agent starts the same workload again, which is what the ruling's own words allow.
- **Does the workload API accept a launch's ID?** An answer of the agent commands says that a launch's ID works as a workload's ID. Recommendation: `afakt` accepts it and resolves it to the workload. The workload API never sees it.
- **Does the worker run code of the agents layer?** On `main`, `RunHarness` runs on the worker, and the worker runs the harness. Recommendation: the launch's workflow runs on the server's queue, and asks the worker only for workload operations. A new harness then doesn't need a new worker.
