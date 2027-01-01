---
type: RFC Page
title: Harnesses, usage, and tests
description: One comparison table for Claude Code, Codex, and agy over the Agent Client Protocol with trial evidence, how usage and results work, and the conformance and hostile-input test suites.
x-afakt-id: 01mb82fgq6ez1vwgttgawrvyp6
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T07:35:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, sessions, testing]
sidebar: {label: "Harnesses, usage, and tests", order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Harnesses, usage, and tests

## Differences between the three harnesses

The table compares Claude Code, Codex, and Antigravity (`agy`) over the Agent Client Protocol (ACP) and records what trials proved versus what remains open. All earlier virtual machine trials ran on macOS (`vz`), Linux (Firecracker), and Windows (Hyper-V). No ACP trial has yet run on Linux Cloud Hypervisor or over the guest's current HTTP/2 control API.

| Dimension | Claude Code | Codex | `agy` |
| --- | --- | --- | --- |
| **ACP program** | `claude-agent-acp` (external adapter, `CLAUDE_CODE_EXECUTABLE`) | `codex-acp` (external adapter, `CODEX_PATH`) | `agy acp --stdio --dangerously-skip-permissions --sandbox=false` (built in) |
| **Versions: `main` image vs tried** | Image pins `claude` `2.1.352` without an adapter yet. Tried `claude-agent-acp` `0.118.1` | Image pins `codex` `0.180.0` (full `musl` package) without an adapter yet. Tried `codex-acp` `2.16.1` (with `codex-code-mode-host`) | Image pins `agy` `1.6.4`. Tried `agy acp` `1.6.0` |
| **Extra image / sandbox needs** | Root-owned `/opt/claude-acp` layer and existing `.claude.json` onboarding file | Root-owned `/opt/codex-acp` layer and full Codex package including `codex-code-mode-host` beside `codex` | Existing placeholder OAuth token and onboarding files. Under strict Landlock, loopback port bind failed in earlier trials and needs verification against `common` port `0` and `60000` to `61023` |
| **Unattended mode** | `session/set_mode` -> `bypassPermissions` | `session/set_mode` -> full-access mode | Open: offers `default`, `accept-edits`, `auto`, and `plan`. Trials haven't settled an unattended mode yet |
| **Config options (`model` / `effort`)** | `model`, `effort` | `model`, `reasoning_effort` | `model`, `thought_level` (`effort` stays refused on `agy` ACP until a trial maps the values) |
| **Prompt size cap** | 256 KiB | 256 KiB | 184 KiB (longer prompts truncated without error in headless trial) |
| **Model Context Protocol (MCP) server delivery** | `mcpServers` + `strictMcpConfig` in `session/new` | `~/.codex/config.toml` with `tool_timeout_sec = 960` (and `/etc/codex/requirements.toml` allowlist once proven) | `~/.gemini/config/mcp_config.json` with `timeoutSeconds: 960` (no switch blocks repo MCP servers) |
| **Restrictions over ACP** | Refused until workload trials prove them | Refused until workload trials prove them | Refused (no known hooks/deny switches) |
| **Permission prompts in unattended VMs** | None seen under `bypassPermissions` | None seen under full-access mode | Asked twice per task in VMs (none in two host runs). Rejecting a write ended the run on an older version |
| **Output quirks** | Reasoning usage count in ACP is always `0` | Can end a turn with `end_turn` and no effect (prompt-induced in trial). Emits provider retry notices as message text chunks | An interrupted turn doesn't report ACP usage |
| **Multi-turn in one adapter** | Tried (two turns, real sign-in, VM) | Tried (two turns, real sign-in, VM) | Tried (two turns, real sign-in, VM) |
| **Cancel mid-stream (`cancelled`)** | Tried (real sign-in, VM) | Tried (real sign-in, VM) | Tried (real sign-in, VM) |
| **Prompt after cancel in same adapter** | Untried (only seen after owner replacement), running in current trial | Untried (only seen after owner replacement), running in current trial | Untried, running in current trial |
| **`session/load` recall (same VM)** | Tried (once, recalled) | Tried (once, recalled) | Tried (once, recalled) |
| **`session/load` recall (fresh VM, restored disks)** | Tried (recalled) | Untried | Untried |
| **Owner takeover** | Tried (VM, file lock) | Tried (VM, file lock) | Untried |
| **Message queue + `--interrupt`** | Untried, running in current trial | Untried, running in current trial | Untried, running in current trial |

**Codex status text versus model text.** Because Codex emits provider retry notices as ordinary `agent_message_chunk` text before its model reply, the transcript keeps the raw checked chunk unchanged, and both the result extractor and any time-to-first-text metric must distinguish provider retry notices from model output where possible (and avoid treating a retry notice alone as a valid task answer).

**Cancel and provider billing.** All three harnesses returned `cancelled` to `session/cancel` in trials, but none of those trials proved whether the upstream provider stops generating or billing tokens right away. Because `afakt-server` runs the LLM gateway, afakt can measure post-cancel upstream bytes in the conformance suite and optionally end active upstream HTTP responses once `session/cancel` settles.

## Usage and results

### Usage accounting

ACP returns token usage with each `session/prompt` result, and trials on `vz` showed four systematic gaps across the three harnesses:

- ACP input token counts leave out cached tokens for all three harnesses.
- Claude Code's ACP reasoning token count is always `0`.
- ACP counters reset after `session/load`.
- An interrupted `agy` turn returns no ACP usage at all.

**Proposed rule: the LLM gateway is authoritative.** The server's LLM gateway already observes every model HTTP request and response across launches, restarts, and `session/load` boundaries. For ACP launches, the server binds each model request to both the `launch_id` and the active `turn_id` on the session owner.

- Spend caps, rate-limit tracking, inclusive input and output totals, cache and reasoning splits, and per-model breakdowns come from the LLM gateway.
- The server stores ACP per-prompt usage on the turn record as secondary diagnostic metadata only. If gateway accounting is incomplete for a turn, `result` marks incomplete coverage and labels any ACP count explicitly as harness-reported.

### Results of a task and a conversation

| Field | Task (`status.result`) | Conversation (per `Answered` message) |
| --- | --- | --- |
| `answer` | Final assistant message text of the **last completed turn**, up to 256 KiB. Blank answer on exit `0` fails the launch with `AnswerMissing` | Assistant message text of that turn |
| `turns` and message counts | Total completed turns, plus count of messages without an answer (`Interrupted`, `DeliveryUnknown`, `Refused`) | Sequence and state on each message |
| `exitCode`, `stderr` | Adapter exit code and up to 16 KiB of container standard error | Recorded on the launch |
| `ranWith` | Harness, image digest, adapter version, LLM profile, confirmed model, confirmed effort, settings digests | Recorded on the launch |
| `patch` or `workspaceFiles` | Collected once after the adapter exits at the end of the task | Collected on idle suspension or instance end |
| `output` (`/mnt/workload/output`) | Collected once after the adapter exits | Collected after every turn (with `results.json` and `failure` cleared before each new turn) |

## Tests

No harness offers ACP `send` in a release until it passes both suites below against the pinned versions of `images/workload-agents/` in a real workload.

### 1. Per-harness ACP conformance suite

Runs on Linux (Cloud Hypervisor), macOS (`vz`), and Windows (Hyper-V). A fast CI tier uses a fake model provider for deterministic timing and error injection. A pre-release tier runs against real provider sign-ins whenever harness or adapter versions update.

| Test case | Verifies |
| --- | --- |
| **Startup and read-back** | `initialize` (empty client capabilities), `session/new`, `acp_session_id` persisted before prompt, `set_mode`, `set_config_option` for `model` and `effort`, and `HarnessRefusedSetting` on an invalid value |
| **Multi-turn queue and arrival order** | Send two messages while turn 1 runs. Both wait as `Queued`, deliver strictly in arrival order (`seq` 2 then `seq` 3), and never merge |
| **Cancel and follow-up in one adapter** | Send `--interrupt` mid-stream and during an active tool call. Measure cancel latency against the 30 s budget and confirm a `Cancelled` turn followed by waiting messages in arrival order in the **same adapter** |
| **Ignored cancel** | Stand-in or stalled tool that ignores `session/cancel`. The adapter ends at 30 s with `CancelIgnored`, the task continues once with remaining `interruptionLimit`, and waiting messages deliver after the continuation prompt |
| **Permissions** | Unattended task finishes without waiting for a permission answer (explicitly verifying `agy` mode behavior). An interactive conversation routes `session/request_permission` to the writer lease holder, re-emits on writer takeover, and answers the fallback when the writer lease expires |
| **Clean shutdown** | An empty queue closes intake for the task atomically and sends `[255, 0]`. The adapter exits within 10 s, and the workload stops cleanly with saved patch and output |
| **`session/load` recall** | Fresh adapter in same VM **and** fresh VM with restored home and workspace disks both recall a secret token from turn 1 and complete a follow-up prompt after `session/load`, for all three harnesses |
| **Restarts during a turn** | 1. Restart `afakt-worker` mid-turn: the turn finishes without losing bytes. 2. Stop `afakt-server` mid-turn: the new owner marks the turn `Interrupted` (never resends) and ends the old instance to continue via `session/load`, while `GET .../messages/{messageID}` still returns the message text. 3. Restart `afakt-guest-agent` and stop the guest VM mid-turn to confirm recovery or `Interrupted` continuation |
| **Landlock** | Every harness starts and finishes a two-turn task under `RulesLaunch`, specifically verifying `agy` loopback port bind |

### 2. Hostile-input negative suite

Runs in unit and integration tests against the server's `acp.Client` and session owner using a scripted hostile stand-in adapter (no VM required), plus one end-to-end workload test confirming VM containment:

- **Framing and parsing:** lines of 768 KiB+ and 2 MiB (`ProtocolOversize`) alongside invalid UTF-8 on load and on attach. Also covers nesting depth 65+, duplicate JSON keys, trailing garbage, and a 1-hour fuzz run of the line scanner with zero panics.
- **RPC spoofing:** fake `end_turn` responses on unknown IDs and duplicate `session/prompt` responses. Also tests replayed `session/new` calls trying to swap `acp_session_id`, alongside foreign `sessionId` notifications and unexpected inbound method floods.
- **Flow control and flooding:** 400 unread replies while the adapter stops reading standard input (10 s write deadline trips `AgentUnresponsive`), a 14,700 events/s output flood (coalescing, 256 events/s rate cap, intact control events, and distinct slow-reader vs evicted-cursor close codes), and exceeding the 16 MiB per-turn byte budget (`OutputBudgetExceeded`).
- **Permission attacks:** requests outside a turn or for an unannounced or completed `toolCallId`, plus foreign `sessionId` values and malformed `options`. Also tests duplicate `requestId` values, 17 concurrent pending requests, 17+ refused requests triggering `ProtocolError`, and `allow_always` behind a label `Reject`.
- **Resilience:** silent turn hitting `AgentStalled`, post-`recover` cleanup while NATS stops (server stays up), and concurrent `POST /messages` racing task intake close (every `202` message runs, and every post-close request gets `409 run-closed`).

### Open items awaiting the running `send` trial

These measurements depend on the running `send` trial. Its results enter this RFC before approval:

1. Which `session/update` event each of Claude Code, Codex, and `agy` emits first after `session/prompt`, confirming the `Delivering -> Delivered` rule.
2. Prompt acceptance after cancel. Each adapter (`claude-agent-acp`, `codex-acp`, and `agy acp`) needs a test confirming it takes a follow-up prompt in the **same adapter** right after `session/cancel`.
3. Observed cancel latency while a harness runs a tool call (confirming the 30-second `CancelIgnored` deadline).
4. How `agy acp` behaves across `default`, `accept-edits`, `auto`, and `plan` on unattended permission requests, plus how real Claude Code and Codex react to a `cancelled` permission answer.
5. Exact `thought_level` values on `agy acp`. Without them, `effort` stays refused there.
