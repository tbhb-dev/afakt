---
type: RFC Page
title: Detach and live output
description: Foreground streaming versus detaching, what every signal and disconnect does on Linux, macOS, and Windows, and how live per-run output streams work.
x-afakt-id: 01mb7fhf6bedc9t5t0qav58akm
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
tags: [agents, signals, cli]
sidebar: {label: Detach and output, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Detach and live output

## Foreground by default, and losing the client never stops an agent

`af agent run` streams output in the foreground by default. A person at a terminal gets immediate feedback without learning flags, while `-d` or `--detach` returns only the launch ID as soon as the server accepts the launch.

**Losing the client never stops an agent** (proposed, open for operator ruling on [the overview](index.md#open-questions-for-the-operator)). This differs from `af workload run` in [RFC 0003](../0003-workload-commands/index.md), where a 30-second client disconnect stops the workload's main command:

| Behavior | `af workload run` (RFC 0003) | `af agent run` (this RFC) |
| --- | --- | --- |
| Default mode | Foreground stream | Foreground stream |
| `-d` / `--detach` | Returns workload ID and keeps running | Returns launch ID and keeps running |
| Ctrl+C | Sends `INT` to workload (`KILL` 10 s later) | Detaches client and leaves agent running |
| Closed terminal or 30 s lost network | Stops the workload | Detaches client and leaves agent running |
| How to stop what runs | Ctrl+C, disconnect, or `af workload stop` | `af agent stop ID` |

Why agent runs follow `exec` instead of `workload run`:

1. **The harness runs as the workload's own PID 1, independent of any command-line caller.** The command-line tool only observes the agent dispatcher on the server, and [`agent-wait-ends-early`](../../../../../requirements/command-line-tool/agent-commands/agent-wait-ends-early.yaml) already specifies that Ctrl+C ends only the wait with status `2` and prints the ID and result command.
2. **Agent runs are long and costly.** A build run can take hours and spend provider quota. A sleeping Mac, an SSH drop, or a reflexive Ctrl+C shouldn't destroy half a build.

### Signals, disconnects, and detach keys

Every event below applies once the server has accepted the launch. In every row, **the agent keeps running**, and `af` prints the launch ID and the follow-up command (`af agent attach ID` or `af agent result ID`) on `stderr` whenever its output stream is still writable. Here, an Agent Client Protocol (ACP) writer is an `attach` client that holds the session's writer lease.

| Event | `af agent run` (foreground) | `af agent attach` (ACP writer) | `af agent logs -f` and `wait` |
| --- | --- | --- | --- |
| First Ctrl+C (`SIGINT`) | Detaches cleanly with status `2` and prints ID and `attach` or `result` command | Detaches cleanly on a terminal without forwarding `SIGINT`, then restores the terminal with status `2` | Ends stream or wait cleanly with status `2` and prints ID |
| Second Ctrl+C (`SIGINT`) | Returns within 0.25 s without waiting for server close, exit `2` | Restores terminal and returns within 0.25 s, exit `2` | Returns within 0.25 s, exit `2` |
| `SIGTERM` to `af` | Detaches cleanly with status `2` and prints ID if `stderr` is open | Restores the terminal and sends a `detach` frame if reachable, with status `2` | Ends cleanly, exit `2` |
| `SIGHUP` | Ends client at once and leaves agent running | Restores terminal if possible and ends client. Agent keeps running | Ends client and leaves agent running |
| Closed terminal (`EIO` on terminal read) | Ends client at once and leaves agent running | Restores terminal if possible and ends client. Agent keeps running | Ends client and leaves agent running |
| Lost network or server restart | Reconnects from last output offset for up to 30 s. If still unreachable, prints ID and `af agent logs -f --offset N ID` with status `1` | Reconnects from last cursor for up to 30 s. On failure, restores terminal and prints `af agent attach ID` with status `1` | Reconnects from last offset or cursor for up to 30 s. On failure, exits `1` |
| Detach keys (`ctrl-p,ctrl-q` or `--detach-keys`) | When reading a terminal, detaches cleanly with status `2` and prints ID and reattach command | Restores terminal and sends `detach` frame, then prints ID and reattach command with status `2` | Detaches cleanly when reading a terminal, exit `2` |
| External detach signal on Linux and macOS (`SIGUSR1`) | Detaches cleanly without stopping the agent, prints `detached by signal` with launch ID and reattach command, exit `2` | Restores terminal and sends `detach` frame, then prints launch ID and reattach command with status `2` | Ends cleanly with status `2` and prints launch ID |
| Windows: console close or external detach | Console close (`CTRL_CLOSE_EVENT`, delivered as `SIGTERM`) detaches without stopping. External detach uses a named Win32 event `Local\af-detach-<pid>` (named after the listening `af` process) signaled by an external caller via the Win32 Event API (`OpenEvent` and `SetEvent`) | Restores console mode and sends `detach` frame, exit `2` | Ends cleanly, exit `2` |

**While waiting for `POST /api/v1/agent-tasks`:** a first Ctrl+C doesn't cancel the HTTP write mid-flight. `af` waits up to 2 seconds for the server's acceptance so it can print the launch ID and `af agent stop ID` hint. A second Ctrl+C returns at once with exit `2` and prints a `launch-unknown` warning with `af agent list` without retrying the request.

**Terminal mode safety:** in `af workload run -it`, `SIGKILL` can leave a terminal in raw mode ([client disconnects on run](../../engineering/faults/run-client-disconnects.md)). Foreground `af agent run` doesn't enter raw mode unless it listens for `--detach-keys` on an interactive terminal, and restores terminal state in a deferred handler on every non-`SIGKILL` exit.

**Operating-system isolation:** signal handling for `SIGUSR1` on Unix and the Win32 named detach event on Windows live below `internal/platform/osdrivers/signals` with `_unix.go` and `_windows.go` files, keeping platform specifics out of the `agents` module per [RFC 0018](../0018-module-layout/modules.md#code-for-one-operating-system).

## Live output

Each launch has its own ordered output stream with a monotonic position, independent of the server-wide lifecycle event history.

### Position and routes

Between the guest and the host, workload output already tracks a monotonic byte offset across `stdout` and `stderr` ([VM control API](../../engineering/architecture/workloads/vm-control-api.md)), and the server's content store already reads stored output by position after the worker stops and reports missing slices. ACP sessions keep an ordered sequence stream per session. `af agent` builds directly on both and doesn't add a second output store:

| Route | Transport | Purpose |
| --- | --- | --- |
| `GET /api/v1/agent-launches/{id}/output?offset=N&follow=true&maxBytes=M` | Server-Sent Events (SSE) when `follow=true`, JSON or `application/octet-stream` otherwise | Streams or pages headless output and harness stderr from byte offset `N`. Each SSE event sets `id: <next_offset>` so reconnects resume cleanly |
| `GET /api/v1/agent-launches/{id}/stream?offset=N&role=writer\|reader` | WebSocket (reusing RFC 0003's WebSocket listener and ticket/auth checks) | Interactive ACP session stream (updates, permission prompts, steering input, `detach`, `take`) from sequence offset `N` |

### Reconnect and missing parts

- **Resuming after a break:** `af` tracks the last received byte offset (headless) or sequence number (ACP). On a network drop or server restart, `af` retries with backoff for up to 30 seconds passing `offset=<last>`. It prints every byte or update once.
- **Missing parts:** if a worker dropped output or the store expired an earlier slice, the stream sends a structured `truncated` or `missing` frame naming the skipped byte range. `af` then writes one visible warning on `stderr` rather than splicing fragments together without notice.
- **Slow readers:** if a watching client stops reading while the agent runs, the server disconnects that client without slowing the workload. The client can reconnect at its last offset.

### Retention and size caps

- **Complete output vs. final answer:** the server stores the launch's output stream up to the workload output cap (replacing the 256 KiB stdout truncation cliff for logs and transcripts), while `af agent result` still extracts the final `answer` up to 256 KiB and `stderr` summary up to 16 KiB so `result` remains fast and predictable.
- **Lifetime:** stored output remains on the server as long as the launch's parent task or conversation exists, or until storage retention deletes old files by age. Reading `logs` after file expiry returns `410 output-expired` while the launch metadata and `outcome` remain readable via `view`.

### Hostile text on a terminal

Output from an agent or its workload is untrusted. Whenever `af agent run`, `logs`, `attach`, or `result` writes agent text to a terminal, it enforces [`agent-control-sequences`](../../../../../requirements/command-line-tool/agent-commands/agent-control-sequences.yaml):

- Control characters, terminal escape sequences (clipboard writes, title rewrites, cursor jumps), and Unicode bidirectional override characters render as visible escaped text, while line breaks (`\n`), horizontal tabs (`\t`), and safe terminal color codes pass through (stripped when `NO_COLOR`, `TERM=dumb`, `--plain`, or agent mode is active).
- When standard output redirects to a file or pipe, `af` writes original raw bytes unchanged.

### Context cost for an agent caller

One Go or Bazel build emits megabytes of compiler and test logs. Streaming that into an agent session's shell tool output wastes tens of thousands of tokens and pushes working memory out of context.

- **Start detached:** an agent starting other agents uses `af agent run -d …` and relies on event wake-ups plus `af agent result` or `af agent view`, never keeping a streaming foreground process open.
- **Bounded reads (`ux-cli-agent-010`):** in agent mode, `af agent logs` defaults to `--tail 200` and `--max-bytes 65536` (64 KiB), printing a footer (`truncated: 412 KiB earlier; use --offset 0 --max-bytes 65536 to read more`) when output exceeds the cap. If an agent omits `-d` on `af agent run`, JSON mode prints only the bounded completion object on `stdout`, while `--plain` or `--format human` stops foreground output at 64 KiB with a truncation notice pointing to `af agent logs --offset N ID`. `af agent diff` defaults to `--stat` in agent mode when the raw patch exceeds 64 KiB unless the caller asks for `--raw` or a path.
