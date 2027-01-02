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
sidebar: {label: "Harnesses, usage, and tests", order: 6}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Harnesses, usage, and tests

## Differences between the three harnesses

The table compares Claude Code, Codex, and Antigravity (`agy`) over the Agent Client Protocol (ACP) and records what trials proved versus what remains open. Earlier virtual machine trials ran on macOS (`vz`), Linux (Firecracker), and Windows (Hyper-V). A single-run `send` trial then ran on Linux `x86-64` under Cloud Hypervisor (using a vsock stand-in wrapper for live standard input because `afakt-server` on `main` can't pass it into a workload) and outside a workload, against a made-up provider and credentials, without altering any harness. Nobody has run that trial again, and no ACP trial has yet run over `afakt-workload-proxy` and `serverlink`.

| Dimension | Claude Code | Codex | `agy` |
| --- | --- | --- | --- |
| **ACP program** | `claude-agent-acp` (external adapter, `CLAUDE_CODE_EXECUTABLE`) | `codex-acp` (external adapter, `CODEX_PATH`) | `agy acp --stdio --dangerously-skip-permissions --sandbox=false` (built in) |
| **Versions: `main` image vs tried** | Image pins `claude` `2.1.352` without an adapter yet. Tried `claude-agent-acp` `0.120.1` (and earlier `0.118.1`) | Image pins `codex` `0.180.0` (`codex app-server`, full `musl` package) without an adapter yet. Tried `codex-acp` `2.18.0` (and earlier `2.16.1` with `codex-code-mode-host`) | Image pins `agy` `1.6.4`. Tried `agy acp` `1.6.4` (and earlier `1.6.0`) |
| **Extra image / sandbox needs** | Root-owned `/opt/claude-acp` layer and existing `.claude.json` onboarding file | Root-owned `/opt/codex-acp` layer and full Codex package including `codex-code-mode-host` beside `codex` | Existing placeholder OAuth token and onboarding files. Under strict Landlock, loopback port bind failed in earlier trials and needs verification against `common` port `0` and `60000` to `61023` |
| **Unattended mode** | `session/set_mode` -> `bypassPermissions` | `session/set_mode` -> full-access mode | Untried: offers `default`, `accept-edits`, `auto`, and `plan`. Step 10 tests `auto` |
| **Config options (`model` / `effort`)** | `model`, `effort` | `model`, `reasoning_effort` | `model`, `thought_level` (`effort` stays refused on `agy` ACP until a trial maps the values) |
| **Prompt size cap** | 256 KiB | 256 KiB | 184 KiB (longer prompts truncated without error in headless trial) |
| **Model Context Protocol (MCP) server delivery** | `mcpServers` + `strictMcpConfig` in `session/new` | `~/.codex/config.toml` with `tool_timeout_sec = 960` (and `/etc/codex/requirements.toml` allowlist once proven) | `~/.gemini/config/mcp_config.json` with `timeoutSeconds: 960` (no switch blocks repo MCP servers) |
| **Restrictions over ACP** | Refused until workload trials prove them | Refused until workload trials prove them | Refused (no known hooks/deny switches) |
| **Permission prompts in unattended VMs** | None seen under `bypassPermissions`. Cancel with an open permission request ended the turn without running the tool (20 of 20) | None seen under full-access mode. Cancel with an open permission request ended the turn without running the tool (20 of 20) | Asked twice per task in earlier VMs (none in two host runs). Rejecting a write ended the run on an older version. Cancel with an open permission request ended the turn without running the tool (20 of 20) |
| **First delivery frame** | `session_info_update` can trail the previous turn. Only `agent_message_chunk`, `tool_call`, or the response confirms receipt | `session_info_update` and turn 1 `available_commands_update` arrive before the model request. Only `agent_message_chunk`, `tool_call`, or the response confirms receipt | `agent_message_chunk`, `tool_call`, or the response confirms receipt |
| **Output quirks** | Reasoning usage count in ACP is always `0` | Can end a turn with `end_turn` and no effect (prompt-induced in trial). Emits provider retry notices as message text chunks | An interrupted turn doesn't report ACP usage |
| **Multi-turn in one adapter** | Tried: 20 of 20 in Cloud Hypervisor workload (turn 1 prompt and answer appear in the second turn's model request), plus earlier real sign-in VM trial | Tried: 20 of 20 in Cloud Hypervisor workload (turn 1 prompt and answer appear in the second turn's model request), plus earlier real sign-in VM trial | Tried: 20 of 20 in Cloud Hypervisor workload (turn 1 prompt and answer appear in the second turn's model request), plus earlier real sign-in VM trial |
| **Cancel during answer or tool call** | 20 of 20 settled cleanly (slowest across all three: 0.068 s). Idle cancel is harmless | 20 of 20 passed both mid-stream and during tool calls, with harmless idle cancels | 20 of 20 passed once running, with harmless idle cancels. Lost 5 of 20 and 4 of 20 cancels sent 0 ms behind `session/prompt` in a workload, and 0 of 40 with a second cancel after 0.5 s |
| **Frozen-harness cancel** | Internal 30 s forced-cancel timer (`dist/v1/acp-agent.js:121`) returned `cancelled` at 30.004 s (tried once outside a workload) | No answer in 60 s (tried once outside a workload) | No answer in 60 s (tried once outside a workload) |
| **Prompt after cancel in same adapter** | Tried: 20 of 20 when waiting for cancelled prompt's response. Concurrent `session/prompt` mixed into or truncated the running turn | Tried: 20 of 20 when waiting for cancelled prompt's response | Tried: 20 of 20 when waiting for cancelled prompt's response. Sending between `session/cancel` and response dropped 10 of 10. Concurrent `session/prompt` mixed or truncated turns |
| **What stays after a cancel** | `setsid` children inside a workload and earlier background commands keep running. Keeps the cut-off answer in context | `setsid` children and earlier background commands keep running. Drops the cut-off answer | Both `setsid` processes and earlier background commands continue running. Forgets the cut-off answer |
| **Background commands** | Starts an unsolicited turn without a prompt when one ends. A prompt sent meanwhile waits and its output includes the tail of Claude's own turn. Cancel stops it | Emits a `tool_call_update` between turns without opening a turn or taking a prompt | Keeps the turn open until the background command ends (trips silent-turn or `spec.timeLimit` timers if idle) |
| **`session/load` recall (same VM)** | Tried (once, recalled) | Tried (once, recalled) | Tried (once, recalled) |
| **`session/load` recall (fresh VM, restored disks)** | Tried (recalled) | Untried | Untried |
| **Owner takeover** | Tried (VM, file lock) | Tried (VM, file lock) | Untried |
| **End-to-end `af agent send` queue** | Untried (protocol mechanics tried 20 of 20 against made-up provider) | Untried (protocol mechanics tried 20 of 20 against made-up provider) | Untried (protocol mechanics tried 20 of 20 against made-up provider) |

**Codex status text versus model text.** Because Codex emits provider retry notices as ordinary `agent_message_chunk` text before its model reply, the transcript keeps the raw checked chunk unchanged, and both the result extractor and any time-to-first-text metric must distinguish provider retry notices from model output where possible (and avoid treating a retry notice alone as a valid task answer).

**Cancel and provider billing.** All three harnesses returned `cancelled` to `session/cancel` in trials, but none of those trials proved whether the upstream provider stops generating or billing tokens right away. Because `afakt-server` runs the LLM gateway, afakt can measure post-cancel upstream bytes in the conformance suite.

## Usage and results

### Usage accounting

ACP returns token usage with each `session/prompt` result, and trials on `vz` showed four systematic gaps across the three harnesses:

- ACP input token counts leave out cached tokens for all three harnesses.
- Claude Code's ACP reasoning token count is always `0`.
- ACP counters reset after `session/load`.
- An interrupted `agy` turn returns no ACP usage at all.

**The LLM gateway is authoritative.** The server's LLM gateway already observes every model HTTP request and response across launches, restarts, and `session/load` boundaries. For ACP launches, the server binds each model request to both the `launch_id` and the active `turn_id` on the session owner.

- Spend caps, rate-limit tracking, inclusive input and output totals, cache and reasoning splits, and per-model breakdowns come from the LLM gateway.
- The server stores ACP per-prompt usage on the turn record as secondary diagnostic metadata only. If gateway accounting is incomplete for a turn, `result` marks incomplete coverage and labels any ACP count explicitly as harness-reported.

### Results of a task and a conversation

| Field | Task (`status.result`) | Conversation (per `Answered` message) |
| --- | --- | --- |
| `answer` | Final assistant message text of the **last completed turn**, up to 256 KiB (with `overlapWithUnsolicitedTurn: true` if it overlapped a Claude Code unsolicited turn). Blank answer on exit `0` fails the launch with `AnswerMissing` | Assistant message text of that turn (with `overlapWithUnsolicitedTurn: true` when applicable) |
| `turns` and message counts | Total completed turns, plus count of messages without an answer (`Interrupted`, `Failed`, `DeliveryUnknown`, `Refused`) | Sequence and state on each message |
| `exitCode`, `stderr` | Adapter exit code and up to 16 KiB of container standard error | Recorded on the launch |
| `ranWith` | Harness, image digest, adapter version, LLM profile, confirmed model, confirmed effort, settings digests | Recorded on the launch |
| `patch` or `workspaceFiles` | Collected once after the adapter exits at the end of the task | Collected on idle suspension or instance end |
| `output` (`/mnt/workload/output`) | Collected once after the adapter exits | Collected after each `Completed` turn (skipped on `Cancelled` turns), with `results.json` and `failure` cleared before each new turn |

#### Conversation output after a cancel

Files in `/mnt/workload/output` can keep changing after `session/cancel` settles, because a finished cancel doesn't end processes that the cut turn started ([Interrupts](turns-and-messages.md#interrupts)).

1. **Skip collection on a `Cancelled` turn.** An `Interrupted` message stays without a turn answer or per-turn output. Collect `/mnt/workload/output` only after a `Completed` turn, on idle suspension, or at instance end.
2. **Expect races on later turns.** A process left running from an earlier cancelled turn can still write to `/mnt/workload/output` during the next `Completed` turn, including while the guest collects files or right after it clears `results.json` and `failure`. Pausing the container's processes during collection ([When afakt collects it](../../engineering/architecture/workloads/input-output.md#when-afakt-collects-it)) keeps the guest agent from racing live writes, yet a process paused mid-write can still leave a partial file or malformed `results.json` (`OutputInvalid`), and it continues writing once the container resumes.
3. **Stop the workload for an at-rest snapshot.** Neither the server nor a workflow may treat per-turn conversation output after a cancel as proof that the container stopped changing. Only ending the container's cgroup gives clean, at-rest output or a workspace patch.

## Tests

No harness offers ACP `send` in a release until it passes both suites below against the pinned versions of `images/workload-agents/` in a real workload.

### 1. Per-harness ACP conformance suite

Runs on Linux (Cloud Hypervisor), macOS (`vz`), and Windows (Hyper-V). A fast CI tier uses a fake model provider for deterministic timing and error injection. A pre-release tier runs against real provider sign-ins whenever harness or adapter versions update.

| Test case | Verifies |
| --- | --- |
| **Startup and read-back** | `initialize` (empty client capabilities), `session/new`, `acp_session_id` persisted before prompt, `set_mode`, `set_config_option` for `model` and `effort`, and `HarnessRefusedSetting` on an invalid value |
| **Multi-turn queue and arrival order** | Send two messages while turn 1 runs. Both wait as `Queued`, deliver strictly in arrival order (`seq` 2 then `seq` 3), and never merge |
| **Cancel and follow-up in one adapter** | Send `--interrupt` right behind `session/prompt` (0 ms), mid-stream, during an active tool call, and with an open permission request. Confirm the 0.5-second repeat cancel, wait for the cancelled prompt's response before sending the next prompt, verify the 45-second budget, and confirm waiting messages run in arrival order in the **same adapter** |
| **Ignored cancel** | Stand-in or frozen harness that ignores `session/cancel`. Confirm `claude-agent-acp` settles via its 30-second timer before afakt's 45-second deadline, while a wedged adapter stops at 45 seconds with `CancelIgnored`, the task continues once with remaining `interruptionLimit`, and waiting messages deliver after the continuation prompt |
| **Background commands and unsolicited turns** | Leave a background command and a `setsid` child running. Confirm Claude Code's unsolicited turn records `unsolicited_turn` and stops on `--interrupt`. Confirm it refuses permission requests inside that turn and flags non-interrupt prompt overlap. Confirm Codex's between-turn `tool_call_update` appends cleanly, `agy`'s open turn hits the silent-turn or time limit, and task shutdown ends background and `setsid` processes with the container cgroup |
| **Permissions** | Unattended task finishes without waiting for a permission answer (explicitly verifying `agy` mode behavior). An interactive conversation routes `session/request_permission` during a prompted turn to the writer lease holder and re-emits pending requests on writer takeover. It refuses requests outside a prompted turn and applies the fallback when the writer lease expires |
| **Clean shutdown** | An empty queue closes intake for the task atomically and calls `endTaskInput`. The adapter exits within 10 s (or ends with its container cgroup), and the workload stops cleanly with saved patch and output |
| **`session/load` recall** | Fresh adapter in same VM **and** fresh VM with restored home and workspace disks both recall a secret token from turn 1 and complete a follow-up prompt after `session/load`, for all three harnesses |
| **Restarts during a turn** | 1. Restart `afakt-worker` mid-turn: the turn finishes without losing bytes. 2. Stop `afakt-server` mid-turn: the new owner marks the turn `Interrupted` (never resends) and ends the old instance to continue via `session/load`, while `GET .../messages/{messageID}` still returns the message text. 3. Restart `afakt-guest-agent` and stop the guest VM mid-turn to confirm recovery or `Interrupted` continuation |
| **Landlock** | Every harness starts and finishes a two-turn task under `RulesLaunch`, specifically verifying `agy` loopback port bind |

### 2. Hostile-input negative suite

Runs in unit and integration tests against the server's `acp.Client` and session owner using a scripted hostile stand-in adapter (no VM required), plus one end-to-end workload test confirming VM containment:

- **Framing and parsing:** lines of 768 KiB+ and 2 MiB (`ProtocolOversize`) alongside invalid UTF-8 on load and on attach. Also covers nesting depth 65+, duplicate JSON keys, trailing garbage, and a 1-hour fuzz run of the line scanner with zero panics.
- **RPC spoofing:** fake `end_turn` responses on unknown IDs and duplicate `session/prompt` responses. Also tests replayed `session/new` calls trying to swap `acp_session_id`, alongside foreign `sessionId` notifications and unexpected inbound method floods.
- **Flow control and flooding:** 400 unread replies while the adapter stops reading standard input (10 s write deadline trips `AgentUnresponsive`), a 14,700 events/s output flood (coalescing, 256 events/s rate cap, intact control events, and the slow-reader close code).
- **Permission attacks:** requests outside a turn or for an unannounced or completed `toolCallId`, plus foreign `sessionId` values and malformed `options`. Also tests duplicate `requestId` values, 17 concurrent pending requests, 17+ refused requests triggering `ProtocolError`, and `allow_always` behind a label `Reject`.
- **Resilience:** silent turn hitting `AgentStalled`, post-`recover` cleanup while NATS stops (server stays up), and concurrent `POST /messages` racing task intake close (every `202` message runs, and every post-close request gets `409 RunClosed`).

### 3. Transcript room

Runs against the built-in NATS with a stand-in adapter.

- **20 ACP tasks and conversations** start one after another, and people can read each earlier transcript. The room that NATS sets aside is the same after the twentieth as before the first.
- **Without a size cap,** a turn that writes 100 MiB completes, and people can read every envelope after two more turns. The recorded sizes match the appended bytes, also after a takeover in the middle of a turn.
- **With little free disk room,** a new task gets `507 TranscriptDiskLow`, and a running turn waits and says so for longer than the silent-turn deadline. A stop still ends it. With room again, it reads on and loses nothing.
- **With small streams,** new work gets `507 TranscriptStoreFull` once a stream is past 90%. Running turns end with their terminal events. A delete lets new work start, and every other transcript is unchanged.

### What the `send` trial proved and what stays untried

The single-run `send` trial on Linux `x86-64` under Cloud Hypervisor (and outside a workload) against a made-up provider settled single-prompt sequencing, wait-for-response after cancel, the 0.5-second repeated cancel for `agy`, the 45-second `CancelIgnored` deadline past `claude-agent-acp`'s 30-second forced cancel, the `agent_message_chunk`/`tool_call`/response delivery rule, `setsid`/background-process survival, cut-off answer retention differences, and per-harness background-command behaviors.

**What stays untried** (and must pass before flipping the default mode in Step 10):

- **Other platforms and architectures:** macOS, Windows, and `arm64` (plus a repeat run of the `send` trial itself, which has run once).
- **Real model providers:** the `send` trial used a made-up provider and credentials.
- **End-to-end `af agent send` and live workload standard input on `main`:** the trial used a vsock stand-in wrapper instead of `afakt-workload-proxy` and `serverlink`.
- **Server restarts and `session/load`:** fresh-VM restored-disk recall for Codex and `agy`, plus prompt after `session/load` and owner takeover for `agy`.
- **Longer and richer sessions:** compaction, subagents, Model Context Protocol (MCP) tools during send and cancel, elicitation, and long conversation histories.
- **Untried harness settings:** `agy acp` behavior across `default`, `accept-edits`, `auto`, and `plan` on unattended permission requests. Exact `thought_level` values on `agy acp` (without which `effort` stays refused there) and real Claude Code and Codex reactions to answering `session/request_permission` with `cancelled` without cancelling the turn also lack trial evidence.
