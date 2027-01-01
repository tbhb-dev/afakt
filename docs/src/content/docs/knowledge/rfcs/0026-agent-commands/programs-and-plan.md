---
type: RFC Page
title: Programs, comparisons, and plan
description: The command split between everyday and administration programs, the cutover plan, what's essential, later, or dropped, tool comparisons, and draft requirements, faults, and alarms.
x-afakt-id: 01mb7fhgbcea5t82t955wc63my
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T02:05:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity:1.6.7
      model: gcp.gemini:gemini-4-neon
      effort: high
      at: "2027-01-01T02:05:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, cli, workloads]
sidebar: {label: Programs and plan, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Programs, comparisons, and plan

## Command split between `af` and `afakt`

`af` is the everyday program for people and agents inside or outside a workload. `afakt` is the program for administration. The server enforces authorization by caller identity, never by which binary sent the request.

| Program | Commands | Boundary rule |
| --- | --- | --- |
| **`af`** (everyday) | `agent` (`run`, `start`, `send`, `result`, `wait`, `logs`, `attach`, `list`, `view`, `stop`, `diff`, `output`, `watch`, `delete`, `channel`, `check-command`), `workload` (`create`, `run`, `exec`, `shell`, `attach`, `logs`, `list`, `view`, `wait`, `stop`, `delete`, `diff`, `fs`, `stats`, `top`, `port`, `preview`, `debug`), `llm profile list`, `kb`, `pr`, `version` | Everyday execution, inspection, fast stops for any run or workload, deleting ended runs or workloads, and reading LLM profile availability (name, harness, and state, never a secret's name or value) |
| **`afakt`** (administration) | `server`, `worker` (`list`, `join`, `leave`, `label`, `cordon`, `uncordon`, `remove`, `token`), `secret`, `llm` (`profile create/update/delete`, provider account login and rotation), `policy`, `limits`, `admin` (`passkey`, `authority`), `config`, `version`, plus forced cleanup (`afakt workload delete --force`, `afakt agent delete --force`) | Infrastructure, secrets, provider accounts, policy, global limits, and destructive recovery of running workloads or workloads left on a silent worker |

**Unclear cases settled:**

- **Stopping any run or workload** is on `af` because a person needs a fast stop without switching binaries.
- **Deleting an ended run or workload** is on `af`. **Force-deleting one that still runs or sits on an unreachable worker** is on `afakt`, because that frees worker capacity while the virtual machine may still run.
- **Listing LLM profiles** (`af llm profile list`) is on `af` so callers can discover valid `--llm-profile` names, harnesses, and limit states. It never exposes secret names or values. Creating, editing, or rotating profiles stays on `afakt`.
- **Approvals** stay in the web UI until the server can verify a person cryptographically from the command line ([RFC 0022](../0022-passkeys-and-oauth/index.md)), after which they join `af`.

### The move to `af`

1. **Timing:** the open pull request adding `agent run` and its follow-up options merges first under `afakt-next agent`. The move comes next, on the critical path, as one change of its own. It moves `agent` and `workload` to `af` (and `af-next`) and deletes the old `afakt` command paths without keeping aliases or backwards-compatibility wrappers ([changes standard](../../../../../rules/engineering/changes.yaml)). The parts that this RFC adds come after it, so the work on the new commands starts on `af`.
2. **The move doesn't need a sign-in:** `af` reaches the server over the server's own socket, as `afakt` does today. Inside a workload, `af` uses the workload's own identity or refuses, and never a person's sign-in. It refuses until [RFC 0023 step 4](../0023-spiffe-identities/changes-and-plan.md#steps) gives a workload access to the API. `af`'s sign-in with automatic agent attribution comes from the separate RFC on callers outside a workload. It's on the critical path too, and the move doesn't wait for it.
3. **Server routes stay:** removing old server routes isn't part of the move. A route goes away with the change that brings its replacement.
4. **Code packages moving:** `internal/modules/agents/af/` (replacing `afakt/`), `internal/modules/workloads/af/` (replacing `afakt/` for everyday verbs while `workloads/afakt/` keeps `worker` and forced delete), `internal/modules/models/af/` (read-only `llm profile list`), `cmd/af-next/modules.go` and `cmd/afakt-next/modules.go`, the vocabulary lists in `internal/cmdutil/cmdutiltest/tree.go`, and end-to-end tests under `test/e2e/af/` and `test/e2e/afakt/`.
5. **Pages and scripts to update in the move:**
   - Manual pages under `docs/src/content/docs/manual/reference/commands/afakt/` (`afakt-workload-*.1.md`, `afakt-next-agent-*.1.md`, `afakt-next-workload-run.1.md`) move to `commands/af/`.
   - Architecture pages under `docs/src/content/docs/knowledge/engineering/architecture/workloads/` and `agents/`, plus fault pages such as `run-client-disconnects.md`.
   - Requirement records under `docs/src/requirements/command-line-tool/workload-commands/` and `agent-commands/`.
   - Wrapper scripts that invoke `afakt agent run` or `afakt workload`.
6. **Updated alongside this RFC:** [RFC 0018's module layout](../0018-module-layout/modules.md) and [wiring table](../0018-module-layout/wiring.md), and the `af` row on [the workload model page](../../engineering/architecture/workloads/model.md).

## Essential, later, and dropped

Comparing this RFC part by part against earlier planned `agent` commands ([agent execution](../../engineering/architecture/agents/execution.md), [tasks and conversations](../../engineering/architecture/agents/tasks-and-conversations.md), and earlier session drafts). Here, Agent Client Protocol (ACP) and Model Context Protocol (MCP) refer to the steering and channel protocols:

| Part | Status | Step or reason |
| --- | --- | --- |
| `run` (foreground stream + `-d`), `result`, `wait`, `logs`, `attach`, `list`, `view`, `stop`, `send`, `start`, `diff`, `output`, `watch`, `delete` | **Essential (v1)** | Phases 2 to 3. Smallest set to run builds and retire bespoke watchers |
| Monotonic database event history, `410 cursor-expired`, transactional wake-up subscriptions, Claude MCP channel, `codex queue`, `agy` blocking `wait` | **Essential (v1)** | Phase 2 Track B and Phase 3 Track E |
| Multi-workload workers, `--cpus`/`--memory`, >2 h timeout, account failover, ACP steering across all 3 harnesses | **Essential (v1)** | Phase 2 Track A (`--cpus`/`--memory`, >2 h timeout), Phase 2 Track C (multi-workload workers), and Phase 3 Track F (account failover, ACP steering) |
| Queue manipulation (`move`, `hold`, `release`) | **Later** | Post-v1. `--priority` at launch and `stop` cover v1 |
| `--after LAUNCH_ID` launch chaining | **Later** | Post-v1. Workflows model DAGs, and standalone callers can chain with `af agent wait` |
| Automatic cross-harness crash continuation (`continuationPolicy`) | **Later** | Post-v1. Coordinating sessions decide whether to relaunch in v1 |
| Native external wake-up push for `agy` | **Later** | Blocked until `agy` exposes an external queue or channel push interface |
| Quiet-mode notification batching and focus controls | **Later** | Post-v1. Coalesced rate-limited wake-ups cover v1 |
| Launches continuing across a worker restart | **Later** | Separate worker-restart work. v1 reports `unreachable` accurately without duplicate launches |
| In-workload `af` API calls and tree limits | **Later** | Requires RFC 0023 step 4 (`afaktAPI`) |
| Command-line passkey approvals | **Later** | Requires RFC 0022 human proof on the command line |
| `afakt agent exec` | **Dropped** | Replaced by `af agent run` (foreground by default, `-d` to detach), with no alias |
| `afakt agent get` | **Dropped** | Replaced by `af agent view` to match `af workload view`, with no alias |
| `afakt agent kill` | **Dropped** | Replaced by `af agent stop` (and `afakt agent delete --force` for unreachable workers), with no alias |
| `--local` and `--worker NAME` flags | **Dropped** | Every command goes through the server (RFC 0003) and placement uses `--worker-selector` |
| `/result` folder inside guest | **Dropped** | Replaced by `/mnt/workload/output` per [input and output](../../engineering/architecture/workloads/input-output.md) |
| `POST /api/v1/agent-launch-requests` | **Dropped** | Replaced by `POST /api/v1/agent-tasks` and `/agent-conversations`. The route goes away with the change that brings its replacement, not with the move to `af` |

## Comparison with other tools

Each claim below comes from installed `--help` output or official documentation, with Server-Sent Events (SSE) for server push:

| Tool | Checked via | Relevant commands and behavior | How `af agent` aligns or differs |
| --- | --- | --- | --- |
| **Docker** | `docker run/attach/logs/wait/events --help` | `run` streams foreground by default (`-d` detaches, `--detach-keys` overrides `ctrl-p,ctrl-q`). `attach` has `--sig-proxy` (true by default). `logs -f` follows. `wait` blocks on one or more IDs and prints exit codes. `events` streams by `--filter`, `--since`, `--until` | `af agent` adopts Docker's verbs (`run -d`, `attach`, `logs -f`, `wait`), never proxies Ctrl+C to stop an agent, and replays stored output from offset 0 on `attach`. For events, it uses an opaque database cursor instead of wall-clock `--since` |
| **kubectl** | Official `kubernetes.io` command-line reference | `logs -f` follows container output. `attach -it` connects streams. `wait --for=... --timeout=...` blocks for a condition. `get --watch` streams object updates continuously | `af agent` adopts `wait` with `--timeout` and label filters, and separates one-shot `list` from cursor-based `watch` so dropped watches recover cleanly via `410 cursor-expired` |
| **`gh run`** | `gh run --help`, `watch --help`, `view --help` | `list`, `view`, `watch --exit-status`, `cancel`, `download`. `watch` polls every 3 s and returns non-zero with `--exit-status` | `af agent` shares `list`, `view`, and `watch`, uses server push (SSE) instead of 3-second polling, and always returns exit `0` or `1` from `result` and `wait` by outcome |
| **Claude Code** | `claude --help` (`2.1.346`) and `attach`/`logs`/`stop`/`agents` `--help` | `--bg` starts a background session and prints an ID. `agents` lists them. `attach` opens a session (`ctrl+z` drops back while the session keeps running). `logs` prints recent output. `stop` stops while keeping the conversation | `af agent` mirrors background-friendly detach (leaving the session alive) and adds server-side isolation, multi-host placement, rescued patches, and cross-harness uniformity |
| **Codex** | `codex --help`, `codex queue --help` (`0.180.0` on the operator's computer, `0.171.0` on a Linux agent computer) | `exec` runs non-interactively. `queue --thread ID --message TEXT --resume` queues a follow-up message for an existing thread on the local daemon or `--remote` server | `af agent send` generalizes steering across all three harnesses over ACP, and the local wake-up bridge calls `codex queue` to wake Codex coordinator sessions |
| **Antigravity (`agy`)** | `agy --help`, `agy acp --help`, `agy server --help` (`1.6.7`) | `-p` runs print mode (`stream-json`). `acp` starts an ACP stdio server. `server` keeps local conversations alive. `conversations list/clean/compact` manages saved chats. `agy` lacks an external queue or push command | `af agent` drives `agy` over `agy acp` for steering and uses one blocking `af agent wait --session` per `agy` coordinator until `agy` adds external wake-up push |

## Draft requirements, faults, and alarms

This section drafts the requirements, faults, and alarms in prose. YAML records come with the pull requests that build each step.

### Draft requirements

- **Foreground detach on disconnect:** when a caller disconnects or sends an interrupt or detach sequence during `af agent run`, `attach`, `logs -f`, or `wait`, the agent command exits with status `2` (or `1` after 30 s of unreachable network). It prints the launch ID and the follow-up command while the agent continues running.
- **Idempotent launch submission:** when `af agent run` retries a timed-out or broken submission, it reuses the same `Idempotency-Key` so the server creates at most one launch. If acceptance remains unknown, `af` warns without starting a second launch.
- **Monotonic filtered event history:** when a launch changes state or requests input, the server records one metadata-only history row using a one-row counter updated last in the committing transaction. When a cursor is older than retention or from before a database restore, the server returns `410 cursor-expired` instead of restarting without notice.
- **Transactional wake-up subscription:** when a caller with session attributes starts an agent without `--no-subscribe`, the server creates or updates the session's event subscription in the same transaction as the launch. Creating a new subscription initializes `acked_cursor` right before the launch's `queued` row. Updating an existing subscription for a later launch never moves `acked_cursor`. The server advances `acked_cursor` only when the session explicitly acknowledges reading the events.
- **Untrusted text excluded from events:** the server and wake-up bridge omit all agent output, answers, and stderr from event rows and wake-up notices, and label every wake-up as an afakt system event.
- **Rescued workspace changes:** when an agent launch ends with `Succeeded`, `Failed`, `TimedOut`, or `Cancelled`, the worker exports the workspace patch (or non-repository archive) and `/mnt/workload/output` before removing the workload so `af agent diff` and `af agent output` can recover them.
- **In-workload tree isolation and caps:** when a caller with kind `workload` starts or inspects agents, the server intersects child rights with the parent's stored rights and writes `parent` from caller identity. It also returns `404` for non-descendants and enforces whole-tree depth and count caps. Human-only routes answer `403 human-required`.
- **Clean program split:** `af` exposes everyday `agent`, `workload`, and read-only `llm profile list` commands without secret names or values. `afakt` keeps administration and forced deletion, with zero aliases between the two.

### Draft faults

| Fault | Leads to | Handled by | Response | Severity | Probability | Criticality |
| --- | --- | --- | --- | --- | --- | --- |
| Caller disconnects or sends detach signal during `af agent run` | View lost | Agent commands | Detach cleanly and print launch ID and reattach command. The agent keeps running | 1 | 3 | 3 |
| Event cursor is older than retention or database restores | Watch gap | Event history API | Return `410 cursor-expired`. The client reloads state via filtered `af agent list --json` using its pre-read cursor | 2 | 2 | 4 |
| Wake-up bridge knocks a closed or crashed session again | Noise and wasted cycles | Wake-up bridge | Rate-limit to 1 knock per 10 s and coalesce unread events, pausing after 20 unacknowledged knocks | 1 | 2 | 2 |
| Runaway agent inside a workload starts child loops | Host and quota exhaustion | Server policy | Refuse with `429 tree-limit-exceeded` at depth 3, 8 running, or 32 total children. The operator stops the tree with `af agent stop --tree` | 3 | 2 | 6 |
| Worker stops reporting after claiming a launch | Stalled run | Server | Mark `reason: WorkerUnreachable` after 1 minute, keep the reservation, and never auto-start a duplicate | 2 | 2 | 4 |
| Launch output exceeds workload output cap | Truncated log | Server and command-line tool | Keep output up to cap, emit explicit `truncated` marker in `logs` stream, and warn on `stderr` | 2 | 2 | 4 |
| `codex queue` fails because Codex daemon isn't running | Missed wake-up | Wake-up bridge | Leave `acked_cursor` unchanged, log warning, and retry on backoff until daemon returns or caller runs `af agent watch` | 2 | 2 | 4 |

### Draft alarms

| Alarm | `level` | `faults` | `after` | `agent-time` | `agent-tries` | `actions` | `ends-when` | `procedure` |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Unacknowledged wake-ups paused for a session | `today` | Wake-up bridge hit 20 unacknowledged knocks | `15m` | `2h` | 1 | Inspect session health and run `af agent list --session` | Session acknowledges cursor or subscription closes | `agent-wakeup-paused` |
| Agent tree hits child limit again | `today` | Runaway child-tree creation | `1m` | `15m` | 1 | Inspect root agent with `af agent view` and run `af agent stop --tree` if stuck | No `tree-limit-exceeded` refusals for 15 minutes | `agent-tree-limit` |
| Launch output store near capacity | `today` | Launch output goes over the budget of the store | `10m` | `1h` | 2 | Delete old ended tasks with `af agent delete` or raise store cap | Free capacity returns above 20% | `agent-output-store-full` |
