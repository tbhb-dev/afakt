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
| **Launch** | One run of a harness, as the main process of one workload. It ends with that process |
| **Agent** | What a caller creates (planned). It has one or more launches, one after another, and afakt fixes its rights when it creates the agent. See [Agent identity](identity.md) |
| **Agent spec** | The request for a new agent. It has the work, the harness, and the models, and also what the workload needs |
| **Mode** | How afakt drives the harness: `headless`, with one prompt and its printed result, or `acp`, over the [Agent Client Protocol](https://agentclientprotocol.com/) (ACP) |
| **Session** | The conversation that a harness keeps. A launch can work in more than one, and a session can span launches |
| **Agent profile** | The defaults and limits for an agent's harness, models, security level, variables, and network rules. See [The agent profile](#the-agent-profile) |

**A launch is one run of an agent, and one run of the workload's command.** The program that runs the agent is the main process of the workload's main container. When it ends, the launch has ended, and the workload is `exited`. An agent that somebody starts by hand, in a `shell` of an `empty` workload, is a command like any other. It isn't a launch.

## A launch on main

![The caller posts the launch request to afakt server on its Unix socket. The server checks the caller and the LLM profile, and starts AgentLauncher in Temporal on the worker's queue. afakt-worker takes RunHarness from that queue. It creates a local workload, whose main process is Claude Code with the prompt. Claude Code's model requests go through the supervisor to the LLM gateway in afakt server, which adds the secret and calls the model provider. The output and the outcome go back to Temporal. The caller asks the server for the result, and the server reads it from Temporal.](./launch-today.d2)

1. **The request.** The caller sends `POST /api/v1/agent-launch-requests` to the server's Unix socket. Any other user gets `403 not-allowed`, because `secretRoutes` in `internal/adapter/inbound/httpapi/secrets.go` compares the peer's user ID. The body has `worker`, `harness`, `llm_profile`, `image_digest`, `prompt`, and optionally `model`, `effort`, `harness_settings`, `time_limit_seconds`, and `repository`. With a `repository`, the agent starts in a new commit, without history, that has the files of that commit. `Launch.Validate` in `internal/domain/agent/launch.go` accepts only `claude` with a `claude-code` profile, `codex` with a `codex` profile, or `agy` with an `agy` profile and no command list, an image digest, a prompt of up to 256 KiB (184 KiB for `agy`), and a time limit of 1 minute to 2 hours. The prompt is valid UTF-8 without a NUL byte, and has more than white space. A model's name has up to 64 characters and can't start like an option. An effort is `low`, `medium`, `high`, `xhigh`, or `max`. The server checks no model name against a list.
2. **Admission.** `Service.Submit` in `internal/app/agent` gives the launch an `agent_launch_` ID. For [`harness_settings.allowed_commands`](spec/allowed-commands.md), even an empty list, the server requires an image that passed the tests of the hook in a workload. `CommandImages` in `internal/domain/agent/launch.go` has the digests, so far only for `arm64`. Only the server checks the digest against that list, because a worker can have another version of it. The server checks that the LLM profile is ready, which can take up to 35 seconds while a person answers a prompt for its secret. Then it starts the workflow and waits up to 5 seconds for Temporal. It answers `202` with the ID and a `Location` header for the result. A `503 temporal-unavailable` comes with that header too, because a start that Temporal didn't confirm may still run.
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

These steps come in this order. In each one, the agents layer uses the APIs of workloads and workspaces. Calls only go down.

### The command `afakt agent exec`

`afakt agent exec` creates an agent whose first launch nobody steers. Its first version uses the request that a person sends with `curl` today. The [agent commands](../../../../../../systems/agent-commands.yaml) have draft requirements for it, and these rules follow from them:

- **The agent's needs are options:** `--harness`, and `--llm-profile` with a name such as `claude-code:primary`. The image is optional, and without it afakt takes its own image with the harnesses. If somebody gives one, it needs the digest. Workers only read the image cache of their own computer, so a tag has nothing to resolve against. Tags work once images come through the server.
- **Nobody names a worker** once [the server chooses it](../workloads/scheduling.md). `--worker-selector`, `--priority`, `--cpus`, and `--memory` say what the workload needs, and each is optional. Until then, the command requires `--worker`.
- **`--model` and `--effort` are optional,** like `model` and `effort` in the request.
- **The prompt** comes as text, from a file, or on standard input, and [goes unchanged](../../../../../../requirements/command-line-tool/agent-commands/agent-prompt.yaml).
- **Without `--wait`,** the command prints the launch's ID and ends with status 0 while the agent runs.
- **With `--wait`,** the ID goes to standard error first. When the launch ends, the agent's own output goes to standard output and standard error. The status is 0 only for `succeeded`, and 1 for any other outcome or failure.
- **Ctrl+C during `--wait` ends only the wait,** with status 2. The agent goes on, and the message shows the command that reads its result.
- **`afakt agent result LAUNCH`** comes in the same step. It shows what `exec --wait` would have shown, or says that the agent hasn't finished.
- **If nobody knows whether the launch started,** the command doesn't send the request again. It warns that the agent may be running, with any ID that the server gave.
- **Text from an agent or its workload,** on a terminal, shows each control character, each control sequence, and each character that turns the direction of text as visible text. Line breaks, tabs, and colors stay. Output to a file keeps the original bytes, as [control sequences](../../../../../../requirements/command-line-tool/agent-commands/agent-control-sequences.yaml) requires.

For the start of a launch, [Temporal doesn't acknowledge an agent launch](../../faults/agent-launch-unacknowledged.md) and [A remote worker is unavailable](../../faults/remote-worker-unavailable.md) are the fault pages. For its end, they're [An agent run's result is incomplete](../../faults/agent-result-incomplete.md) and [Temporal loses an agent launch's result](../../faults/agent-result-lost.md).

- **`list`, `get`, and `kill`** follow later. They work for both modes. Whether `get` or `view` shows one launch is still open, because the workload commands use `view`.
- **An agent doesn't push, open pull requests, or post reviews,** and doesn't get credentials for a forge. The workflow around it does those steps. The agent may commit checkpoints for the workflow to squash. Its drafts go to `/output`.
- **A workload command can take a launch's ID.** `afakt` asks the agents API for the launch's workload, and then calls the workload API with that workload's ID. The workload API never accepts a launch's ID.

### Launches in the server's database

![Callers create an agent through the API server, which stores the agent with its first launch and starts the agent dispatcher. A workflow does the same with a call. The dispatcher gets a workspace, with or without a repository, from the workspaces layer. Then it starts a workload on hold and records which workload belongs to the launch. After that, it releases the hold. The workloads layer finds a worker and runs the harness as the main process. When that ends, the dispatcher reads the output and stores the result. The guest's model and tool requests go to the server.](./launch-planned.d2)

**Callers create an agent, and never a launch.** An agent lasts, and a launch is one run of it. `POST /agents` takes the [agent spec](../../../terms/agent-spec.md). afakt creates the agent and, in the same transaction, its first launch. It creates each later one too:

| Route | What it does |
| --- | --- |
| `POST /agents` | Creates an agent with its first launch, and answers with both IDs |
| `GET /agents/{id}` | Shows the agent, its spec as the caller sent it, and the resolved version |
| `GET /agents/{id}/launches` and `GET /agents/{id}/launches/{launch}` | Show its launches |
| `GET /agent-launches` | Lists the launches of all agents, the newest first and in pages (proposed). Each entry has the agent, the harness, the LLM profile, the worker, the workload, the times, and the state or outcome with its reason. A queued launch says why it waits. Prompts and outputs aren't in the list |
| `POST /agents/{id}/messages` | Gives the agent [more work](#more-work-for-an-agent) (proposed) |
| `POST /agents/{id}/stop` | Stops the launch, if one waits or runs. The next one comes only when somebody gives the agent work again |

- **An agent has at most one launch that hasn't ended.**
- **afakt doesn't try again by itself.** Whoever wants another try gives the agent its work again, which makes a new launch of the same agent.
- **An agent has no end of its own** (proposed). After a launch, it's idle until somebody deletes it. A retention time may come later.
- **Only a request deletes an agent** (proposed). Its launches go with it. That includes their prompts, answers, stored output, and sessions, and the idempotency key that created the agent. afakt refuses the request during an open launch. Nobody can delete one launch alone.
- **Audit entries, events, and alarm occurrences stay after that** (proposed). They name the agent and its launches only by ID, and have their own retention. An ID there may lead nowhere, and the audit log's entry for the [deletion](../audit/actions.md#life-of-a-workload) explains why. If its list of IDs is long, that entry has more than one part.
- **The workspace of a deleted agent stays** (proposed), until somebody deletes the workspace.
- **An agent can't delete an agent** (proposed), neither itself nor another. Otherwise, it could remove the evidence of its own work.

afakt doesn't have any of this yet, and the first build of the agent routes leaves the deletion out.

#### The agent spec

An [agent spec](../../../terms/agent-spec.md) can contain a workload spec, as a Kubernetes Job contains the template of its pod. The outer fields are about the agent, and `workload` says what it runs in. From this one template, each launch of the agent gets its workload:

```json
{
  "harness": "claude",
  "llm_profile": "PROVIDER:NAME",
  "prompt": "Fix the failing test.",
  "time_limit": "1h",
  "workload": {
    "resources": {"vcpus": 4, "memory": "8GiB"},
    "worker_selector": {"os": "macos"},
    "priority": "normal",
    "containers": [{"name": "main", "image": "ghcr.io/example/agent@sha256:DIGEST"}]
  }
}
```

- **`workload` is the same spec as for any other workload,** and optional. The agents layer adds the user, and what follows from the agent profile, such as the security settings. A selector from the profile adds to the caller's.
- **A caller can't set what the profile decides.** The first version accepts only [some keys](spec/fields.md) of `workload`, and refuses every other one.
- **The server keeps the spec unchanged,** and beside it the version with every default filled in. Later launches use the stored values. A change of the profile only applies to new agents.

| Fixed when afakt creates the agent | Recorded for each launch |
| --- | --- |
| The agent profile, and the mode | Harness and LLM profile, which has to be on the agent's list |
| [Rights](identity.md#rights-fixed-at-creation), with the list of LLM profiles and the allowed commands | Model and effort |
| Whom the agent acts for, and the time limit of each launch | Workload and workspace |
| The highest security level, which also decides whether a launch may run as root | Security level and user |
| | The settings that the harness got, with the commands that it could use |

The settings of the harness, such as the model or its tools, have [a design of their own](spec/index.md). It also says which of them can differ between two launches of an agent.

**Until the scheduler exists, the caller names a worker.** The [second step](../workloads/scheduling.md#the-split) has no `worker_selector` or `priority`, and takes a repository as `main` does:

```json
{
  "harness": "claude",
  "llm_profile": "PROVIDER:NAME",
  "prompt": "Find dead links in the docs.",
  "time_limit": "30m",
  "workload": {
    "worker": "studio",
    "repository": {"folder": "/Users/me/src/example", "commit": "FULL_COMMIT_ID"},
    "containers": [{"name": "main", "image": "ghcr.io/example/agent@sha256:DIGEST"}]
  }
}
```

The third step drops `worker`, without support for the old field. From then on, the example further up applies.

Compared with the request on `main`, `worker` goes and `image_digest` becomes the `image` of the main container. `time_limit_seconds` becomes `time_limit`, with its unit in the value. The result still says on which worker the agent ran, like `nodeName` of a pod.

#### From the agent to the result

1. **Create.** The API server checks the spec. For a wrong field, an unknown profile, or needs that [no worker could ever meet](../workloads/scheduling.md#a-spec-that-fits-nowhere), it answers with an error and doesn't create anything. Otherwise, it stores the prompt and the inputs in the object store. Then it commits the agent and its first launch in the state `queued`, and starts the [agent dispatcher](../../../terms/agent-dispatcher.md), workflow ID `agent-launch/<id>`.
2. **Check.** The agent dispatcher checks the work key, the caller's name for the work, and that the model account isn't blocked. A project allows one live launch for each work key. A second one ends as `refused` with the reason `twin`. If the account is at its limit, the launch [waits](#an-account-at-its-limit).
3. **Prepare.** It gets a workspace from the workspaces layer. If the work has a repository, the workspace starts from one of its commits. Then it writes the workload's spec, with the harness's command, the LLM profile, and the prompt as the input. The launch's `time_limit` becomes `active_deadline`.
4. **Bind.** It [starts the workload on hold](../workloads/launchers.md#a-hold), and then [binds the launch](#the-binding) to it. It calls `Release` only after that. Otherwise, a model request could arrive before the server knows its agent.
5. **Wait.** The [workload dispatcher](../../../terms/workload-dispatcher.md) finds a worker for the workload. Meanwhile, the launch shows as `queued`, with the workload's reason. The agent dispatcher waits in `WaitRunning` until the harness runs, and changes the launch to `running`. A launch over ACP then gets its [session owner](#sessions-and-agent-start). After that, the dispatcher waits for the end. If the start ends before the harness ran, for example because the guest doesn't boot, the launch is never `running`. The dispatcher goes straight on to the next step, and the launch ends with that reason.
6. **Collect.** After the workload's end, the harness's adapter reads the stored output. The agents layer checks the declared drafts and records whether the workspace changed. It ends the launch's access to the gateway. Then it stores the result, with one outcome: `succeeded`, `failed`, `cancelled`, `timed-out`, `lost`, or `refused`.
7. **Read.** The caller reads the result, the diff, and the drafts. afakt applies the workspace's patch to its own copy of the repository at the start commit, and makes any signed commit there, outside the guest. Without a repository, the caller reads the [archive of the files](../workspaces/contents.md#the-archive-of-the-files) instead of a diff, and afakt doesn't make a commit.

If something shows only after the creation, the launch ends as `refused`. Examples are a twin, or a removal of the last worker that fitted. The agent stays, and its launch has the reason.

Each change of a launch's state commits in one transaction with an agent launch event, and sends the event `dev.afakt.agent-launch.changed`. A change of a session sends `dev.afakt.agent-session.changed`. [The delivery of events](../events/delivery.md) says how (proposed). Any change from a state that the launch has left fails a guarded update. Temporal then keeps only the running workflows, and a restart of the server loses nothing that it confirmed.

| Table | Holds |
| --- | --- |
| `agents` | The spec as sent, its resolved version, the rights, and whom the agent acts for |
| `agent_launches` | One run: its agent, state, mode, harness, LLM profile with its provider, the models that its requests used, workload, workspace, outcome, and reason |
| `agent_sessions`, and a table that joins sessions and launches | The conversations. See [Sessions](#sessions-and-agent-start) |

- **Each launch points to its workload.** Nothing in the workload's record points back.
- **Until the API has authentication,** the tables have no columns for principals.
- **A launch never lacks its workflow for long.** Every minute, and when it starts, the server compares the launches that haven't ended with the open agent dispatchers. If one is missing or has failed, the server starts it again. Each step first looks for what an earlier try has stored.
- **Cleanup only touches the matching launch.** Late cleanup of an earlier launch leaves the next one alone.
- **After the workload has gone, the result stays,** with the output and the run's folders. Nobody needs the worker to read it.
- **For a restart of the worker or the server,** see [Restarts](../06-runtime-view.md#restarts) in the runtime view.

##### The binding

A launch is bound once its row has the workload and the start that belong to it. From then until the launch's end, the server counts that start's requests as the launch's.

- **Each binding has a number,** which the agent dispatcher writes into the launch's row before it creates the workload. The launch's ID and this number are the key of the creation. If a step repeats, or a new dispatcher takes over, the key finds the workload that's already there.
- **One transaction binds.** It writes the workload's ID and the ID of the start, unless somebody has stopped the launch meanwhile. In that case, the dispatcher stops the held workload. Nothing of it has run.
- **A stop is a mark in the launch's row,** as for [the start of a workload](../workloads/scheduling.md#the-states-of-a-start). It never goes away. Each step of the dispatcher checks it. If the dispatcher of a stopped launch is missing, the server still starts a new one. That one first looks for a start with the key of the launch's binding, also when the launch isn't bound. If there is one, it stops it and waits for its end. The launch's end comes after that. Otherwise, a workload could go on without its launch. If the launch is bound, whoever sets the mark also stops the start right after that. The dispatcher can't do it, because it's waiting for the start's end. If the server crashes between the two, its check of every minute finds the stopped launch and stops the start.

##### An account at its limit

A provider can report a limit at any time. That includes the moment between the check and the start. When the gateway learns of one, the agents layer goes through the launches that need this account and don't run yet:

| Launch | What happens |
| --- | --- |
| Not bound | It waits before the binding until the limit resets |
| Bound, and no worker has claimed its workload | It puts the workload on hold, which also takes back a reservation. After the reset, it releases the hold. The workload keeps its age |
| The hold fails with `already-started` | The launch goes on, because its workload already belongs to a worker. The provider refuses its requests, and the harness reports that |

If the agent's list has another account of the same provider that's free, the launch can use it instead, and its record has the account that it used. The first build has one LLM profile for each agent, so there the launch waits. The LLM profile of a workload is final. For that reason, the dispatcher stops the waiting workload first. Then it raises the binding number and starts a new workload with the other profile. That one gets the age of the launch, and with it the same place in the queue.

##### More work for an agent

This part is for [later](spec/later-launches.md), because the first build gives each agent one launch. The route for messages, `afakt agent send`, and `Send` in a workflow use the same function. It stores the message first. What comes next depends on the agent's launch:

| Launch of the agent | What the message does |
| --- | --- |
| None that's open | It becomes the prompt of a new launch |
| Open, over ACP | The session owner passes it on when it's the message's turn. If the launch ends before that, the message starts the next one. A message with a [choice of its own](spec/later-launches.md#choices-of-a-message), such as a model or an effort, fails with `409 agent-busy` |
| Open and `headless` | It fails with `409 agent-busy`, because a headless harness takes only one prompt (proposed) |

#### Who does what

| Agents layer (server) | Workloads layer (server and worker) |
| --- | --- |
| Checks the work key, the model account, and the agent profile | Checks that a registered worker could ever run the spec |
| Writes the spec | Applies it without knowing the reason |
| Stores the prompt and the files for [the run's folders](#the-runs-folders) | Passes both on as bytes |
| Reads the output with the harness's adapter | Stores the output as bytes |
| Decides the launch's outcome | Says how the workload ended |

An `afakt-worker` serves workloads, and doesn't know whether there's an agent in one. For everything that it needs from one, the agents layer uses the [operations that every launcher has](../workloads/launchers.md#operations). A local launch without a server has the same adapters in the `afakt` command, on top of the same local workloads as `afakt workload run --local`.

On `main`, `RunHarness` and `Runner.Launch` do both sides on the worker. Each part gets one owner:

| Part of `RunHarness` | Owner |
| --- | --- |
| Check of the launch | Agent dispatcher |
| Check that the launch is for this worker | None. The [claim](../workloads/scheduling.md#from-the-reservation-to-the-start) replaces it |
| Command of the harness, image, and LLM profile | The agents layer writes them into the spec. Both harnesses of `main` stay |
| Prompt | The agents layer stores it, and the worker's program passes it on as the input |
| Repository | The workload spec has its folder and commit. The worker gets the commit with the ID of the start, and the route `/v1/agent-launches/{launch}/repository` goes. Later, a workspace takes the place of these two fields |
| Boot, and removal with its check | The worker's program, after the claim of the workload runner |
| Time limit | Supervisor, as `active_deadline` |
| Output | The worker sends it to the server while the process runs, and the server stores it |
| Meaning of the output, and its limits in the result | Adapter of the harness, in the server. Each one keeps its rule from `main` for when a turn counts as complete |
| Outcome | Agent dispatcher, from the end of the workload and the output |

### Agents in a workflow

Workflows start agents too. One of them could have an issue built and reviewed, and then merge the change. For that workflow, an agent is one call:

```go
spec := AgentSpec{Harness: "claude", LLMProfile: "PROVIDER:NAME", Prompt: PromptRef(stored)}
result, err := ExecuteAgent(ctx, "build", spec)
```

The spec is the same as in the API, except that content comes as a reference. The call returns when the agent's first launch has ended. That can take hours, and the server can restart meanwhile. `ExecuteAgent` consists of two calls that a workflow can also use on their own:

```go
agent, err := CreateAgent(ctx, "build", spec)
result, err := agent.Wait(ctx)
again, err := agent.Send(ctx, "fix", PromptRef(findings))
```

- **`CreateAgent`** runs an activity that creates the agent and its launch, with the same function as the API. Then it starts the agent dispatcher as a child workflow, and returns the agent's ID.
- **`Wait`** returns the result of the launch that's open. The agent dispatcher stores that result before it returns, so nobody depends on an event.
- **`Send`** comes with [later launches](spec/later-launches.md). It gives the same agent more work, and waits for that launch. The agent keeps its files and its rights. A review never goes this way, because [the reviewer has to be another agent](identity.md#providers).

**Prompts don't go through a workflow,** as [no content does](../workloads/launchers.md#content-stays-out-of-workflows). Instead, use one of these:

- **An activity makes the prompt,** for example from an issue and its comments. It stores the text itself, and returns a reference with the size and the digest.
- **A template has a name,** and the workflow passes only its short values, such as the number of an issue. The agents layer fills it in when it creates the launch.

The result has the IDs of the agent and the launch, and the outcome with its reason. It refers to the patch or the archive of the files, and to the drafts. The calling workflow has an activity check a draft before it uses it.

**The same call never creates two agents.** The key of the creation comes from the calling workflow, the run of that workflow, and the name of the step. If Temporal repeats something after a restart, it finds the agent that's already there. A work key covers the other case, in which two callers want the same work.

| What happens | What the calling workflow gets or does |
| --- | --- |
| The agent fails, or runs out of time | A result with that outcome, and not an error. The code of the workflow says whether to try again with a new agent, or later with `Send` |
| afakt refuses to create the agent, perhaps because no worker could ever run it | `CreateAgent` returns an error with the reason, because there's no agent. `ExecuteAgent` turns that into a result with `refused` |
| afakt refuses the launch later | A result with `refused` and the reason. The agent stays |
| Somebody stops the agent | A result with `cancelled` |
| The worker stops reporting after the claim | The call keeps waiting, and the launch [shows as unreachable](spec/states.md#states). Only a person can [end it](../workloads/scheduling.md#commands-for-workers), and the result is then `lost`. No time limit of the calling workflow starts a second agent meanwhile |
| Somebody cancels the calling workflow | Its agent stops too. If its launch still waits, it leaves the list. If it runs, the worker stops the workload and cleans up. The calling workflow ends after that |
| The calling workflow ends in another way, such as with an error | The launch goes on, and its result stays with the agent |
| The server restarts | The workflows go on where they were. A `headless` agent doesn't notice. Over ACP, a restart [interrupts the turn](#a-lost-session-owner), and the call returns `failed` with the reason `session-owner-lost` |

#### A failed calling workflow

The agent goes on. Nothing of it runs inside the workflow that started it. Both dispatchers and the workload runner are workflows with histories of their own. By default, Temporal terminates the children of a workflow that ends. These calls set the parent close policy `ABANDON`, which leaves the children alone when their parent ends, whatever the reason was.

- **Only the connection ends.** Nobody waits for the result anymore. People can still read it, or stop the agent. In the first version, a new run of the workflow doesn't pick it up by itself.
- **A cancellation still arrives.** The policy only covers the end of a workflow. When somebody cancels one, its code passes that on to its agent and waits for the end. But if somebody terminates it, none of its code runs, and the launch goes on.
- **A crash isn't a failure.** After a restart of the server, the calling workflow goes on from its history. After a panic in its code, Temporal tries that step again until a fixed version runs. It fails only if its code returns an error, or if its time runs out.
- **A calling workflow with a long history** waits for its open launches before it starts over with an empty one (`ContinueAsNew`). Otherwise, it loses the connection to its child.

One long activity could also start the agent and wait for it. But the agent dispatcher already does that, and the activity would only be a second observer. If it timed out, the agent could still be running, and another try could start a second one.

### A repository

On `main`, a launch can already start in one commit of a repository on the server's computer. The worker gets it from the server, and the workload checks it out. [Workspace contents](../workspaces/contents.md) has the details.

In the plan, the agents layer first gets a workspace from the workspaces layer. It's made from one commit of the repository, or has no repository. Then it requests a workload with that workspace, and records the workspace's ID with the launch. Nothing in a workspace's record points back. Each launch has the time limit of its agent, unless the agent profile has a lower one (proposed).

These steps are the same for an agent that works on one task alone, and for one that a client controls through the Agent Client Protocol:

1. First, the agents layer creates a workload, or starts one of the same agent that has `exited`.
2. A worker gets a reservation for it and downloads what's missing. Then it claims the workload, and the virtual machine boots.
3. The workload writes `/input` and `/context` from the files that its start refers to (proposed).
4. It creates the main container with the command, the user, the variables, and the port list from its spec, and starts it.
5. When the program ends, the workload sends its output to the host, and is `exited`. The host also gets the workspace's archive of `/output`. With it comes the patch, or the archive of the files if there's no repository. The agents layer puts both into the launch's result.

#### The run's folders

An agent gets material in two folders and leaves drafts in a third. Their names and their number come from the operator's ruling, which is open again for this design. This design keeps all three. `/input` holds what the task works on, and `/context` only explains the task, so one folder for both would lose that difference. With fewer folders, nothing gets simpler, because the workload mounts all three with the same mechanism.

| | `/input` | `/context` | `/output` |
| --- | --- | --- | --- |
| Contents | What the task works on, such as an attachment, a data file, or a specification | Background for the task, such as the text of the issue, the data of the pull request, and earlier reviews | Drafts for the caller, such as `commit-msg.md`, `pr-body.md`, or `pr-review.json`, and each file that the agent's profile declares |
| Variable | `AFAKT_INPUT_DIR` | `AFAKT_CONTEXT_DIR` | `AFAKT_OUTPUT_DIR` |
| Who fills it | The agents layer, from the caller's request, before the main process starts | The agents layer, from the caller's request and the workspace's setup log | The agent |
| Who may write | Nobody in a container. The files belong to root, and the mount is read-only | The same | The run user |
| Who reads it, and when | The agent, during the launch | The agent, during the launch | The agents layer, from the archive that the workspace sends to the host when the main process has ended |
| Size | Up to 32 regular files and 8 MiB for each launch (proposed). A [larger request fails](../../../../../../requirements/server/run-files-limit.yaml) before the workload starts | The same limits as `/input` | The workload's limit for the copy at its end, and a lower one from the agent's profile (proposed) |
| After the launch | The next launch's files replace it | The same. Only `/context/setup.log` stays | It stays on the workspace's disk for the next launch of the same agent, and the launch's result keeps a copy |

**`/output` stays from one launch to the next of the same agent.** Another agent gets only `/workspace`, so its `/output` starts empty. A continuation revises its earlier drafts in place. If each launch started with an empty folder, a continuation would have to write each draft again, and would lose what a fixing turn left alone. A stale draft still can't pass as new. For each declared file, the agents layer [records its SHA-256](../../../../../../requirements/server/drafts-in-result.yaml) and whether this launch changed it, and `get` shows both. A missing draft fails the launch with `output-missing`, as for a [launch without a result](../../../../../../requirements/server/launch-without-result.yaml), and one that fails its schema with [`output-invalid`](../../../../../../requirements/server/invalid-draft.yaml).

**When a launch fails,** its result still gets `/output`. The archive comes when the main process ends, as [Exit](../workloads/lifecycle.md#exit) describes. If that archive is missing, as after a lost workload, the files are still on the workspace's disk. The agents layer adds them to the launch's result later, marked as incomplete. A virtual machine reads them from that disk, because the host never mounts a disk that a guest has written to ([C3](../../security/controls/separate-disks.md)). [An agent run's result is incomplete](../../faults/agent-result-incomplete.md) covers that case.

**A hostile run can't harm the host through these folders:**

- It can read `/input` and `/context`. Only material for the task goes there, and never a credential.
- It can't change them as the run user. Root in the guest can, but nothing on the host reads them back.
- It can write anything into `/output`, such as files larger than the disk, links, devices, or names with control characters. The supervisor counts the bytes and stops at the limit, and the host stores the archive unopened. A virtual machine without a network unpacks it, as for [image layers](../workloads/container-images.md#unpacking), without absolute paths, `..`, links, or devices (proposed). Commands show names and contents with control characters as visible text.
- It can change the drafts of an earlier launch in the folder, but not the copy in that launch's result.
- It can write a draft that looks right and isn't, such as a review verdict. A draft is the agent's claim. The workflow checks it against its schema, and never runs it.

**Each side has its part:**

| Part | Side |
| --- | --- |
| The mounts, `writeRunFiles`, ownership, and modes | Workloads. They know folders, and not what's in them |
| `/output` on the workspace's disk, its archive at the end of a workload, the patch, and the archive of the files without a repository | Workspaces |
| What goes into `/input` and `/context`, when to write them, the limits, the checks of declared drafts, the copy in the result, and what becomes of the patch or the archive of the files | Agents |

On `main`, every container gets `/result`, and none of the three. `internal/guest/runtime/container_linux.go` binds `/work/result` to `/result`, and `internal/guest/runtime/workload_linux.go` lets Landlock allow writes there. `internal/guest/pid1/init_linux.go` makes `/work/result` as root with mode `0750`, and gives only the workspace to the run user. The run user can't write to `/result`. The Landlock rules in `internal/guest/launch/landlock_linux.go` already name `/output`, `/input`, and `/context`.

### Codex and agy

Each harness has an adapter in the agents layer. The adapter knows the harness's command for each mode, the LLM providers that it accepts, and how to read its result. Every harness runs over ACP by default. `headless` stays supported, and a launch's `mode` says which one it uses.

- **afakt never alters a harness.** It runs the vendor's unaltered program, and only puts the token in place, outside the workload.
- **The outcome comes from the harness's events first,** and from its exit code second (proposed). A harness can exit with 0 after a failed turn.
- **An agent can use another harness in its next workload.** [Providers](identity.md#providers) has the rules.
- **Can a launch use another model than its own?** Harnesses do that for small tasks. Proposal: an API key costs money, so refuse models that aren't on a list for the harness. With a sign-in, only record it.

#### The image with the harnesses

The program that runs an agent is its harness. The image contains that program. afakt builds one image with Claude Code, Codex, and Antigravity (`agy`), on Ubuntu. A launch then needs nothing but the image, and a person doesn't have to add an agent on their own machine. [Container images](../workloads/container-images.md#images-with-agents) says how afakt publishes it.

- **A layer on top of the base image has the harnesses,** in folders under `/opt` (proposed). Tasks may [read and run](../workloads/container-hardening.md#files) what's there, and can't change it in the preset for agents.
- **The build takes each vendor's own file** and checks it against the vendor's hash.
- **The versions are in the repository.** Once a week, afakt takes new ones, and security fixes on the same day (proposed). Before that, each harness has to finish one turn on each CPU type.
- **The base is `buildpack-deps` for Ubuntu 26.04,** pinned by digest. It has certificates, curl, and Git. The image adds [`mise`](https://mise.jdx.dev/) and `af`. It doesn't have a repository's other tools: `mise` installs them from the lock of the commit that's checked out.
- **The run user is Ubuntu's own `ubuntu`,** with ID 1000 and the home folder `/home/ubuntu`.
- **The image says what's in it.** A label lists each harness with its version (proposed). The server reads it to decide whether an agent can use the image, and the record of each launch has the digests of the image and of each toolchain snapshot.
- **A new harness version needs a new image. Only new workloads get that image.** Resumed workspaces keep their previous image. That keeps the harness unchanged during a conversation.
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
- **A session has one program at a time.** The next one is a new launch, in a new boot of the same workload or in a new workload. It starts only after the old one's `exit`. It has the same workspace, and loads the session from the files that afakt saved.
- **A session stays with its harness.** After a switch of provider, the agent starts a new session from its files and its notes.
- **A position in a log isn't a position in the session.** The server's transcript counts for itself, and goes on across programs, workers, and workloads.
- **If a turn was running when the program ended,** the server marks it as interrupted.

The planned steps of a session:

1. `afakt agent start` creates an agent, whose first launch opens a session over the Agent Client Protocol (ACP). Bytes of the ACP adapter's standard input and output go to the session owner through the guest agent, the hop, `afakt-workload`, and the supervisor link.
2. The session owner is the one ACP client, and it appends each accepted update to the session's capped JetStream stream, fenced by its owner epoch and the stream's expected last sequence.
3. A client attaches over one WebSocket and replays from its cursor, then follows live. One client at a time has the writer lease, and every writer action includes the writer epoch.
4. `afakt agent send` stores a [message](#more-work-for-an-agent), and the session owner passes the stored ones on in order.

#### A lost session owner

The adapter runs in the workload, so it goes on when the server with the session owner stops. After its restart, that server takes over the lapsed lease with the next owner epoch. In hosted mode, another server can do it:

1. With the new epoch, the old owner can't write to the transcript or to the adapter's input anymore.
2. It marks the running turn as `interrupted`, and [never runs it again](../../../../../../requirements/server/interrupted-turn.yaml).
3. Then it stops the workload and waits for the end of the old program. The launch ends as `failed` with the reason `session-owner-lost` (proposed).
4. With the next message, a new launch starts and loads the conversation. If one was already waiting, that happens at once.

If nothing was running, only the program ends, and the launch ends as `succeeded`.

**In the first version, the old adapter ends with its owner.** It may wait for an answer that only the old owner knew, and no trial has shown yet that a turn can go on after that. The trials so far started a new adapter and loaded the conversation.

**A restart of the server interrupts each running ACP turn,** also during an upgrade. A launch in `headless` mode goes on, so a workflow with long turns can choose that mode.

[VM control API](../workloads/vm-control-api.md#programs-with-open-input) has the rules for a program with open input, which an ACP adapter is.

### Launches that follow each other

**Launches that follow each other** have two ways. Both keep the workspace. Each launch gets a new home folder from the image. The conversation comes back with [`carry_over`](spec/later-launches.md#home-folder):

| | A new workload each time | A new start of the same workload |
| --- | --- | --- |
| Also kept | Nothing | `/tmp`, scratch volumes, changes to the root filesystem, and Docker's images |
| Time to start | A machine from the warm pool, or a boot. A suspended workspace also has to be unpacked, which took 1.4 to 3.2 seconds for a typical one | A boot |
| Host | Any with the same CPU architecture | The one with the disks |
| Agent | Any that may use the workspace. Another agent gets only `/workspace` | The same one, with the same LLM profile, user, and security level |

**afakt starts the same workload again until the workspace becomes `suspended`,** and after that creates a new one (proposed). With the [auto-suspend delay](../workspaces/suspend-and-resume.md#auto-suspend-delay), that's for 5 minutes after a launch. Either way, no process of one launch still runs in the next, because the virtual machine is new. Another agent always gets a new workload, as [Agent identity](identity.md#one-principal-for-each-boot) says. A new provider means a new workload too, and so does [another user or security level](#the-agent-profile).

**Over ACP, a running agent can take more than one message.** Between two of them, its program waits, and the workload keeps its memory. After 5 minutes without a message, the server closes the program's input, and the program exits (proposed). It waits longer while somebody has a [preview](../workloads/network-ingress.md#states) or the editor of the workload open. The next message is a new launch, which loads the conversation from the files that afakt saved.

### The agent profile

An agent has one profile, fixed at its creation. It gives the defaults and the limits for the harness, the models, the security level, the variables, and the network rules of its launches:

- **It limits the containers.** No container can have a higher security level than the profile's `max`. A profile can also refuse images that aren't on its list (proposed).
- **It gives the list of LLM profiles** that the agent may use. The list then belongs to the agent's rights, as [Providers](identity.md#providers) says.

**A workload doesn't refer to a profile.** The agents layer turns the profile and the choices of the launch into the spec of the workload that it creates, with the user, the Landlock rules, the ports, the security level, and the image. The server's policy checks that spec as it checks anyone's. [Security presets](../workloads/security-presets.md) has the levels.

**The agent has the permission, and each launch makes the choice** (proposed):

- **Whoever starts a launch may pick its security level,** up to the profile's `max`. Without a choice, the launch gets the profile's `default`.
- **Root is a choice for one launch too,** and needs a `max` of `standard` or higher. Whoever starts the launch has to ask for it. Without that request, the launch runs as the run user, also after an earlier launch as root. No profile makes root the default.
- **The agent gets its `max` at its creation,** and later changes can only lower it.
- **Another security level or user means a new workload of the same agent,** with the same workspace. A workload's spec has both. A new start can change the command, but neither of these.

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
