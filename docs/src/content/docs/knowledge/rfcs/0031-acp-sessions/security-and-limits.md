---
type: RFC Page
title: Hostile input and limits
description: One unified set of limits and validation rules for hostile Agent Client Protocol output from a guest, protecting the server, transcript control events, attached viewers, and permission prompts.
x-afakt-id: 01mb82fgq3fzcsxx384ym712cd
generated:
  by: antigravity/gemini-4-neon
  at: "2027-01-01T07:35:00Z"
x-afakt-relations: {part-of: [index.md]}
tags: [agents, sessions, security]
sidebar: {label: Hostile input and limits, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Hostile input and limits

Every byte that an Agent Client Protocol (ACP) adapter writes is untrusted guest output. In the hostile-input trial with a scripted stand-in agent, VM containment stopped every escape attempt, while 21 sub-cases failed inside the session owner. A 1 to 2 MiB line panicked the owner, invalid UTF-8 broke every attach reader, a fake response ended a turn ahead of time, a replayed response replaced `sessionId`, 400 unread replies wedged the owner, output floods evicted prompts and approvals, and an `allow_always` option appeared behind a button labelled `Reject`.

This page sets one unified group of limits and checks for the ACP client and session owner so none of those failures can happen.

## Limits

Every limit below applies per ACP session or per turn unless marked otherwise. The first build defines these as constants in `internal/modules/agents/config.go` so runtime settings can expose them later.

| Limit | Value | When reached |
| --- | --- | --- |
| Single ACP JSON-RPC line | 768 KiB (leaves headroom below JetStream's 1 MiB `max_payload`) | Stop reading at once, append `protocol_error` (`ProtocolOversize`), end adapter (`Failed`, `ProtocolOversize`) |
| UTF-8 and JSON syntax | Strict UTF-8 and one JSON object with unique keys (`jsontext`), without trailing tokens | Append `protocol_error` (`ProtocolError`), end adapter (`Failed`, `ProtocolError`) |
| JSON nesting depth | 64 levels | Append `protocol_error` (`ProtocolError`), end adapter (`Failed`, `ProtocolError`) |
| Outbound write to adapter stdin | 10 s per write | Cancel write, append `detached` (`AgentUnresponsive`), end adapter (`Failed`, `AgentUnresponsive`) |
| Unsolicited / unknown RPC responses | 0 allowed | Append `protocol_error`, end adapter (`Failed`, `ProtocolError`) |
| Inbound adapter methods | Only `session/request_permission` (request) and `session/update` (notification) | Reply `-32601` to unknown requests. After 8 unexpected methods in one turn, end adapter (`Failed`, `ProtocolError`) |
| Output coalescing window | 100 ms or 64 KiB per contiguous message or tool chunk, whichever comes first | Flush one coalesced `update` envelope to the output stream |
| Session output append rate | 256 coalesced events/s | Pause reading the adapter's output tunnel (back-pressure into guest `tasklog` and adapter) rather than dropping events |
| Output of one turn or one session | [No size cap](storage.md#no-size-cap) | The server [records the size](storage.md#the-size-of-a-transcript) |
| Pending permission requests | 16 concurrent per session | Refuse the seventeenth with `cancelled`, record `permission_refused` |
| Options per permission request | 1 to 8 entries, valid ACP `kind` enum, unique IDs, option name <= 256 bytes | Refuse with `cancelled`, record `permission_refused` |
| `permission_refused` events per turn | 16 per turn | Further invalid requests end the adapter (`Failed`, `ProtocolError`) so a flood can't fill the control stream |
| Control events of one session | 4 MiB | The session owner keeps room for the terminal `ended` event. Reaching the limit ends the adapter (`Failed`, `TranscriptFull`) |
| All session transcripts | 256 MiB of control events and 1 TiB of output | [A full store](storage.md#a-full-store) |
| Free room on the disk of the built-in NATS | At least 10 GiB (proposed) | [The server refuses new launches, and running ones wait](storage.md#a-disk-with-little-free-room) |
| Silent turn (zero valid ACP frames) | 20 m | End adapter (`Failed`, `AgentStalled`) |
| Repeated `session/cancel` | 0.5 s after first cancel if `session/prompt` remains unanswered | Send one second `session/cancel` (covers 0 ms cancel drops observed in `agy`) |
| Ignored `session/cancel` | 45 s after first cancel (clearing `claude-agent-acp`'s 30 s forced-cancel timer) | End adapter (`Failed`, `CancelIgnored`) |
| Queued messages per run | 16 waiting in `Queued` | `POST /messages` refuses with `409 TooManyMessages` |
| Attach reader unacknowledged window | 64 events for 1 s | Close slow reader with dedicated slow-reader close code without blocking writer or other readers |

## Lost output and slower programs

| Cap | Does it lose output? |
| --- | --- |
| One line of 768 KiB | **Yes.** The run ends, and the server doesn't store that line or anything after it |
| 4 MiB of control events for one session | **It ends the run** with `TranscriptFull`. The stored transcript stays, and the run loses what it had yet to print |
| 256 coalesced events a second | **No, it only slows the program.** The owner reads later, and the program waits at a write once the guest's task log is full. The log doesn't drop output while the output stream is open |

## Parsing, matching, and panic safety

Each line from `stdout` on `taskOutput` passes six ordered checks before the session owner acts on it:

1. **Bounded line scan.** Read bytes up to `\n` with a hard 768 KiB cap before allocating a full buffer. Never use an unbounded `bufio.Reader.ReadBytes` or a default 64 KiB scanner that panics or truncates without error.
2. **Strict token scan.** Scan once with `encoding/json/jsontext` (the same discipline as [Checks on the host](../../engineering/architecture/workloads/vm-control-api.md#checks-on-the-host)) to reject invalid UTF-8, duplicate object keys, trailing garbage, and nesting deeper than 64 levels.
3. **Envelope dispatch and request correlation.** Match every JSON-RPC response (`result` or `error`) against the owner's map of open outbound request IDs, removing the ID on first match. Reject unknown IDs, duplicate responses, and responses to already-settled `session/new` or `session/load` calls. This prevents a hostile adapter from faking `end_turn` or swapping `acp_session_id`.
4. **Schema check.** Check `session/update` params, `session/request_permission` params, and outbound RPC results against compiled JSON Schemas (`google/jsonschema-go`) embedded in the server binary.
5. **Session binding.** Compare `params.sessionId` on every inbound notification and permission request against the one `acp_session_id` bound to this connection after `session/new` or `session/load`. The owner refuses any mismatch at once.
6. **Panic-proof reader and cleanup.** No input byte sequence may panic the reader, verified by fuzz testing. A `recover` guard around the owner loop still stays as defense in depth, and the post-`recover` failure path never panics even when NATS or the database is unreachable.

**Attach-path UTF-8 defense.** When streaming stored events to attached clients, the server verifies UTF-8 before writing each WebSocket frame and substitutes a safe placeholder envelope if a stored record fails validation. One bad record can never wedge a cursor permanently.

**Non-blocking I/O.** Outbound writes to `taskInput` run with a 10-second write deadline and a bounded write queue decoupled from the reader goroutine. A stalled adapter that stops draining standard input while emitting hundreds of replies triggers `AgentUnresponsive` instead of deadlocking the owner.

## Control events and output floods

In the hostile-input trial, an agent emitting 14,700 updates per second filled an 8 MiB JetStream stream with `discard: old` and moved the first retained sequence past 120,000, wiping out `created`, every `prompt`, every `permission`, and every `answered` record.

JetStream applies `max_bytes` across an entire stream, not per subject inside one stream. Putting control events on a second subject in the same stream doesn't protect them from eviction.

**The solution is a control stream and an output stream,** which [all sessions share](storage.md#shared-streams).

- **Control stream** (low volume, never evicted by agent output): stores `created`, `attached`, `detached`, `claimed`, `released`, `prompt`, `unsolicited_turn`, `permission`, `answered`, `turn_end`, `interrupted`, `loaded`, `protocol_error`, `permission_refused`, and `ended`. Each session gets at most 4 MiB, with reserved headroom for `ended`, and each turn records at most 16 `permission_refused` events.
- **No prompt text in control events.** A `prompt` event holds the turn, the message ID if there is one, and a reference (digest and size) to the text in `AFAKT_CONTENT`, never the text itself. The attach endpoint reads the text from there when it sends the event. With the text inline, 17 prompts of 256 KiB would pass the 4 MiB cap.
- **Output stream** (high volume, with no size cap for a session): stores coalesced `update` envelopes only, each tagged with the control sequence (`turn_seq`) of its turn so readers reconstruct exact order.
- **Rejected: one stream for each session,** because NATS [sets each stream's size aside](storage.md#why-not-a-stream-for-each-session). Control events and output stay apart, so a verbose build log in a long conversation never takes the room of a prompt, an approval, or a turn boundary.

**A slow reader has a close code of its own.** When an attach connection closes because a client can't keep up, the WebSocket close code says **slow reader window exceeded**, and the client reconnects after its last entry.

**One agent can fill the output stream or the disk,** because the limit of 256 a second is for envelopes and not for bytes. With up to 768 KiB in each, the worst case is about 190 MiB a second, which fills 1 TiB in about an hour and a half. That's arithmetic from the limits, and nobody has measured it. A [full store](storage.md#a-full-store) or a [nearly full disk](storage.md#a-disk-with-little-free-room) then stops ACP work for everyone. It starts again after somebody deletes tasks or conversations, or frees room on the disk.

## Permission request fencing

Every `session/request_permission` must pass six checks on the session owner before reaching a writer or an unattended rule:

1. A **prompted** turn is `Running` (never accept a permission request after `turn_end`, before `session/prompt`, or during an unsolicited harness-started turn).
2. `params.sessionId` equals the session's bound `acp_session_id`.
3. `params.toolCallId` matches a `tool_call` announced in this turn that hasn't yet completed (blocks replayed tool call IDs that reuse an earlier completed call).
4. `params.options` is an array of 1 to 8 objects, each with a unique `optionId`, a `kind` in `{allow_once, allow_always, reject_once, reject_always}`, and a UTF-8 `name` of at most 256 bytes.
5. `requestId` doesn't collide with an already pending request, and fewer than 16 requests are pending. Pending requests stay keyed by `requestId` so parallel tool calls never overwrite each other.
6. **Option `kind` is authoritative.** The owner records the chosen `kind` in `answered`. Both the command-line tool and the web UI label approval buttons strictly by `kind` (`Allow once`, `Allow always`, `Reject once`, and `Reject always`) and display the adapter's `name` only as untrusted detail text. An adapter can't hide `allow_always` behind a button labelled `Reject`.

**Display safety.** Terminal output from `af agent` commands escapes control characters and directional overrides ([`agent-control-sequences`](../../../../../requirements/command-line-tool/agent-commands/agent-control-sequences.yaml)). Web UI views render agent text as plain text with no executable links and make invisible Unicode characters visible.

## Distinct failure reasons

In the hostile-input trial, an adapter exit, malformed JSON, and an oversize line all mapped to one generic `relay closed` reason. This RFC requires one distinct reason per cause on both the launch result and the `detached` control event:

| Launch reason | Cause |
| --- | --- |
| `AdapterExited` | Adapter process exited before close (with its exit code) |
| `ProtocolOversize` | Adapter sent a line above 768 KiB |
| `ProtocolError` | Invalid UTF-8, bad JSON, depth > 64, duplicate keys, schema failure, unknown response ID, foreign `sessionId`, or repeated invalid permission requests |
| `AgentStalled` | No valid ACP frame arrived for 20 minutes during a running turn (including a silent background command holding an `agy` turn open) |
| `AgentUnresponsive` | Outbound write timed out (10 s) or `initialize` / `session/new` / `session/load` timed out |
| `HarnessFailed` | Adapter answered `session/prompt` with `refusal`, or with an error, that doesn't match another reason |
| `CancelIgnored` | Adapter didn't settle `session/prompt` within 45 s of `session/cancel` (or updates didn't stop during an unsolicited-turn cancel) |
| `TranscriptFull` | The session's control events reached 4 MiB |
| `TranscriptStoreFull` | The [room for all transcripts](storage.md#a-full-store) ran out |
| `ProviderLimit`, `ProviderUnavailable` | A usage limit or an outage of the model provider stopped the turn |
| `RelayLost` | Proxy-server or guest-proxy tunnel broke and didn't resume within 30 s, or a write to standard input failed with it. It applies only without a prior protocol error or adapter exit |
| `SessionOwnerLost` | Server restarted or another server took over the owner lease mid-turn |
| `HarnessRefusedSetting` | Adapter rejected mode, model, or effort before the first prompt |

Each reason also sets the end state of a running turn. With `AdapterExited`, `RelayLost`, `SessionOwnerLost`, `CancelIgnored`, `ProviderLimit`, or `ProviderUnavailable`, the turn is `Interrupted`. With `ProtocolOversize`, `ProtocolError`, `AgentStalled`, `AgentUnresponsive`, `TranscriptFull`, `TranscriptStoreFull`, or `HarnessFailed`, it's `Failed`. Its message [follows the turn](turns-and-messages.md#message-states).

**A provider's limit or outage isn't `HarnessFailed`.** When the LLM gateway saw the turn's last model request refused for a usage limit, or couldn't reach the provider, the turn ends for that cause, whatever the adapter answers, and also without an answer. The task or conversation keeps its `Queued` messages and [goes on in a new launch](../../../../../requirements/server/agent-goes-on.yaml), without counting against `interruptionLimit`. Nobody has tried how each harness reports such a turn over ACP.

**A broken tunnel isn't `AgentUnresponsive`.** When a write passes 10 s, the session owner first checks that the tunnel to the guest still answers, and applies the 30 s rule of `RelayLost` if the check fails. That rule also applies to a tunnel that breaks while a write is open, and it keeps waiting messages.
