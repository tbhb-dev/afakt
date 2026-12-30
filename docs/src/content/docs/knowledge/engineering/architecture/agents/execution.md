---
type: Architecture
title: Agent execution
description: One agent launch from its start to its result, as main runs it and as planned. Covers the agent spec, the call from a workflow, and what happens when a part fails or restarts.
x-afakt-id: 01mayhaqj1fgwt1njc5mj2r1a9
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-5
  at: "2026-12-28T14:38:00Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-5
      effort: high
      at: "2026-12-28T14:38:00Z"
tags: [afakt, agents, architecture]
sidebar: {order: 1}
x-afakt-paths:
  - internal/app/agent/
  - internal/workflow/
  - internal/adapter/inbound/temporalworker/
  - internal/adapter/outbound/temporalserver/agent.go
  - internal/adapter/inbound/httpapi/agent.go
  - internal/domain/agent/
x-afakt-relations:
  describes:
    - ../../../../../../systems/server.yaml
    - ../../../../../../systems/worker.yaml
    - ../../../../../../systems/agent-commands.yaml
    - ../../../../../../requirements/server/accepted-launch.yaml
    - ../../../../../../requirements/server/launch-without-result.yaml
    - ../../../../../../requirements/server/result-without-worker.yaml
    - ../../../../../../requirements/server/cause-of-failed-start.yaml
    - ../../../../../../requirements/server/records-after-restart.yaml
    - ../../../../../../requirements/server/drafts-in-result.yaml
    - ../../../../../../requirements/server/invalid-draft.yaml
    - ../../../../../../requirements/server/run-files-limit.yaml
    - ../../../../../../requirements/worker/files-of-this-launch.yaml
    - ../../../../../../requirements/worker/fresh-input.yaml
    - ../../../../../../requirements/workload/run-files-read-only.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Agent execution

This page follows one launch from its start to its result. First comes the code on `main`, read from its packages. Then come the steps that follow it, in the order they're built. [Agent architecture](index.md) says where this layer ends and the workloads below it begin.

## Terms

| Term | Meaning |
| --- | --- |
| **Harness** | The vendor's program that runs a coding agent, such as Claude Code, Codex, or Antigravity (`agy`) |
| **Launch** | One run of a harness, as the main process of one [workload instance](../workloads/instances.md). It ends with that process |
| **Agent** | What the server keeps behind each [agent task or conversation](tasks-and-conversations.md#the-agent-behind-both) (planned). It has one or more launches, one after another. See [Agent identity](identity.md) |
| **Agent spec** | An `AgentProfileSpec`, with the harness, the accounts, the model, and the restrictions of an agent. See [the agent spec](spec/index.md) |
| **Mode** | How afakt drives the harness: `headless`, with one prompt and its printed result, or `acp`, over the [Agent Client Protocol](https://agentclientprotocol.com/) (ACP) |
| **Session** | The conversation that a harness keeps. A launch can work in more than one, and a session can span launches |
| **Agent profile** | A named agent spec, `AgentProfile`, with the highest security level. See [The agent profile](#the-agent-profile) |

**A launch is one run of an agent, and the main process of one instance.** The program that runs the agent is the main process of the workload's main container. When it ends, the launch has ended. An agent that somebody starts by hand, in a `shell` of a one-off workload, is a command like any other. It isn't a launch.

## A launch on main

![The caller posts the launch request to afakt server on its Unix socket. The server checks the caller and the LLM profile, and starts AgentLauncher in Temporal on the worker's queue. afakt-worker takes RunHarness from that queue. It creates a local workload, whose main process is Claude Code with the prompt. Claude Code's model requests go through the supervisor to the LLM gateway in afakt server, which adds the secret and calls the model provider. The output and the outcome go back to Temporal. The caller asks the server for the result, and the server reads it from Temporal.](./launch-today.d2)

1. **The request.** The caller sends `POST /api/v1/agent-launch-requests` to the server's Unix socket. Any other user gets `403 not-allowed`, because `secretRoutes` in `internal/adapter/inbound/httpapi/secrets.go` compares the peer's user ID. The body has `worker`, `harness`, `llmProfile`, `imageDigest`, `prompt`, and optionally `model`, `effort`, `harnessSettings`, `timeLimitSeconds`, and `repository`. With a `repository`, the agent starts in that commit, with its history and a detached `HEAD`. `Launch.Validate` in `internal/domain/agent/launch.go` accepts only `claude` with a `claude-code` profile, `codex` with a `codex` profile, or `agy` with an `agy` profile and no command list, an image digest, a prompt of up to 256 KiB (184 KiB for `agy`), and a time limit of 1 minute to 2 hours. The prompt is valid UTF-8 without a NUL byte, and has more than white space. A model's name has up to 64 characters and can't start like an option. An effort is `low`, `medium`, `high`, `xhigh`, or `max`. The server checks no model name against a list.
2. **Admission.** `Service.Submit` in `internal/app/agent` gives the launch an `agent_launch_` ID. For [`harnessSettings.allowedCommands`](spec/allowed-commands.md), even an empty list, the server requires an image that passed the tests of the hook in a workload. `CommandImages` in `internal/domain/agent/launch.go` has the digests, so far only for `arm64`. Only the server checks the digest against that list, because a worker can have another version of it. The server checks that the LLM profile is ready, which can take up to 35 seconds while a person answers a prompt for its secret. Then it starts the workflow and waits up to 5 seconds for Temporal. It answers `202` with the ID and a `Location` header for the result. A `503 temporal-unavailable` comes with that header too, because a start that Temporal didn't confirm may still run.
3. **The workflow.** `AgentStarter.Start` in `internal/adapter/outbound/temporalserver/agent.go` starts `AgentLauncher` as `agent-launch/ID`, on the queue `agents/WORKER`. It refuses a second workflow with the same ID, and Temporal never retries the workflow. The workflow ends an hour, the launch's time limit, and 2 minutes after its start at the latest. `AgentLauncher` in `internal/workflow/agent.go` checks the launch again, and then runs the activity `RunHarness` once, on the same queue. A launch that it refuses is `failed` with `invalid-launch`, and `stderr` says why. That includes a launch with a field that the worker doesn't know, whose name `Launch.UnmarshalJSON` keeps even inside a command entry. A `null` for the settings or the list also fails the launch. A worker has to take the activity within an hour of the submission. From then on, the activity gets the time limit and a minute for the cleanup. Its heartbeat times out after a minute.
4. **The worker.** On a Mac, `afakt-worker --name NAME` polls only `agents/NAME`, through `internal/adapter/inbound/temporalworker`. It runs one activity at a time. After each one, it waits for its slot, a lock file that the supervisor holds until its workload is gone. `CheckWorkerPlatform` lets only a worker on macOS take launches. A named worker on Linux only reports to the server, and never reaches Temporal.
5. **The harness.** `RunHarness` in `internal/workflow/activities/agent.go` checks the launch again, and that its worker field matches this worker. It sends a heartbeat every 10 seconds, and gives the work the time limit of the request: 30 minutes without one, and up to 2 hours. `Runner.Launch` in `internal/app/agent/run.go` runs the harness as the main process of a new local workload, with the prompt on its standard input, which `agy` gets as one line of JSON. That's `claude -p`, `codex exec --json`, or `agy` with `stream-json` for input and output. A launch's model goes to Claude Code and `agy` as `--model` and to Codex as `-m`, and its effort to each as `--effort`. With a command list, the worker sets `AFAKT_ALLOWED_COMMANDS` and passes the hook to Claude Code in `--settings` or to Codex with `-c`. For a launch with a repository, the worker first fetches a Git bundle with the commit's files from the server. The workload checks it out before the harness starts. The image is `ghcr.io/tbhb-dev/afakt-workload-agents` at the request's digest, and the workload gets the launch's LLM profile.
6. **The workload.** `Service.RunMain` in `internal/app/workload/start.go` creates and boots the workload, and attaches to its main process without a terminal. It copies the prompt in and the output out, and removes the workload at the end. The worker keeps one end of a pipe open, and the supervisor reads the other. When the worker ends, the supervisor stops the workload (`internal/adapter/outbound/vmprovider/run.go`).
7. **Model requests.** Claude Code sends them to `llm.afakt.internal`. The supervisor passes each one to the server's LLM gateway, with the workload's ID and the LLM profile in headers. These requests have the workload's ID in them, and not the launch's. [Network credentials](../workloads/network-credentials.md#a-model-request) has their path.
8. **The result.** Claude Code's standard output is its answer. `OutputReader` in `internal/app/agent/output.go` reads both streams while the harness runs. For Codex, it takes the last answer of the last turn from the events, and notes whether Codex completed that turn. For `agy`, it takes the response of the last result, and notes whether that result is a success with a response. Its report has up to 256 KiB of the answer and 16 KiB of standard error, and `conclude` picks the outcome. For `timed-out` and `lost`, `Runner.Launch` then checks whether the workload still exists. It adds `-workload-may-still-run` to the reason when the workload is still there, or when it can't confirm that it's gone. A launch that ended before its workload got an ID skips the check.
9. **Reading the result.** `GET /api/v1/agent-launches/ID/result` waits up to 2 seconds. It answers `202` with `running`, or `200` with the result. `Service.Result` accepts a result only if its launch ID matches, and calls it `succeeded` only after exit code 0 and with no reason.

| Outcome | Reason | When, in `conclude` |
| --- | --- | --- |
| `succeeded` | None | Exit code 0, the output fits, and afakt removed the workload. With Codex, its last turn is also complete. With `agy`, its last result is also `SUCCESS` with a response |
| `failed` | `harness-failed` | Any other exit code, if the output fits and afakt removed the workload. With Codex, also exit code 0 after a turn that failed or didn't finish. With `agy`, also exit code 0 without a `SUCCESS` with a response |
| `failed` | `output-too-large` | afakt knows the exit code, and the answer went over 256 KiB. afakt discards excess standard error without failing the launch |
| `failed` | `workload-not-started` | The workload's main process never started |
| `failed` | `repository-unavailable` | The worker didn't get the commit from the server |
| `failed` | `repository-not-copied` | The workload couldn't check the commit out |
| `failed` | `workload-not-removed` | afakt knows the exit code, but can't confirm the removal |
| `timed-out` | `time-limit` | The time limit ended before the harness did |
| `lost` | `exit-unknown` | Nobody knows how the harness ended |

**The server doesn't store a launch.** Only the history in Temporal records it. The built-in Temporal keeps that history in an SQLite database, `builtin-temporal.db` in the server's folder for data (`internal/adapter/outbound/temporalserver/history.go`), so it's still there after a stop or a `SIGKILL` and a new start. In a test with a `SIGKILL`, a finished launch keeps its result, and a queued one gets its turn. Only a server with PostgreSQL can run without such a folder. It keeps the history in memory, and a restart loses every launch.

**The server itself only keeps which repository and commit a launch gets,** in memory and for about an hour, until the worker fetches them. A restart loses that, also with a folder for data. A launch with a repository that was still in the queue then ends as `failed` with `repository-unavailable` when a worker takes it (`internal/app/agent/repositories.go`).

### When something fails on main

| Failure | Result |
| --- | --- |
| No worker has the name, or it doesn't run | Nobody runs the workflow, which is on the worker's queue too. The launch is `timed-out` with `activity-not-started` at the workflow's limit |
| The worker ends during a launch | The pipe closes, and the supervisor stops the workload. A minute later, the heartbeat has timed out. When a worker runs the workflow again, the launch is `lost` with `heartbeat-timeout-workload-may-still-run`. If none does, it's `timed-out` with `execution-timeout-workload-may-still-run` after the workflow's limit, as [the Mac sleeps](../../faults/mac-sleeps.md) explains. Until then, a read answers `running` |
| The supervisor ends | The exit code is unknown. The launch is `lost` with `exit-unknown` |
| The image is missing, or the virtual machine doesn't boot | `failed` with `workload-not-started`. The worker's log has the cause |
| The harness runs for longer than its time limit | The workload stops, and the launch is `timed-out` with `time-limit` |
| Temporal doesn't answer | `503 temporal-unavailable` for a start or a read. A start may have worked anyway |
| The server restarts | With a folder for data, Temporal goes on with the history from its file. On the server's computer, a running worker connects again without a restart. But a launch that was at work [ends as `lost`](../../faults/remote-worker-unavailable.md#cause) if the server is away for more than some seconds. A launch with a repository that was still in the queue ends as `failed` with `repository-unavailable`. Without a folder, the server has lost every launch, and a read gets `404 launch-not-found` |
| A model request fails | The gateway's error goes to the harness, which handles it like any error from its provider |
| The caller leaves | The launch goes on, and a later read gets its result |

## What comes next

These steps come in this order. In each one, the agents layer uses the API of workloads. Calls only go down.

### The command `afakt agent exec`

`afakt agent exec` creates an [agent task](tasks-and-conversations.md), whose first launch nobody steers. Its first version uses the request that a person sends with `curl` today. The [agent commands](../../../../../../systems/agent-commands.yaml) have draft requirements for it, and these rules follow from them:

- **The agent's needs are options:** `--harness`, and `--llm-profile` with a name such as `claude-code:primary`. The image is optional, and without it afakt takes its own image with the harnesses. If somebody gives one, it needs the digest. Workers only read the image cache of their own computer, so a tag has nothing to resolve against. Tags work once images come through the server.
- **Nobody names a worker** once [the server chooses it](../workloads/scheduling.md). `--worker-selector`, `--priority`, `--cpus`, and `--memory` say what the workload needs, and each is optional. Until then, the command requires `--worker`.
- **`--model` and `--effort` are optional,** like `model` and `effort` in the request.
- **The prompt** comes as text, from a file, or on standard input, and [goes unchanged](../../../../../../requirements/command-line-tool/agent-commands/agent-prompt.yaml).
- **Without `--wait`,** the command prints the launch's ID and ends with status 0 while the agent runs.
- **With `--wait`,** the ID goes to standard error first. When the launch ends, the agent's own output goes to standard output and standard error. The status is 0 only for `Succeeded`, and 1 for any other outcome or failure.
- **Ctrl+C during `--wait` ends only the wait,** with status 2. The agent goes on, and the message shows the command that reads its result.
- **`afakt agent result LAUNCH`** comes in the same step. It shows what `exec --wait` would have shown, or says that the agent hasn't finished.
- **If nobody knows whether the launch started,** the command doesn't send the request again. It warns that the agent may be running, with any ID that the server gave.
- **Text from an agent or its workload,** on a terminal, shows each control character, each control sequence, and each character that turns the direction of text as visible text. Line breaks, tabs, and colors stay. Output to a file keeps the original bytes, as [control sequences](../../../../../../requirements/command-line-tool/agent-commands/agent-control-sequences.yaml) requires.

For the start of a launch, [Temporal doesn't acknowledge an agent launch](../../faults/agent-launch-unacknowledged.md) and [A remote worker is unavailable](../../faults/remote-worker-unavailable.md) are the fault pages. For its end, they're [An agent run's result is incomplete](../../faults/agent-result-incomplete.md) and [Temporal loses an agent launch's result](../../faults/agent-result-lost.md).

- **`list`, `get`, and `kill`** follow later. They work for both modes. Whether `get` or `view` shows one launch is still open, because the workload commands use `view`.
- **An agent doesn't push, open pull requests, or post reviews,** and doesn't get credentials for a forge. The workflow around it does those steps. The agent commits its work, and that commit goes to the forge unchanged. Everything else that it hands back is in its [output](../workloads/input-output.md#for-agents).
- **A workload command can take a launch's ID.** `afakt` asks the agents API for the launch's workload, and then calls the workload API with that workload's ID. The workload API never accepts a launch's ID.

### Launches in the server's database

![Callers create a task, or send a message to a conversation, through the API server. It stores that with a launch and starts the agent dispatcher. A workflow does the same with a call. First, the dispatcher creates a workload that must not start yet, and records which instance belongs to the launch. After that, it lets the workload start. On a worker that the workloads layer finds, the harness runs as the main process. When that ends, the dispatcher reads the output and stores the result. The guest's model and tool requests go to the server.](./launch-planned.d2)

**Callers create a task or a conversation, and never a launch.** A launch is one run of its agent. [Tasks and conversations](tasks-and-conversations.md) has the two types, the [agent behind them](tasks-and-conversations.md#the-agent-behind-both), and [their routes](tasks-and-conversations.md#routes). The server creates each launch. One comes from a new task or from a message, and an interruption can lead to another.

`GET /api/v1/agent-launches` lists the launches of all tasks and conversations, the newest first and in pages (proposed). Each entry has the agent, the harness, the LLM profile, the worker, the workload, the times, and the state or outcome with its reason. A queued launch says why it waits. Prompts and outputs aren't in the list.

- **An agent has at most one launch that hasn't ended.**
- **afakt starts another launch by itself** only to go on with work, as [After a crash](tasks-and-conversations.md#after-a-crash) says for a crash and a provider's limit.
- **Only a request deletes a task or a conversation** (proposed). Its launches go with it. That includes their prompts, answers, stored output, and sessions, and the idempotency key that created it. afakt refuses the request during an open launch. Nobody can delete one launch alone. [Deletion by age](../workloads/storage.md#deletion-by-age) takes only files.
- **Audit entries, events, and alarm occurrences stay after that** (proposed). They name the agent and its launches only by ID, and have their own retention. An ID there may lead nowhere, and the audit log's entry for the [deletion](../audit/actions.md#life-of-a-workload) explains why. If its list of IDs is long, that entry has more than one part.
- **An agent can't delete a task or a conversation** (proposed), neither its own nor another. Otherwise, it could remove the evidence of its own work.

afakt doesn't have any of this yet, and the first build of the agent routes leaves the deletion out.

#### The agent spec

A task or a conversation has the [agent's settings and its workload](tasks-and-conversations.md#names-below-the-types) side by side. `spec.agent` has the settings, inline or as the name of a profile. `spec.workload.template` says what the agent runs in, as a Kubernetes Job contains the template of its pod. From that template, the server creates the agent's workload.

- **A workload template must fit within its profile.** The first version accepts only [some keys](spec/fields.md) of it, and refuses every other one.
- **The server keeps the spec** as [Spec and status](../workloads/instances.md#spec-and-status) says.

| Set by the task or conversation | Recorded for each launch |
| --- | --- |
| The agent profile, and the mode | Harness and LLM profile, which has to be on the agent's list |
| [Rights](identity.md#rights-fixed-at-creation), with the list of LLM profiles and the allowed commands | Model and effort |
| Whom the agent acts for, and the time limit | Workload and instance |
| The highest security level, which also decides whether a launch may run as root | Security level and user |
| | The settings that the harness got, with the commands that it could use |

A [conversation can change its profile](tasks-and-conversations.md#changes-of-a-conversations-profile), and with it what follows from the profile. Nobody can change a task's.

The settings of the harness, such as the model or its tools, have [a design of their own](spec/index.md). It also says which of them can differ between two launches of an agent.

**A caller limits workers with [`workerSelector`](../workloads/scheduling.md#needs-of-a-workload)** in the workload's template, which has no `worker` field. The project's files come from [`workspace.folder`](../workspaces/volume.md#folder).

Compared with the request on `main`, `worker` goes and `imageDigest` becomes the `image` of the main container. `llmProfile` becomes the profile's `llmProfiles`. `timeLimitSeconds` becomes `timeLimit` for a task and `turnTimeLimit` for a conversation, with the unit in the value. The result still says on which worker the agent ran, like `nodeName` of a pod.

#### From the agent to the result

1. **Create.** The API server checks the spec. For a wrong field, an unknown profile, or needs that [no worker could ever meet](../workloads/scheduling.md#a-spec-that-fits-nowhere), it answers with an error and doesn't create anything. Otherwise, it stores the prompt and the inputs in the object store. Then it commits the task or conversation with its agent. For a task, the first launch comes in the same step, in the state `Queued`. A new conversation has no launch until its first message. For each launch, the server starts an [agent dispatcher](../../../terms/agent-dispatcher.md), workflow ID `agent-launch/<id>`.
2. **Check.** The agent dispatcher checks that an account that the agent may use isn't blocked. If each one is at its limit, the launch [waits](#an-account-at-its-limit). Later, with work management, the dispatcher also checks the work key, the caller's name for the work. A project allows one live launch for each work key. A second one ends as `Refused` with the reason `Twin`.
3. **Prepare.** It [picks an account](#an-account-at-its-limit), and creates the workload from the template if the agent doesn't have one yet. The project's files come from [`workspace`](../workspaces/volume.md#sources) in the template. The harness's command goes into the workload's spec, and the prompt goes in as the input of its main process, `stdinContent`. The launch's time limit becomes `activeDeadline`.
4. **Bind.** It [starts the workload on hold](../workloads/launchers.md#a-hold), and then [binds the launch](#the-binding) to it. It calls `Release` only after that. Otherwise, a model request could arrive before the server knows its agent.
5. **Wait.** The [workload dispatcher](../../../terms/workload-dispatcher.md) finds a worker for the workload. Meanwhile, the launch shows as `Queued`, with the workload's reason. The agent dispatcher waits in `WaitRunning` until the harness runs, and changes the launch to `Running`. A launch over ACP then gets its [session owner](#sessions-and-agent-start). After that, the dispatcher waits for the end. If the instance ends before the harness ran, for example because the guest doesn't boot, the launch is never `Running`. The dispatcher goes straight on to the next step, and the launch ends with that reason.
6. **Collect.** After each turn of a conversation, the server [collects the output folder](../workloads/input-output.md#when-afakt-collects-it) and stores the answer with the message. Over ACP, the launch then waits for the next message, and keeps its access to the gateway. Once the instance has ended, the harness's adapter reads the stored output of the containers. The server collects the output folder of the last turn, if it doesn't have it yet, and a [failed output can fail the launch](../workloads/input-output.md#for-agents). The agents layer records whether the workspace changed. Only now does it end the launch's access to the gateway. Then it stores the result, with one outcome: `Succeeded`, `Failed`, `Cancelled`, `TimedOut`, `Lost`, or `Refused`.
7. **Read.** The caller reads the result, the diff, and the output. The [patch](../workspaces/volume.md#the-patch) shows the change, and [the build workflow](../workloads/snapshots.md#the-build-workflow) commits and pushes it. Without a repository, the caller reads the [archive of the files](../workspaces/contents.md#the-archive-of-the-files) instead of a diff.

If something shows only after the creation, the launch ends as `Refused`. An example is a removal of the last worker that fitted. The task or conversation stays, and its launch has the reason.

Each change of a launch's state commits in one transaction with an agent launch event, and sends the event `dev.afakt.agent-launch.changed`. A change of a session sends `dev.afakt.agent-session.changed`. [The delivery of events](../events/delivery.md) says how (proposed). Any change from a state that the launch has left fails a guarded update. Temporal then keeps only the running workflows, and a restart of the server loses nothing that it confirmed.

| Table | Holds |
| --- | --- |
| `agents` | The agent's ID, its rights, the profile in force with its version, and whom the agent acts for. The task or conversation has the [spec](../workloads/instances.md#spec-and-status) |
| `agent_launches` | One run: its agent, state, mode, harness, LLM profile with its provider, the models that its requests used, workload, instance, outcome, and reason |
| `agent_sessions`, and a table that joins sessions and launches | The conversations. See [Sessions](#sessions-and-agent-start) |

- **Each launch points to its workload.** Nothing in the workload's record points back.
- **Until the API has authentication,** the tables have no columns for principals.
- **A launch never lacks its workflow for long.** Every minute, and when it starts, the server compares the launches that haven't ended with the open agent dispatchers. If one is missing or has failed, the server starts it again. Each step first looks for what an earlier try has stored.
- **Cleanup only touches the matching launch.** Late cleanup of an earlier launch leaves the next one alone.
- **After the workload has gone, the result stays,** with the stored output. Nobody needs the worker to read it.
- **For a restart of the worker or the server,** see [Restarts](../06-runtime-view.md#restarts) in the runtime view.

##### The binding

A launch is bound once its row has the workload and the instance that belong to it. From then until the launch's end, the server counts that instance's requests as the launch's.

- **Each binding has a number,** which the agent dispatcher writes into the launch's row before it asks for the instance. The launch's ID and this number are the key of that request. If a step repeats, or a new dispatcher takes over, the key finds the instance that's already there.
- **One transaction binds.** It writes the workload's ID and the ID of the instance, unless somebody has stopped the launch meanwhile. In that case, the dispatcher stops the held workload. Nothing of it has run.
- **A stop is a mark in the launch's row,** as for [the placement of an instance](../workloads/scheduling.md#the-placement-states-of-an-instance). It never goes away. Each step of the dispatcher checks it. If the dispatcher of a stopped launch is missing, the server still starts a new one. That one first looks for an instance with the key of the launch's binding, also when the launch isn't bound. If there is one, it stops it and waits for its end. The launch's end comes after that. Otherwise, a workload could go on without its launch. If the launch is bound, whoever sets the mark also stops the instance right after that. The dispatcher can't do it, because it's waiting for the instance's end. If the server crashes between the two, its check of every minute finds the stopped launch and stops the instance.

##### An account at its limit

The agent's profile has a list of accounts in [`llmProfiles`](tasks-and-conversations.md#llm-profiles), all for one harness. **The server picks one of them for each new instance:**

- It keeps the last account while that one has room.
- It never takes an account that isn't on the list.
- A task or conversation with `spec.agent.llmProfile` gets only that account, and waits while it's at its limit.

A provider can report a limit at any time. That includes the moment between the check and the start. When the gateway learns of one, the agents layer goes through the launches that need this account and don't run yet:

| Launch | What happens |
| --- | --- |
| Not bound | It waits before the binding until the limit resets |
| Bound, and no worker has claimed its workload | It puts the workload on hold, which also takes back a reservation. After the reset, it releases the hold. The workload keeps its age |
| The hold fails with `AlreadyStarted` | The launch goes on, because its workload already belongs to a worker. The provider refuses its requests, and the harness reports that |

If the list has another account that's free, and the task or conversation didn't ask for one, the launch uses it instead, and its record has the account that it used. The first build has one LLM profile for each agent, so there the launch waits. An instance has one account. For that reason, the dispatcher stops the waiting instance first. Then it raises the binding number and asks for a new instance of the same workload with the other account. That one gets the age of the launch, and with it the same place in the queue.

A turn that ends because of a limit [isn't a crash](tasks-and-conversations.md#after-a-crash). The work goes on in a new launch.

##### More work for an agent

Only a conversation takes messages. This part is for [later](spec/later-launches.md), because the first build gives each agent one launch. The route for messages, `afakt agent send`, and `Send` in a workflow use the same function. It stores the message first. What comes next depends on the agent's launch:

| Launch of the agent | What the message does |
| --- | --- |
| None that's open | It becomes the prompt of a new launch |
| Open, over ACP | The session owner passes it on when it's the message's turn. If the launch ends before that, the message starts the next one. A message whose [`root`](tasks-and-conversations.md#root) differs from the launch's waits for a new instance |
| Open and `Headless` | It waits in the queue for the next launch, because a headless harness takes only one prompt |

#### Who does what

| Agents layer (server) | Workloads layer (server and worker) |
| --- | --- |
| Checks the model account and the agent profile | Checks that a registered worker could ever run the spec |
| Writes the spec | Applies it without knowing the reason |
| Stores the prompt | Passes it on as bytes |
| Reads the output with the harness's adapter | Stores the output as bytes |
| Decides the launch's outcome | Says how the workload ended |

An `afakt-worker` serves workloads, and doesn't know whether there's an agent in one. For everything that it needs from one, the agents layer uses the [operations that every launcher has](../workloads/launchers.md#operations). A local launch without a server has the same adapters in the `afakt` command, on top of the same local workloads as `afakt workload run --local`.

On `main`, `RunHarness` and `Runner.Launch` do both sides on the worker. Each part gets one owner:

| Part of `RunHarness` | Owner |
| --- | --- |
| Check of the launch | Agent dispatcher |
| Check that the launch is for this worker | None. The [claim](../workloads/scheduling.md#from-the-reservation-to-the-start) replaces it |
| Command of the harness, and image | The agents layer writes them into the spec. Both harnesses of `main` stay |
| LLM profile | The server [picks one](#an-account-at-its-limit) for each instance |
| Prompt | The agents layer stores it, and the worker's program passes it on as the input |
| Repository | `workspace.folder` in the workload spec has the folder and the commit. The worker gets the commit with the ID of the instance, and the route `/v1/agent-launches/{launch}/repository` goes |
| Boot, and removal with its check | The worker's program, after the claim of the workload runner |
| Time limit | Supervisor, as `activeDeadline` |
| Output | The worker sends it to the server while the process runs, and the server stores it |
| Meaning of the output, and its limits in the result | Adapter of the harness, in the server. Each one keeps its rule from `main` for when a turn counts as complete |
| Outcome | Agent dispatcher, from the end of the instance and the output |

### Agents in a workflow

Workflows start agents too. One of them could have an issue built and reviewed, and then merge the change. For that workflow, an agent is one call:

```go
spec := AgentSpec{Harness: "claude", LLMProfiles: []string{"PROVIDER:NAME"}, Prompt: PromptRef(stored)}
result, err := ExecuteAgent(ctx, "build", spec)
```

The spec is the same as in the API, except that content comes as a reference. The call returns when the agent has done the work: at the end of the launch for a task, and at the end of the turn for a conversation. Over ACP, the launch of a conversation can go on after that. That can take hours, and the server can restart meanwhile. `ExecuteAgent` consists of two calls that a workflow can also use on their own:

```go
agent, err := CreateAgent(ctx, "build", spec)
result, err := agent.Wait(ctx)
again, err := agent.Send(ctx, "fix", PromptRef(findings))
```

- **`CreateAgent`** runs an activity that creates the agent and its launch, with the same function as the API. Then it starts the agent dispatcher as a child workflow, and returns the agent's ID.
- **`Wait`** returns the result of a task, or that of a conversation's newest message, with its [output](../workloads/input-output.md#when-afakt-collects-it). The server stores that before the call returns, so nobody depends on an event. For a conversation, the call doesn't wait for the end of the launch.
- **`Send`** comes with [later launches](spec/later-launches.md). It gives a conversation another message, and waits for the answer and the output of that message. Over ACP, that launch can go on afterward. The agent keeps its files. A review never goes this way, because [the reviewer has to be another agent](identity.md#providers).

**Prompts don't go through a workflow,** as [no content does](../workloads/launchers.md#content-stays-out-of-workflows). Instead, use one of these:

- **An activity makes the prompt,** for example from an issue and its comments. It stores the text itself, and returns a reference with the size and the digest.
- **A template has a name,** and the workflow passes only its short values, such as the number of an issue. The agents layer fills it in when it creates the launch.

The result has the IDs of the agent and the launch, and the outcome with its reason. It refers to the patch or the archive of the files, and to the [output](../workloads/input-output.md#output). The calling workflow has an activity check the output before it uses it.

**The same call never creates two agents.** The key of the creation comes from the calling workflow, the run of that workflow, and the name of the step. If Temporal repeats something after a restart, it finds the agent that's already there. Later, a work key covers the other case, in which two callers want the same work.

| What happens | What the calling workflow gets or does |
| --- | --- |
| The agent fails, or runs out of time | A result with that outcome, and not an error. The code of the workflow says whether to try again with a new agent, or later with `Send` |
| afakt refuses to create the agent, perhaps because no worker could ever run it | `CreateAgent` returns an error with the reason, because there's no agent. `ExecuteAgent` turns that into a result with `Refused` |
| afakt refuses the launch later | A result with `Refused` and the reason. The agent stays |
| Somebody cancels its task | A result with `Cancelled` |
| The worker stops reporting after the claim | The call keeps waiting, and the launch [shows as unreachable](spec/states.md#states). Only a person can [end it](../workloads/scheduling.md#commands-for-workers), and the result is then `Lost`. No time limit of the calling workflow starts a second agent meanwhile |
| Somebody cancels the calling workflow | Its agent stops too. If its launch still waits, it leaves the list. If it runs, the worker stops the instance and cleans up. The calling workflow ends after that |
| The calling workflow ends in another way, such as with an error | The launch goes on, and its result stays with the agent |
| The server restarts | The workflows go on where they were. A `Headless` agent doesn't notice. Over ACP, a restart [interrupts the turn](#a-lost-session-owner), and the call returns `Failed` with the reason `SessionOwnerLost` |

#### A failed calling workflow

The agent goes on. Nothing of it runs inside the workflow that started it. Both dispatchers and the workload runner are workflows with histories of their own. By default, Temporal terminates the children of a workflow that ends. These calls set the parent close policy `ABANDON`, which leaves the children alone when their parent ends, whatever the reason was.

- **Only the connection ends.** Nobody waits for the result anymore. People can still read it, or stop the agent. In the first version, a new run of the workflow doesn't pick it up by itself.
- **A cancellation still arrives.** The policy only covers the end of a workflow. When somebody cancels one, its code passes that on to its agent and waits for the end. But if somebody terminates it, none of its code runs, and the launch goes on.
- **A crash isn't a failure.** After a restart of the server, the calling workflow goes on from its history. After a panic in its code, Temporal tries that step again until a fixed version runs. It fails only if its code returns an error, or if its time runs out.
- **A calling workflow with a long history** waits for its open launches before it starts over with an empty one (`ContinueAsNew`). Otherwise, it loses the connection to its child.

One long activity could also start the agent and wait for it. But the agent dispatcher already does that, and the activity would only be a second observer. If it timed out, the agent could still be running, and another try could start a second one.

### A repository

On `main`, a launch can already start in one commit of a repository on the server's computer. Its worker gets that commit from the server, and the workload checks it out. [Workspace contents](../workspaces/contents.md) has the details.

Later, [`workspace`](../workspaces/volume.md#sources) in the workload template says where the project's files come from. That workspace is a volume of the agent's workload.

This is the same for an agent that works on one task alone, and for one that a client controls through the Agent Client Protocol:

1. First, the agents layer creates the agent's workload, unless it has one. The server creates an [instance](../workloads/instances.md#starting-and-stopping).
2. A worker gets a reservation for it and downloads what's missing. Then it claims the workload, and the virtual machine boots.
3. The guest writes the files of [`input`](../workloads/input-output.md#input), if the spec enables it.
4. It creates the main container with the command, the user, the variables, and the port list from its spec, and starts it.
5. When the program ends, the worker sends the [patch](../workspaces/volume.md#the-patch), or the archive of the files if there's no repository. The server also collects the [output](../workloads/input-output.md#when-afakt-collects-it). The agents layer puts them into the launch's result.

#### The run's folders

An agent's workload has an [input and an output folder](../workloads/input-output.md#the-folders) below `/mnt/workload`, each only if the template enables it. The agents layer [tells the agent about both](../workloads/input-output.md#for-agents). An agent's output is a claim. [Nobody trusts what comes out](../workloads/input-output.md#nobody-trusts-what-comes-out). Uploaded files, such as background for a task, come with the RFC on volumes.

On `main`, every container gets `/result`, and none of `/input`, `/context`, or `/output`. `internal/guest/runtime/container_linux.go` binds `/work/result` to `/result`, and `internal/guest/runtime/workload_linux.go` lets Landlock allow writes there. `internal/guest/pid1/init_linux.go` makes `/work/result` as root with mode `0750`, and gives only the workspace to the run user, who can't write to `/result`. Rules for Landlock in `internal/guest/launch/landlock_linux.go` already name `/output`, `/input`, and `/context`.

### Codex and agy

Each harness has an adapter in the agents layer. The adapter knows the harness's command for each mode, the LLM providers that it accepts, and how to read its result. Every harness runs over ACP by default. `Headless` stays supported, and a launch's `mode` says which one it uses.

- **afakt never alters a harness.** It runs the vendor's unaltered program, and only puts the token in place, outside the workload.
- **The outcome comes from the harness's events first,** and from its exit code second (proposed). A harness can exit with 0 after a failed turn.
- **A conversation can use another harness in its next instance,** after a [change of its profile](tasks-and-conversations.md#changes-of-a-conversations-profile).
- **Can a launch use another model than its own?** Harnesses do that for small tasks. Proposal: an API key costs money, so refuse models that aren't on a list for the harness. With a sign-in, only record it.

#### The image with the harnesses

The program that runs an agent is its harness. The image contains that program. afakt builds one image with Claude Code, Codex, and Antigravity (`agy`), on Ubuntu. A launch then needs nothing but the image, and a person doesn't have to add an agent on their own machine. [Container images](../workloads/container-images.md#images-with-agents) says how afakt publishes it.

- **A layer on top of the base image has the harnesses,** in folders under `/opt` (proposed). Tasks may [read and run](../workloads/container-hardening.md#files) what's there, and can't change it in the preset for agents.
- **The build takes each vendor's own file** and checks it against the vendor's hash.
- **The versions are in the repository.** Once a week, afakt takes new ones, and security fixes on the same day (proposed). Before that, each harness has to finish one turn on each CPU type.
- **The base is `buildpack-deps` for Ubuntu 26.04,** pinned by digest. It has certificates, curl, and Git. The image adds [`mise`](https://mise.jdx.dev/) and `af`. It also adds Ubuntu's `libatomic1`, because Node from `mise` doesn't start without it. It doesn't have a repository's other tools: `mise` installs them from the lock of the commit that's checked out.
- **The run user is Ubuntu's own `ubuntu`,** with ID 1000 and the home folder `/home/ubuntu`.
- **The image says what's in it.** A label lists each harness with its version (proposed). The server reads it to decide whether an agent can use the image, and the record of each launch has the digests of the image and of each toolchain snapshot.
- **A new harness version needs a new image.** A workload keeps [the image's digest](../workloads/instances.md#spec-and-status) until somebody changes `image`. That keeps the harness unchanged during a conversation.
- **afakt turns off the harnesses' automatic updates.** Otherwise, a launch could run another version than the one in its record. The image sets `DISABLE_AUTOUPDATER=1` for Claude Code and `AGY_CLI_DISABLE_AUTO_UPDATE=true` for `agy`. For Codex it sets `check_for_update_on_startup = false` in `/etc/codex/config.toml` and `daemon_updates = false` in `/etc/codex/requirements.toml`.
- **Claude Code starts without questions.** `/home/ubuntu/.claude.json` in the image has two settings. `hasCompletedOnboarding` skips the welcome screens, whose check of Anthropic's hosts fails in a workload. `hasTrustDialogAccepted` for `/workspace` answers whether to trust that folder. The preselected answer is to exit, and the virtual machine is the boundary anyway. The file belongs to the run user, because Claude Code rewrites it.
- **Codex starts without questions in `/workspace`.** `/etc/codex/config.toml` in the image marks that folder as trusted. Codex can then read, edit, and run files there under its permission settings, and it loads the folder's own settings. `codex exec` still needs a Git repository there, or its option `--skip-git-repo-check`. A Git repository in a folder below it still asks.
- **The image has Codex's complete package, not only its program.** An interactive `codex` starts a background server, which needs the package. The first interactive start copies it, about 500 MB, into the run user's home folder.
- **`agy` starts without questions and doesn't contain a real token.** Below `/home/ubuntu/.gemini/antigravity-cli/`, `antigravity-oauth-token` stores an expired unified placeholder sign-in, so `agy` asks for a token at each start and afakt answers with a placeholder. `cache/onboarding.json` marks onboarding complete, and `settings.json` trusts `/workspace`. Mode `0600` applies to those files and `0700` to their folders, owned by the run user because `agy` rewrites them.
- **Credentials and conversations are never in a layer.** [Network credentials](../workloads/network-credentials.md) says how an agent gets access to a model.

Each harness has to fit the image's C library. Ubuntu has `glibc`, and so do the builds of Bazel and most other locked tools. Alpine has `musl`, where those don't start, so afakt builds no image with agents on it.

| Harness | Build in the image |
| --- | --- |
| Claude Code | The build for `glibc` |
| Codex | The build for `musl`, which is static. There's no other one for Linux |
| `agy` | The build for `glibc`, which is its only one |

For `agy`, the build takes the hash from the release on GitHub, because the vendor's own list only has the newest version.

### Workers on Linux

On Linux, a worker runs workloads with Cloud Hypervisor. Nothing in the agents layer changes for that, because it only calls the workload API. `CheckWorkerPlatform` goes with step 2 of the [order of work](../workloads/scheduling.md#order-of-work), because the workload runner works on macOS and Linux from the start.

A worker doesn't run code of the agents layer. [Who does what](#who-does-what) has the parts of each side. On the server, the harness's adapter reads the output. A new harness then doesn't need a new worker.

### Sessions and `agent start`

Rulings settle these points, and the rest waits for its own design:

- **A session is the conversation.** It has a transcript and a state, and the harness has an ID of its own for it. Headless launches have sessions too.
- **One launch can work in more than one session,** such as after a `/resume`. One session can span more than one launch, such as after `exec --resume`. A table records when each launch attached to each session, and when it detached.
- **The transcript is a JetStream stream for each session,** with a size limit. The database keeps the session's metadata. Archives belong to the session, and not to a launch.
- **A session has one program at a time.** The next one is a new launch, in a new instance of the same workload. It starts only after the old one's `exit`. It has the same disks, and loads the session from the files on them.
- **A session stays with its harness.** After a change of harness, the new one [starts a session of its own](tasks-and-conversations.md#between-two-harnesses).
- **A position in a log isn't a position in the session.** The server's transcript counts for itself, and goes on across programs, workers, and instances.
- **If a turn was running when the program ended,** the server marks it as interrupted.

The planned steps of a session:

1. `afakt agent start` creates a conversation, whose first launch opens a session over the Agent Client Protocol (ACP). Bytes of the ACP adapter's standard input and output go to the session owner through the guest agent, the hop, `afakt-workload`, and the supervisor link.
2. The session owner is the one ACP client, and it appends each accepted update to the session's capped JetStream stream, fenced by its owner epoch and the stream's expected last sequence.
3. A client attaches over one WebSocket and replays from its cursor, then follows live. One client at a time has the writer lease, and every writer action includes the writer epoch.
4. `afakt agent send` stores a [message](#more-work-for-an-agent), and the session owner passes the stored ones on in order.

#### A lost session owner

The adapter runs in the workload, so it goes on when the server with the session owner stops. After its restart, that server takes over the lapsed lease with the next owner epoch. In hosted mode, another server can do it:

1. With the new epoch, the old owner can't write to the transcript or to the adapter's input anymore.
2. It marks the running turn as `Interrupted`, and [never runs it again](../../../../../../requirements/server/interrupted-turn.yaml).
3. Then it stops the instance and waits for the end of the old program. The launch ends as `Failed` with the reason `SessionOwnerLost` (proposed).
4. A conversation then [waits](tasks-and-conversations.md#after-a-crash). With the next message, a new launch starts and loads the conversation. If one was already waiting, that happens at once. A task goes on by itself, and may get one new message about the turn.

If nothing was running, only the program ends, and the launch ends as `Succeeded`.

**In the first version, the old adapter ends with its owner.** It may wait for an answer that only the old owner knew, and no trial has shown yet that a turn can go on after that. The trials so far started a new adapter and loaded the conversation.

**A restart of the server interrupts each running ACP turn,** also during an upgrade. A launch in `Headless` mode goes on, so a workflow with long turns can choose that mode.

[VM control API](../workloads/vm-control-api.md#programs-with-open-input) has the rules for a program with open input, which an ACP adapter is.

### Launches that follow each other

**Launches that follow each other** run in instances of the agent's one workload. [What survives](../workloads/instances.md#what-survives) from one instance to the next includes the home folder, `/workspace`, and installed packages. [`continuationPolicy`](tasks-and-conversations.md#continuation-policy) says what the new launch gets of the conversation. Another account, user, or security level [needs a new instance](../workloads/instances.md#provider-user-and-security-level) of the same workload. Another agent always gets a workload of its own, as [Agent identity](identity.md#one-principal-for-each-boot) says.

**Over ACP, a running agent can take more than one message.** Between two of them, its program waits, and the workload keeps its memory. After `idleTimeout` without a message, afakt [suspends the instance](../workloads/instances.md#idle-conversations). It waits longer while somebody has a [preview](../workloads/network-ingress.md#states) or the editor of the workload open (proposed). A resume from memory continues the same launch.

### The agent profile

The profile of an agent is a named `AgentProfile` or an inline `AgentProfileSpec`. [Tasks and conversations](tasks-and-conversations.md#names-below-the-types) has its fields. It gives the settings and the limits of the agent's launches:

- **It limits the containers.** No container can have a higher security level than the profile's `max`. A profile can also refuse images that aren't on its list (proposed).
- **It gives the list `llmProfiles`** of accounts that the agent may use. The list then belongs to the agent's rights, as [Providers](identity.md#providers) says.

**A workload doesn't refer to a profile.** The agents layer turns the profile and the choices of the launch into the spec of the workload that it creates, with the user, the Landlock rules, the ports, the security level, and the image. The server's policy checks that spec as it checks anyone's. [Security presets](../workloads/security-presets.md) has the levels.

**The agent has the permission, and the task or conversation makes the choice** (proposed):

- **The workload template may pick a security level,** up to the profile's `max`. A level above it gets `400`. Without a choice, the containers get the profile's `default`.
- **Root is a choice for a launch,** and needs a `max` of `Standard` or higher. A task or a message [sets `root` for it](tasks-and-conversations.md#root). Without that request, the launch runs as the run user, also after an earlier launch as root. No profile makes root the default.
- **Nobody can raise a task's `max`.** A conversation's can rise with a [change of its profile](tasks-and-conversations.md#changes-of-a-conversations-profile).
- **Another security level or user means a new instance** of the same workload, [with the same files](../workloads/instances.md#provider-user-and-security-level).

### Agents that a provider runs

Some providers run the agent themselves, and only send its tool calls to a computer of the customer. [OpenAI](https://developers.openai.com/api/docs/guides/agents-api/environments/self-hosted) and [Anthropic](https://platform.claude.com/docs/en/managed-agents/self-hosted-sandboxes) both call that a self-hosted sandbox. afakt doesn't support this, and nobody has planned it. If it does one day, these rules apply (proposed):

- **Each session of the provider gets a workload of its own.** OpenAI needs one executor for each session anyway. Anthropic also has a [worker](https://platform.claude.com/docs/en/managed-agents/self-hosted-sandboxes-workers) that runs more than one session in one folder. afakt doesn't use that, because sessions could read each other's files.
- **The part that waits for work runs outside the workloads.** Anthropic puts sessions in a queue. The program that takes them from there has the key for the queue, and starts a workload for each one. The workload only gets the secret for its own session.
- **The provider's general API key never enters a workload.** The narrow key for a session or an environment is a secret like any other. See [Network credentials](../workloads/network-credentials.md).
- **A workload only needs connections to the outside.** Both providers work without a port that's open to the internet.

Before afakt runs them, these points need an answer:

- which launch a provider's session belongs to, so that audit records and quotas are right,
- whether the proxy can add the provider's keys to a request, so that they stay out of the guest,
- whether files and processes have to stay between two sessions. At OpenAI, the ID of an environment [doesn't bring back its files](https://developers.openai.com/api/docs/guides/agents-api/environments/lifecycle.md) on another computer, and the app has to keep them,
- how afakt notices that nobody takes work from the queue, that work piles up, or that the provider has a fault,
- what it costs. These interfaces charge for each token through an API key.
