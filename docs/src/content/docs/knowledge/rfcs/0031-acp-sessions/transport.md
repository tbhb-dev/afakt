---
type: RFC Page
title: Transport and adapters
description: Placement of the Agent Client Protocol client, how bytes cross the guest, proxy, and server, how each adapter starts and stops with its deadlines, and the boundary with workload output streaming.
x-afakt-id: 01mb82fgptfswaa4hpprcrwbvz
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T07:35:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, sessions, workloads]
sidebar: {label: Transport and adapters, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Transport and adapters

## Client placement

**The Agent Client Protocol (ACP) client runs inside `afakt-server`, as the [session owner](../../terms/session-owner.md).** `afakt-workload-proxy` and `afakt-guest-agent` copy bytes on the main process's task tunnels and never decode ACP. Meanwhile, `afakt-worker` starts and takes over supervisors without entering the byte path.

![Callers send messages and attach through the REST API in afakt-server. Message text goes to the object store while metadata goes to the database. Inside the server, the session owner speaks ACP with afakt-workload-proxy inside the proxy sandbox on the worker host, over two HTTP/2 requests that the proxy opens on its proxy-server connection, one for standard input and one for standard output. From there, frames move over HTTP/2 and Transport Layer Security (TLS) on vsock to afakt-guest-agent, which writes stdin to the ACP adapter and reads stdout and stderr through the guest task log. The proxy sends stdout back to the session owner, and passes stderr to afakt-workload, from which it goes through afakt-worker to output storage in the server. Otherwise, afakt-worker and afakt-workload only manage the lifecycle and stay outside the ACP byte path.](./data-flow.d2)

Running the client on the server brings four concrete advantages:

- **Worker restarts leave turns untouched.** `afakt-workload` and `afakt-workload-proxy` keep running when `afakt-worker` stops ([Supervision](../../engineering/architecture/workloads/supervision.md#start)), and the proxy opens its own [proxy-server connection](../../terms/proxy-server-connection.md). Restarting the worker doesn't interrupt a tunnel or drop a byte.
- **Trust boundaries remain strict.** Under [RFC-0019](../0019-workload-trust-boundary/index.md), `afakt-workload-proxy` checks only the 3-byte tunnel header, message length, and status UTF-8. Keeping ACP JSON parsing out of the proxy reduces its attack surface.
- **One process manages state and fencing.** Database records, JetStream streams, the message queue, and owner and writer epochs all belong to `afakt-server`. Putting the ACP client beside them avoids a second server-to-worker protocol and leaves harness adapters out of workers.
- **Proven in trials.** Having the server speak ACP while the host copies newline-delimited JSON bytes over directional `POST` streams passed virtual machine trials with Claude Code and Codex.

Even with these gains, restarting `afakt-server` still interrupts any running ACP turn. [Ownership and restarts](ownership-and-restarts.md#restarts-during-a-turn) explains why that choice holds.

## Path of the bytes

The adapter runs as process 1 (PID 1) of the workload's main container with `stdin: true` and `tty: false`. Bytes move as newline-delimited JSON-RPC 2.0 objects over HTTP/2 task streams between `afakt-server`, `afakt-workload-proxy`, and `afakt-guest-agent`. Each direction uses its own stream so a stalled adapter that stops reading standard input can't deadlock outbound output reading ([Data in both directions](../../engineering/architecture/workloads/vm-control-api.md#data-in-both-directions)).

| Direction | Path | Framing |
| --- | --- | --- |
| Server to adapter | Session owner -> response of a `serverlink` HTTP/2 request that the proxy opened -> `afakt-workload-proxy` -> guest HTTP/2 `POST /v1/tasks/{id}/input` (`taskInput`) -> `afakt-guest-agent` -> standard input pipe of the adapter | Raw UTF-8 JSON-RPC lines ending in `\n`. Ending the request body leaves standard input open. An explicit `POST /v1/tasks/{id}/input/end` (`endTaskInput`) closes standard input |
| Adapter to server | Standard output and standard error pipes of the adapter -> `afakt-guest-agent` -> `tasklog` on guest system disk -> guest HTTP/2 `GET /v1/tasks/{id}/output` (`taskOutput`) -> `afakt-workload-proxy`. From there, `stdout` goes to the session owner in the body of a second `serverlink` HTTP/2 request that the proxy opens, and `stderr` goes through `afakt-workload` and `afakt-worker` to output storage | Newline-delimited `TaskEvent` records (`stdout` holds ACP JSON-RPC chunks, `stderr` holds standard error diagnostics, `truncated` marks log gaps, and `exit` reports termination) |

One stream chunk can split one ACP line across two or more reads or pack more than one short line into a chunk. The session owner reassembles complete lines on `\n` under a strict line cap ([Hostile input and limits](security-and-limits.md#limits)).

**What `main` has today.** Inside the guest, `afakt-guest-agent` (`api/guest/v1/`, `internal/httpapi/guest/streams.go`, and `tasks.go`) and `internal/guestclient/streams.go` already support live streaming `taskInput`, explicit `endTaskInput`, and offset-based `taskOutput`. `afakt-server` on `main` can't pass live standard input into a workload yet. `afakt workload run` streams it from the command line (`internal/app/workload/attend.go`), but on the server's path `api/workloadproxy/v1/paths/input.yaml` and `afakt-workload-proxy` only expose single-shot `sendInput` (reading up to 8 MiB into memory and calling `endTaskInput` at once), `supervisor.go` only sets `stdin: true` when static `stdinContent` is present, and `serverlink` doesn't bridge live task streams to `afakt-server`. Because of that gap, the `send` trial used a stand-in wrapper as the workload's command to relay ACP between a vsock port and the adapter. [Step 2](steps.md#ordered-build-plan) adds live standard input generically in the `workloads` module before Step 5 adds the ACP session owner.

## Who opens the streams

**The proxy opens both, and the server only answers.** On `main`, `afakt-workload-proxy` is the client of its connection to the server ([`serverlink`](../../../../../../../internal/platform/serverlink/doc.go)), and the server can't send a request to a proxy. So once the main process has started, the proxy opens two requests on the workload API, one for each direction:

- **Standard input.** The server keeps the request open and writes the lines into its response. The end of the input is an explicit part of that response, which the proxy turns into `endTaskInput`. A response that only ends or breaks leaves standard input open.
- **Standard output.** The proxy sends the bytes in the body of its request.

## The proxy's right to the streams

**Proposed: the proxy gets a right of its own for the streams of its own instance's main process.** It's a token with an audience of its own, `streams`, apart from the token for models ([audiences](../0023-spiffe-identities/tokens-and-routes.md#audiences)). On `main`, the only token that the server [issues for a proxy](../../../../../../../internal/httpapi/workload/tokens.go) is the one for models. Both stream routes take only the new token. They refuse a model token, and the route for models refuses the new one. [Step `2b`](steps.md#ordered-build-plan) adds it.

- **How the proxy gets it.** The supervisor gets the token together with its own and hands it to the proxy. The guest never sees it. The server takes the instance from the token alone.
- **Who gets one.** The server issues it only for an instance that it started with a live input.
- **What it proves.** Which instance writes, and nothing about what it writes. The output is still [hostile input](security-and-limits.md).

## Boundary with workload output and streaming

A separate proposal specifies how workload container output gets to the server and how afakt stores and streams it. This RFC specifies the ACP protocol, turns, messages, and session transcripts. Both share the same guest task streams. The boundary relies on these contracts:

1. **Live two-way task streams with offset replay.** The workloads layer bridges `taskInput`, `endTaskInput`, and `taskOutput` between `afakt-guest-agent` and `afakt-server` through `afakt-workload-proxy` over `serverlink`. It also replays output from `tasklog` by `offset` after a guest-proxy break and confirms stored output so long ACP launches don't hit the 16 MiB guest log cap.
2. **Disconnects never close standard input.** Only an explicit `endTaskInput` call closes the adapter's standard input. A dropped `taskInput` stream leaves the adapter running and its standard input open.
3. **Always emit `exit` last.** `taskOutput` delivers the `exit` event (or `lost`) when the adapter terminates, matching `container.exited`.
4. **Separate ACP stdout from container stderr.** For an ACP launch, the session owner reads `stdout` events from the proxy's request, over `serverlink`. It checks incoming lines against the hostile-input limits and appends structured envelopes to the session's subjects in the [transcript streams](storage.md#shared-streams). `stdout` doesn't need a second raw copy in workload output storage, which would double storage cost and leave raw unvalidated bytes beside the transcript. Container standard error (`stderr`) still goes to workload output storage (with up to 16 KiB copied into the launch result for diagnostics), and `Headless` launches keep using workload output storage for both streams unchanged.

What enters the ACP session transcript:

- **Control stream:** `created`, `attached`, `detached`, `claimed`, `released`, `prompt`, `unsolicited_turn`, `permission`, `answered`, `turn_end`, `interrupted`, `loaded`, `protocol_error`, `permission_refused`, and `ended`.
- **Output stream:** schema-checked, coalesced `update` payloads from `session/update` (tool calls, assistant text chunks, plans, and usage notifications). The envelopes preserve the adapter's shapes without translating fields.
- **Excluded from the transcript:** raw invalid bytes and replayed `session/update` notifications from `session/load`, as well as attach cursor acknowledgements and live watermark frames.

## Starting an adapter

### Programs and image needs

On `main`, `images/workload-agents/agents.MODULE.bazel` pins Claude Code `2.1.352` (`glibc`), Codex `0.180.0` (the full static `musl` package under `/opt/codex`), and `agy` `1.6.4` (`glibc`), with auto-updates turned off and placeholder onboarding files in `/home/ubuntu`. Neither `claude-agent-acp` nor `codex-acp` is in the image yet.

| Harness | ACP command (container PID 1) | Extra environment | Image additions needed |
| --- | --- | --- | --- |
| Claude Code | `/opt/claude-acp/claude-agent-acp` | `CLAUDE_CODE_EXECUTABLE=/opt/claude/claude`, `DISABLE_AUTOUPDATER=1` | Pin and package `claude-agent-acp` by SHA-256 (tried at `0.120.1` and `0.118.1`) under `/opt/claude-acp`, owned by root, mode `0755` |
| Codex | `/opt/codex-acp/codex-acp` | `CODEX_PATH=/opt/codex/bin/codex` | Pin and package `codex-acp` by SHA-256 (tried at `2.18.0` and `2.16.1`) under `/opt/codex-acp`, and confirm `codex-code-mode-host` sits beside `codex` inside the Codex package |
| `agy` | `/opt/agy/agy acp --stdio --dangerously-skip-permissions --sandbox=false` | `AGY_CLI_DISABLE_AUTO_UPDATE=true` | None beyond the built-in `agy` binary (tried at `1.6.4` in the `send` trial). Keep the existing placeholder token and onboarding files |

Commands run directly without a shell wrapper. Because the adapter is container PID 1, exiting the adapter ends the container and stops the workload.

**Landlock and `agy`.** In earlier trials, `agy` failed to start under strict Landlock rules because it binds a loopback port. On `main`, `internal/guest/launch/landlock_linux.go` allows `LANDLOCK_ACCESS_NET_BIND_TCP` and `LANDLOCK_ACCESS_NET_BIND_UDP` on port `0`, plus bind and connect on the ephemeral range `60000` to `61023` matching the guest's `net.ipv4.ip_local_port_range` ([Container hardening](../../engineering/architecture/workloads/container-hardening.md#ports)). Before enabling `agy` over ACP, Step 1 tests `agy acp` under `RulesLaunch` in a real guest. If `agy` binds port `0`, the ephemeral range covers it. If it binds a fixed port outside `common`, `agy` ACP stays refused until the port rule or `agy` changes rather than turning Landlock off.

### Startup sequence and deadlines

Startup runs six ordered steps once the workload's main container begins. If any step misses its deadline or fails, the session owner stops the adapter and records the failure reason before any prompt goes out.

| Step | Action | Deadline | Failure reason |
| --- | --- | --- | --- |
| 1. Attach streams | The proxy opens its two requests for the main process's `taskInput` and `taskOutput`, and the session owner takes them | 15 s after `Running` | `WorkloadNotStarted` |
| 2. Handshake | Send `initialize` advertising **no** client `fs` and **no** client `terminal` capabilities | 15 s | `ProtocolError` or `AgentUnresponsive` |
| 3. Open or load session | Send `session/new` (fresh session) or `session/load` (continuation with prior `acp_session_id`), with `cwd: "/workspace"` and harness Model Context Protocol (MCP) config | 30 s (`new`), 45 s (`load`) | `ProtocolError` or `AgentUnresponsive` |
| 4. Persist session ID | Store `acp_session_id` in `agent_sessions` fenced by `owner_epoch` before any further call | 5 s | Retryable DB error, else end start |
| 5. Set mode | Call `session/set_mode` for unattended execution (`bypassPermissions` for Claude Code, full-access mode for Codex, and see [Permission requests](turns-and-messages.md#permission-requests) for `agy`) and read the active mode back | 10 s | `HarnessRefusedSetting` |
| 6. Set model and effort | Call `session/set_config_option` for `model` and `effort` when the spec sets them, and read both back | 10 s each (30 s total) | `HarnessRefusedSetting` |

**No client capabilities.** In the remote-tools trial, advertising client `fs` and `terminal` capabilities redirected none of six tool actions from the harness. Harnesses execute tools inside the workload. Because of that, afakt advertises empty client capabilities and refuses inbound tool callbacks from the adapter.

**Mode, model, and effort mapping.** Following [Rendering for each harness](../../engineering/architecture/agents/spec/rendering.md#model-and-effort), `session/set_config_option` uses `model` for all three harnesses, `effort` for Claude Code, `reasoning_effort` for Codex, and `thought_level` for `agy`. Until a trial maps `thought_level` values to afakt's effort levels, the server refuses `effort` on `agy` ACP launches at admission.

**Settings and MCP servers.** Claude Code gets `mcpServers` and `_meta.claudeCode.options` (`strictMcpConfig`, `systemPrompt.append`, `disallowedTools`, `settingSources`) in `session/new`. Codex and `agy` read the `afakt` MCP server from `~/.codex/config.toml` and `~/.gemini/config/mcp_config.json` with a 960-second tool timeout because `session/new` has no timeout field. Every restriction (`allowedCommands`, `deniedTools`, `repositorySettings`) stays refused over ACP until workload trials prove it works.

## Ending an adapter cleanly

When a task closes intake after its last turn, when a caller stops a launch, when `timeLimit` or `idleTimeout` fires, or when a fatal protocol error occurs, the session owner ends the adapter in four bounded steps:

| Step | Action | Deadline | Next step on timeout |
| --- | --- | --- | --- |
| 1. Cancel active turn | If a prompted or unsolicited turn is running (for `stop` or `timeLimit`), send `session/cancel`, repeating once after 0.5 s if the turn hasn't settled, and [answer open permission requests](turns-and-messages.md#permission-requests) with `cancelled` | 45 s (or remaining termination grace) | Proceed to step 2 |
| 2. Close standard input | Send the end of the input, which the proxy turns into `endTaskInput`, and wait for `exit` on `taskOutput` | 10 s | Proceed to step 3 |
| 3. Graceful signal | Send `SIGTERM` to container `main` through `signal` on the guest API | 10 s | Proceed to step 4 |
| 4. Force stop | Send `SIGKILL` (or `container.stop` with 0 grace, ending the container's cgroup) | 5 s | Supervisor destroys the VM directly |

Steps 1 through 4 stop any wedged adapter or surviving background process from keeping a workload alive. Because the adapter runs as container PID 1, exiting it (or ending the container's cgroup in step 4) terminates any `setsid` or background child processes before the supervisor collects container standard error, `/mnt/workload/output`, and the workspace patch or archive, sends `shutdown` to save the disks, and destroys the VM within 1 second of power-off ([Supervision](../../engineering/architecture/workloads/supervision.md#end)).

For a fatal protocol error or `CancelIgnored`, the owner skips step 1 and starts at step 2 with a 2-second grace before `SIGKILL` so a hostile adapter can't delay cleanup.

## Go ACP client

An earlier ruling wrapped `coder/acp-go-sdk` behind an internal interface, with a thin internal client as the fallback. This RFC builds the thin client instead, because `main` has no ACP dependency in `go.mod` and hostile-input testing exposed how much validation sits on the wire boundary.

| Option | Strengths | Weaknesses |
| --- | --- | --- |
| **Thin internal client (chosen)** | Uses afakt's strict `jsontext` scanner and `google/jsonschema-go` checker directly. Keeps third-party parsing code off hostile guest bytes. Covers the seven outbound and two inbound methods in about 500 lines behind a small `acp.Client` interface | Must track ACP schema updates inside afakt's own `api/acp/` schemas |
| **Wrap `coder/acp-go-sdk`** | Upstream maintains Go structs for ACP methods | Decodes with standard `encoding/json`, which accepts duplicate keys and deep nesting. Untested against the 21 hostile-input failures. Still requires an outer framing, UTF-8, depth, and schema wrapper before touching the SDK |

**The build is the thin internal client** behind an `acp.Client` interface in `internal/modules/agents/internal/adapters/acp/`. Keeping the interface narrow lets afakt swap in an SDK adapter later if ACP grows large enough to justify it and if that adapter passes the full hostile-input suite.
