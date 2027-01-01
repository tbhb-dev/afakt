---
type: RFC
title: Essential agent commands
description: Proposes the essential commands of the everyday agent group so people at a terminal and agent sessions can start, follow, detach, steer, stop, and collect runs.
x-afakt-id: 01mb7fhdw9es6twqyy2grsk1hv
x-afakt-label: RFC-0026
x-afakt-rfc-status: draft
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T02:05:00Z"
  x-afakt-contributors:
    - role: generated
      harness: antigravity:1.6.7
      model: gcp.gemini:gemini-4-neon
      effort: high
      at: "2027-01-01T02:05:00Z"
tags: [agents, cli, events, workloads]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Essential agent commands

## Summary

A person opens a terminal on a Mac and starts a coding agent. They watch its progress, then leave it running and come back later. Beside them, an agent session in Claude Code, Codex, or Antigravity (`agy`) starts concurrent build and review runs on the same machine and learns when each one ends or needs help.

Today, afakt can queue a headless run and print its stored result after it finishes. That isn't enough to run real builds or to retire bespoke watcher scripts. This RFC proposes the essential commands of `af agent`, live output streaming, detach semantics, a monotonic event history with cursor filtering, automatic session wake-ups, and the command split between `af` and `afakt`.

![On the operator's computer, a person at a terminal and an outside agent session both call the everyday command. It sends launch, watch, and stop requests to the REST and stream API of afakt-server over HTTPS or the Unix socket, and reads live output and events back over Server-Sent Events or WebSocket. The server writes tasks, launches, and events to its database, and stores prompts, output, and patches in its content store. Each worker on a worker computer exchanges reservations, stops, reports, output, and patches with the server over HTTPS, and drives each agent workload over its control socket.](./overview.d2)

## Problem

Running agents at scale through an earlier launcher exposed gaps that afakt must close before builds move onto it. Each count below comes from operational records of that earlier launcher:

- **Opaque endings and lost work.** In one log of 17,870 ended runs (counted by distinct run), 15,701 exited 0 and 2,169 (12%) didn't. Among the non-zero endings, 647 exited 1 and 459 exited 10, while 429 exited 6, 352 exited 9, and 36 hit their time limit. Timeouts and failures left commits that nobody had pushed and truncated transcripts on the host.
- **Unknown start state.** In that same log, 1,166 launches stayed watched as possibly started, 1,149 of them because the launch call timed out before returning an answer.
- **Watcher sprawl.** Across the earlier setup, 57 operational watcher programs grew around the launcher: 12 waited for agent runs, 13 waited for pull requests, checks, and releases, and 32 handled quota, hosts, or one-off trials. Without push delivery, a coordinating session either keeps one background task open per run or stops and misses ended runs.
- **Account exhaustion and single-harness steering.** In local runs, 41 of 63 that exited 1 hit a provider's usage-limit refusal. Mid-flight steering worked only for Codex runs, so callers couldn't steer Claude Code or `agy` runs.
- **Today's code on `main`.** The new command tree (`afakt-next agent`) has only `result`. An open pull request adds `agent run` and its follow-up options (`--wait`, `-f`, `--repo`, `--ref`, `--model`, `--effort`, and `--timeout`), which merge under `afakt-next agent` first. Workloads in `internal/modules/agents/internal/app/launch_run.go` still fix every launch at 4 CPUs and 6 GiB of memory, with a 2-hour cap and one workload per worker.

## Frame and line against workflows

This RFC frames afakt as an execution environment for agents by itself, as if no factory workflows existed. Anything a person or a coordinating session needs to start, watch, steer, stop, and collect outputs from concurrent agent runs belongs here.

| Stays in afakt execution | Stays in factory workflows |
| --- | --- |
| Starting, streaming, detaching, listing, viewing, waiting on, steering, and stopping runs | Work items, pull requests, review rounds, verdicts, and merge queues |
| Filtered event history by cursor and session wake-up delivery | Prior-work and knowledge-base gates |
| Collecting commits, patches, `/mnt/workload/output` files, and full transcripts | Continuous integration diagnosis loops and auto-merge policy |
| Resource scheduling, multi-workload workers, and provider account limit failover | Cross-provider maker-versus-reviewer independence rules |

Workflows build nothing a second time. They call the same server use cases and API that `af agent` calls ([agents in a workflow](../../engineering/architecture/agents/execution.md#agents-in-a-workflow)). Those shared operations cover agent creation (`AgentTask` and `AgentConversation`), waits, steering messages, cancellations, patch and output reads, and cursor-based event reads.

Other RFCs already specify adjacent layers, and this proposal builds on them without redesigning them:

- **[RFC 0018](../0018-module-layout/index.md)** defines the Go module folders (`internal/modules/agents`, `internal/modules/workloads`, `internal/httpapi/agents`, `internal/platform/events`).
- **[RFC 0019](../0019-workload-trust-boundary/index.md)** defines the workload proxy sandbox, credential brokering, and commit signing.
- **[RFC 0003](../0003-workload-commands/index.md)** defines workload-level `run`, `exec`, `shell`, and `attach`, including the WebSocket protocol, detach keys, and 30-second reconnect. Only the program name changes to `af`.
- **[RFC 0016](../0016-conversations-screen/index.md)** defines the conversations screen and server-side conversation inbox.
- **[RFC 0022](../0022-passkeys-and-oauth/index.md)** defines human passkey sign-in, OAuth tokens, and passkey approvals.
- **[RFC 0023](../0023-spiffe-identities/index.md)** defines worker certificates and workload tokens (`afaktAPI` and `api` audience in step 4).
- **The separate RFC on callers outside a workload** defines how an agent running outside a workload authenticates on the operator's computer. This RFC needs only two facts from it: who started a run (the operator with claimed harness, model, and session attributes, or a workload with its bound launch), and which session receives its end events.

## Rulings taken as given

- **`af` is the everyday program** for both the operator and agents, with `agent`, `workload`, and everyday commands. **`afakt` is for administration.** There's no duplicate command tree on `afakt`, and no alias when the move happens ([changes standard](../../../../../rules/engineering/changes.yaml)).
- **The server authorizes by caller identity, never by program name.** A command behaves the same whoever invokes it. Only output format changes per [agent command-line rules](../../../../../rules/design/ux-cli-agent.yaml).
- **Callers create an agent, and the agent has launches.** A stop acts on the agent, ending its active launch and stopping further launches until started again.
- **`result`, `start`, and `send` keep their names.** Exit status for outcome-reporting commands is `0` for `Succeeded` and `1` for any other outcome.
- **Harnesses remain unaltered.** Steering and wake-ups use the Agent Client Protocol (ACP), Model Context Protocol (MCP) channels, and each vendor's unmodified command-line tool.

## First version in one short list

The first version (`v1`) carries a whole build run from start to collected commits and diagnostics without bespoke watchers.

1. **Foreground streaming, `--detach`, and signal-to-detach.** `af agent run` streams live sanitized output by default. Passing `-d` returns only the launch ID, and Ctrl+C or detach keys leave the agent running.
2. **Idempotent launch creation, `list`, `view`, and `stop`.** Client-generated `Idempotency-Key` headers prevent unknown starts. `list`, `view`, and `stop` query and control launches in one server call.
3. **Rescued patches, `/mnt/workload/output`, and full transcripts.** Workers export committed and uncommitted workspace patches and `/mnt/workload/output` files before stopping a workload, including on `TimedOut` and `Failed`, exposed through `af agent diff`, `output`, and `logs`.
4. **Filtered event history with cursor and `watch` / `wait`.** A monotonic database history table serves cursor-based filtered reads (`410 cursor-expired` on expiry), backing `af agent watch` and multi-run `af agent wait`.
5. **Automatic session wake-ups.** Launch creation registers a durable event subscription in the same transaction. An ack-gated wake-up bridge knocks Claude Code over an MCP channel, Codex over `codex queue`, and `agy` via one blocking `af agent wait`.
6. **Build-capable workloads and admission checks.** Launches gain configurable `--cpus`, `--memory`, time limits above 2 hours, more than one workload per worker, repository checkout, synchronous admission checks, and provider account limit wait and failover.
7. **Harness-agnostic steering over ACP.** `af agent send` steers active Claude Code, Codex, and `agy` launches over ACP, recording the sender.
8. **Move to `af`.** After the open `agent run` pull request and its follow-up options merge, one change of its own moves `agent` and `workload` onto `af` and deletes the old `afakt` command paths. It's on the critical path and comes before the parts that this RFC adds, so the work on the new commands starts on `af`. It doesn't need a sign-in, and it doesn't remove server routes ([the move](programs-and-plan.md#the-move-to-af)).

### Build order and parallelism

```text
Phase 0 (current critical path)
  - Merge open agent run pull request and follow-up options (-f, --repo, --ref, --model, --effort, --timeout)

Phase 1 (critical path, one change of its own)
  - Move agent and workload onto af and delete the old afakt command paths (no sign-in, no route removal)

Phase 2 (parallel server foundation)
  Track A: DB-backed task/launch CRUD, Idempotency-Key, list/view/stop, admission checks, --cpus/--memory/>2h timeout
  Track B: Monotonic event history table (one-row counter), cursor API, 410 cursor-expired
  Track C: Multi-workload workers, workspace patch/archive export on failure and timeout, full output store

Phase 3 (parallel CLI, streaming, wake-ups, and steering)
  Track D (needs A, C): Live per-run output stream, af agent run streaming/detach, diff/output/logs/attach
  Track E (needs B): af agent watch/wait, transactional subscriptions, ack-gated wake-up bridge
  Track F (needs A): LLM profile pool failover, ACP steering (af agent send) across all three harnesses

After Phase 3
  - Run full build verification
```

Tracks A, B, and C change separate modules under [RFC 0018](../0018-module-layout/modules.md). They run in parallel once the move in Phase 1 merges. Tracks D, E, and F run in parallel as soon as their Phase 2 dependencies merge. `af`'s sign-in with automatic agent attribution, from the separate RFC on callers outside a workload, is on the critical path too. The move doesn't wait for it.

### Later list

Post-v1 work waits after the first build: queue reordering (`move`, `hold`, `release`), `--after LAUNCH_ID` chaining, automatic cross-harness crash continuation, native external push for `agy` (blocked until `agy` exposes a push hook), quiet-mode notification batching, runs continuing across a worker restart, per-launch egress allowlists, token burn budgets, in-workload `af` API access (waits for RFC 0023 step 4), and command-line passkey approvals (waits for RFC 0022).

## Open questions for the operator

The design uses each recommendation below as proposed so every page gives concrete commands. Changing any answer updates the marked sections before code work starts.

| Question | Recommendation | What a different answer changes |
| --- | --- | --- |
| Does losing the client stop an agent? | **No.** Detach and leave the agent running, unlike `af workload run` in RFC 0003 | Stopping on disconnect would end long builds when a laptop sleeps or a terminal closes, forcing callers to pass `-d` everywhere |
| Does the end of a parent leave its children running? | **Yes.** Children keep running unless stopped explicitly or via `af agent stop --tree` | Cascading termination would break detached runs started by short-lived coordinating sessions |
| What are the first values of the tree limits for in-workload callers? | **Max depth 3, max 8 running children, max 32 total children per root tree** | Tighter limits constrain fan-out reviews. Looser limits widen the cost of a runaway loop |
| Which verb inspects one launch: `view` or `get`? | **`view`**, matching `af workload view` | Choosing `get` keeps an older agent draft verb and diverges from `workload` |
| On timeout with uncommitted edits, commit without notice or export raw diff? | **Export committed checkpoints and uncommitted edits together as a patch without mutating Git history** | Auto-committing alters the agent's commit history and breaks attribution |
| Which program runs the local wake-up bridge? | **`af` itself** (`af agent channel` or a local bridge), reading afakt's own cursor API | Pushing into an external mail script makes afakt depend on private factory tooling |
| How does a launch on a silent worker behave? | **Show `unreachable` with duration and keep the reservation until the worker returns or a caller forces termination** | Auto-marking `lost` risks starting duplicate concurrent runs on the same repository or account |

## Pages

| Page | Covers |
| --- | --- |
| [Commands](commands.md) | Every `af agent` command with examples, stdout, stderr, JSON schemas, options, exit statuses, and ACP behavior |
| [Detach and output](lifecycle-and-output.md) | Foreground versus detach, the complete signal and disconnect table (including Windows), live output routes, sanitization, and caller context cost |
| [Events and delivery](events-and-delivery.md) | Monotonic database event history, cursor expiry and recovery, departure from NATS, transactional subscriptions, and per-harness wake-ups |
| [Runtime and rights](runtime-and-rights.md) | Build-ready workers, verified harness caller detection, in-workload tree rights, workload commands for agents, and threat model citation |
| [Programs and plan](programs-and-plan.md) | The `af` versus `afakt` split, the cutover plan, essential versus later versus dropped items, comparison with other tools, and draft requirements, faults, and alarms |
