---
type: RFC Page
title: Commands
description: Real command lines, standard output and error, JSON schemas, flags, exit statuses, and Agent Client Protocol behavior for every essential agent command.
x-afakt-id: 01mb7fheqseg4acv5s16ct5h3d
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
tags: [agents, cli]
sidebar: {label: Commands, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Commands

Every command here follows the [human command-line rules](../../../../../rules/design/ux-cli-human.yaml), the [agent command-line rules](../../../../../rules/design/ux-cli-agent.yaml), and the [exit code rules](../../../../../rules/engineering/errors-and-exit-codes.yaml).

## Shared rules

- **Output mode resolution (`ux-cli-agent-001`, `ux-cli-agent-014`).** `af` resolves format once per invocation from explicit flags (`--json`, `--format`, `--plain`), nonempty `AFAKT_OUTPUT`, recognized agent markers (`AI_AGENT`, `CLAUDECODE`, `CLAUDE_CODE_SESSION_ID`, `CODEX_THREAD_ID`, `ANTIGRAVITY_CONVERSATION_ID`), and terminal detection. Structured reads print compact JSON in agent mode. Write acknowledgments print one short plain line unless `--json` asks for JSON.
- **JSON envelope (`ux-cli-agent-008`, `ux-cli-agent-009`).** Every JSON response includes `"schema_version": "v1"`. In JSON mode, errors go to `stderr` as one JSON object with `code`, `message`, `hint` (a runnable next command or empty string), and `exit_code`. In human or plain mode, errors go to `stderr` as `error: <code>: <message>`.
- **IDs: agent ID versus launch ID.** Callers create an agent (a task or conversation), and the server creates launches for that agent. Commands that inspect, read logs, collect output, wait, or attach accept either an `agent_…` ID (targeting its current or newest launch) or a specific `agent_launch_…` ID. `af agent stop` acts on the agent: when given a launch ID, it resolves the parent agent and stops both the active launch and any automatic retry.
- **Retries and safety (`ux-cli-agent-011`, `ux-cli-agent-012`).** Every write command generates a client `Idempotency-Key` and reuses it on retry. Every delete command provides `--dry-run` with zero write effects. Commands that force past a safety check use `--force` (`ux-cli-human-030`).
- **ACP launches (`agent start` and `agent send`).** Sessions driven over the Agent Client Protocol (ACP) have a separate design for session turns, transcripts, and writer leases. Every command below works on both headless tasks and ACP launches, with per-command differences noted inline.

## `af agent run`

Starts a new agent task (`AgentTask`). By default, it streams live sanitized output in the foreground and exits when the launch finishes. With `-d` or `--detach`, it prints only the launch ID and returns as soon as the server accepts the request.

```console
$ af agent run --harness claude --llm-profile claude-code:primary --repo . --ref HEAD -f brief.md
launch: agent_launch_01mb7f0000e008000000000001 (agent_01mb7f0000e008000000000000)
[live sanitized output streams to stdout]
```

```console
$ af agent run -d --harness codex --llm-profile codex:primary --repo . --ref main --label build -p "Fix the failing parser test."
agent_launch_01mb7f0000e008000000000001
```

- **Streams (foreground):** launch ID and progress notices go to `stderr`. The agent's live output goes to `stdout`, and its `stderr` goes to `stderr`. On a terminal, `af` sanitizes control sequences per [`agent-control-sequences`](../../../../../requirements/command-line-tool/agent-commands/agent-control-sequences.yaml).
- **Streams (`-d`):** `stdout` gets only the launch ID (plain) or one JSON object (`--json`). On success, `af` writes nothing to `stderr`.
- **JSON (`-d --json` or `--json` after completion):**

```json
{"schema_version":"v1","agent_id":"agent_01mb7f0000e008000000000000","launch_id":"agent_launch_01mb7f0000e008000000000001","state":"Queued","subscription_id":"sub_01mb7f0000e008000000000002","cursor":"h1:4820"}
```

When foreground `run --json` finishes, the object adds `outcome`, `reason`, `exit_code`, `answer`, and `stderr`.

- **Options:** `-p`/`--prompt TEXT`, `-f`/`--file PATH` (or `-` for stdin), `--profile NAME`, `--harness claude|codex|agy`, `--llm-profile PROVIDER:NAME`, `--image DIGEST`, `--repo PATH_OR_URL`, `--ref COMMIT_OR_REF`, `--model NAME`, `--effort low|medium|high|xhigh|max`, `--timeout DURATION` (default `30m`, up to `6h` for builds), `--cpus N`, `--memory SIZE`, `--worker-selector K=V` (repeatable), `--priority low|normal|urgent`, `--label K=V` (repeatable), `-d`/`--detach`, `--detach-keys KEYS`, `--mode acp|headless`, `--no-subscribe` (skip automatic wake-up subscription), `--json`, `--plain`, `--format`.
- **Agent mode:** `af agent run` still runs in the foreground when `-d` isn't passed. Behavior doesn't change by caller, and only output format and bounds change. In agent mode without `-d`, `af` waits for completion and writes one bounded JSON object to `stdout` without streaming raw logs. Passing `--plain` or `--format human` caps foreground output at 64 KiB with a truncation notice on `stderr` pointing to `af agent logs --offset N ID` (`ux-cli-agent-010`). Agent sessions starting concurrent or long runs pass `-d` and rely on wake-ups or `af agent wait` ([context cost](lifecycle-and-output.md#context-cost-for-an-agent-caller)).
- **ACP behavior:** `--mode acp` (default once ACP merges) lets `af agent send` steer the running task mid-flight.
- **Exit statuses:** `0` (`Succeeded` in foreground, or accepted with `-d`), `1` (any other outcome, admission refusal, or unconfirmed start), `2` (detached via Ctrl+C, detach keys, or detach signal, while the launch keeps running), `4` (authentication required).

## `af agent start` and `af agent send`

`af agent start` creates an `AgentConversation` driven over ACP and returns its agent ID (or attaches interactively when given `--attach`). `af agent send` delivers a steering message to an active ACP launch or queues the next turn on a conversation across Claude Code, Codex, and `agy`.

```console
$ af agent start --profile builder --repo . --ref main
agent_01mb7f0000e008000000000010

$ af agent send agent_01mb7f0000e008000000000010 -p "Stop editing docs and run the unit tests first."
queued message msg_01mb7f0000e008000000000011 for agent_01mb7f0000e008000000000010 (launch agent_launch_01mb7f0000e008000000000012)
```

- **JSON (`send --json`):**

```json
{"schema_version":"v1","agent_id":"agent_01mb7f0000e008000000000010","launch_id":"agent_launch_01mb7f0000e008000000000012","message_id":"msg_01mb7f0000e008000000000011","delivery":"queued-for-next-turn","sender":{"kind":"human","id":"operator"}}
```

- **Options (`send`):** `-p`/`--prompt TEXT`, `-f`/`--file PATH`, `--interrupt` (cancel current ACP turn before delivering), `--wait` (wait for this turn's answer).
- **Headless refusal:** sending a message to a running `Headless` task fails with status `1` and code `headless-not-steerable`, with hint `af agent stop ID`.
- **Exit statuses:** `0` (accepted, or turn succeeded with `--wait`), `1` (refused, unknown ID, or turn failed), `2` (interrupted during `--wait`), `4` (authentication required).

## `af agent result`

Reads the stored final result of an ended launch without changing state.

```sh
af agent result agent_launch_01mb7f0000e008000000000001 >answer.md
```

- **Streams:** on `Succeeded`, `af` writes the final answer to `stdout` and the harness `stderr` to `stderr`. It sanitizes output on a terminal and keeps raw bytes in a pipe. On any non-success outcome (`Failed`, `TimedOut`, `Cancelled`, `Lost`, `Refused`), `af` prints any captured answer and stderr, then writes one error line on `stderr` (`launch-failed`, `launch-timed-out`, `launch-cancelled`, `launch-lost`, or `launch-refused`) stating outcome, reason, whether output is missing, and whether the workload may still run. If still open, `af` writes nothing to `stdout` and prints `error: launch-not-ended: …` on `stderr` with hint `af agent wait ID`.
- **JSON (`--json`):**

```json
{"schema_version":"v1","agent_id":"agent_01mb7f0000e008000000000000","launch_id":"agent_launch_01mb7f0000e008000000000001","worker":"worker-example","workload_id":"workload_01mb7f0000e008000000000003","outcome":"Succeeded","reason":"","exit_code":0,"answer":"Fixed the test.","stderr":"","output_missing":false,"patch":{"size_bytes":4812,"sha256":"..."},"output":{"phase":"Succeeded","results":{"tests":"pass"}}}
```

- **ACP behavior:** for a conversation, `result` prints the newest completed turn's answer (or accepts `--turn MSG_ID`).
- **Exit statuses:** `0` only when outcome is `Succeeded`. `1` covers any other outcome, still-running launches, or unknown IDs ([`agent-exit-status`](../../../../../requirements/command-line-tool/agent-commands/agent-exit-status.yaml)). `2` covers interrupts, and `4` covers auth errors.

## `af agent wait`

Blocks until one or more launches end (or reach `needs-input`). Two or more terminals can wait on the same launch at once, and Ctrl+C ends only `wait` without stopping any agent.

```console
$ af agent wait agent_launch_01mb7f0000e008000000000001 agent_launch_01mb7f0000e008000000000004
agent_launch_01mb7f0000e008000000000001  Succeeded  0  4m12s
agent_launch_01mb7f0000e008000000000004  Failed     1  2m08s  harness-failed
```

```console
$ af agent wait --session "$SESSION" --any --timeout 10m
agent_launch_01mb7f0000e008000000000001  Succeeded  0  4m12s
```

- **Options:** positional `ID...` (one or more agent or launch IDs), or filter flags `--owner`, `--session ID`, `--label K=V`, `--any` (return as soon as the first matching launch ends or needs input instead of waiting for all), `--timeout DURATION`, `--cursor CURSOR` (avoid missing ends before `wait` started).
- **JSON (`--json`):**

```json
{"schema_version":"v1","cursor":"h1:4835","timed_out":false,"results":[{"agent_id":"agent_01mb7f0000e008000000000000","launch_id":"agent_launch_01mb7f0000e008000000000001","state":"Ended","outcome":"Succeeded","reason":"","exit_code":0,"needs_input":false}]}
```

- **ACP behavior:** waits for the active turn to finish or request permission (`needs_input: true`).
- **Exit statuses:** `0` (all waited launches ended `Succeeded`, or the matched launch with `--any` ended `Succeeded`), `1` (any waited launch ended non-`Succeeded`, any waited launch stopped at `needs-input`, `--timeout` expired without recording a fake outcome, or unknown ID), `2` (Ctrl+C prints `af agent wait` hint and leaves agents running), `4` (auth error).
- **Telling `needs-input` apart from failure:** both return exit status `1` within the classes of `errors-and-exit-codes-001` so scripts never continue as if the launch succeeded. In JSON output, a launch needing input has `needs_input: true`, `state: "Running"`, and empty `outcome`, with `stderr` error code `launch-needs-input` and hint `af agent attach ID` (a failed launch has `state: "Ended"`, a non-empty `outcome`, `needs_input: false`, and an error code such as `launch-failed`). In human or plain mode, `stdout` prints `NeedsInput` instead of a terminal outcome and `stderr` prints `error: launch-needs-input: …`.

## `af agent logs`

Prints stored output and transcript lines of a launch, optionally following live output from a byte offset.

```sh
af agent logs -f --tail 100 agent_launch_01mb7f0000e008000000000001
```

- **Options:** `-f`/`--follow` (stream until launch ends), `--offset N` (start at byte offset `N`), `--tail N` (last `N` lines, default 200 in agent mode per `ux-cli-agent-010`, all lines in a human terminal unless bounded), `--max-bytes N` (default `64 KiB` in agent mode, with a footer hint showing `--offset` for the next chunk), `--timestamps` (`-t`), `--stream stdout|stderr|both`, `--raw` (skip terminal control-sequence sanitization when explicitly requested).
- **JSON (`--json`):** with `-f`, emits newline-delimited JSON frames (`schema_version`, `offset`, `stream`, `text`, `truncated`). Without `-f`, emits one JSON object (`schema_version`, `launch_id`, `start_offset`, `next_offset`, `has_more`, `missing_parts`, `entries`).
- **ACP behavior:** streams structured ACP transcript updates (assistant text and tool or permission events) in order from the session stream cursor.
- **Exit statuses:** `0` (logs printed or stream reached launch end), `1` (unknown ID or error), `2` (Ctrl+C during `-f` leaves the agent running), `4` (auth error).

## `af agent attach`

Connects a terminal to a running launch. For a headless launch, `attach` is a live reader (identical to `logs -f` with detach keys). For an ACP launch, `attach` opens the interactive session stream so a person can read live output and answer prompts or send follow-up turns.

```console
$ af agent attach agent_01mb7f0000e008000000000010
Attached to agent_01mb7f0000e008000000000010 (launch agent_launch_01mb7f0000e008000000000012, role: writer). Detach: ctrl-p,ctrl-q.
```

- **Options:** `--no-replay` (skip prior output), `--reader` (read-only on ACP), `--take` (claim writer lease on ACP), `--detach-keys KEYS` (default `ctrl-p,ctrl-q`).
- **Streams:** status notices go to `stderr`, and agent output goes to `stdout`. On detach, `stderr` prints `detached: agent keeps running; reattach with: af agent attach ID`.
- **Exit statuses:** `0` (launch ended `Succeeded` while attached), `1` (launch ended non-`Succeeded`, or error), `2` (detached cleanly via detach keys, Ctrl+C, or detach signal), `4` (auth error).

## `af agent list`

Lists agents and launches, newest first, bounded by default (`ux-cli-agent-010`).

```console
$ af agent list --state running,queued --limit 20
LAUNCH                                   AGENT                                    HARNESS  STATE    REASON  AGE    WORKER
agent_launch_01mb7f0000e008000000000001  agent_01mb7f0000e008000000000000         claude   Running  -       3m12s  worker-example
agent_launch_01mb7f0000e008000000000004  agent_01mb7f0000e008000000000005         codex    Queued   Slot    18s    -
```

- **Options:** `--state queued|running|stopping|ended|unreachable`, `--outcome succeeded|failed|timed-out|cancelled|lost|refused`, `--owner ME_OR_ID`, `--session ID`, `--label K=V` (repeatable), `--agent ID`, `--limit N` (default 20), `--after PAGE_TOKEN`, `--all` (iterate pages). When truncated, human output ends with a footer naming `--limit` or `--after`.
- **JSON (`--json`):** always includes a `cursor` read **before** the rows, enabling lossless recovery after `410 cursor-expired`:

```json
{"schema_version":"v1","cursor":"h1:4835","has_more":false,"items":[{"agent_id":"agent_01mb7f0000e008000000000000","launch_id":"agent_launch_01mb7f0000e008000000000001","harness":"claude","mode":"ACP","llm_profile":"claude-code:primary","state":"Running","outcome":"","reason":"","worker":"worker-example","workload_id":"workload_01mb7f0000e008000000000003","started_by":{"principal":"operator","harness":"claude-code","session_id":"sess_01"},"labels":{"task":"build"}}]}
```

- **Exit statuses:** `0` (success, including empty list), `1` (invalid filter or server error), `4` (auth error).

## `af agent view`

Inspects one agent or launch in full detail (chosen over `get` to match `af workload view`). Never dumps raw prompts or multi-megabyte transcripts. Instead, it shows sizes, digests, and commands to read them.

```console
$ af agent view agent_launch_01mb7f0000e008000000000001
Launch:      agent_launch_01mb7f0000e008000000000001
Agent:       agent_01mb7f0000e008000000000000 (AgentTask)
State:       Ended (Succeeded, exit 0)
Harness:     claude (ACP, claude-code:primary)
Worker:      worker-example (workload_01mb7f0000e008000000000003, instance 1)
Resources:   4 vCPUs, 8GiB, timeout 3h
Started by:  operator (claude-code, session sess_01)
Patch:       4.7 KiB (af agent diff agent_launch_01mb7f0000e008000000000001)
Output:      Succeeded (af agent output agent_launch_01mb7f0000e008000000000001)
```

- **JSON (`--json`):** single object with `schema_version`, full metadata (`ran_with`, `resources`, `worker_last_report_at`, `parent_agent_id`, `child_agent_ids`, `patch`, `workspace_files`, `output`).
- **Exit statuses:** `0` (found), `1` (not found or error), `4` (auth error).

## `af agent stop`

Stops an agent cleanly. Acts on the agent: removes a queued launch from the waiting list, or asks the worker to stop a running workload instance cleanly and marks the agent stopped so no automatic retry starts.

```console
$ af agent stop agent_launch_01mb7f0000e008000000000001
stopped agent_01mb7f0000e008000000000000 (launch agent_launch_01mb7f0000e008000000000001)
```

- **Options:** `--tree` (stop the agent and every open descendant in its tree in one server call), `--wait` (block until the active launch reaches `Ended`), `--reason TEXT` (recorded in audit log).
- **Idempotency:** stopping an agent whose launches already ended exits `0` with a short note on `stderr` (`already ended: Succeeded`).
- **JSON (`--json`):** `{"schema_version":"v1","agent_id":"...","stopped_launches":["..."],"state":"Stopping"}`.
- **Exit statuses:** `0` (stop accepted or already ended), `1` (unknown ID or error), `2` (interrupted during `--wait`), `4` (auth error).

## `af agent diff` and `af agent output`

Hands out commits, patches, `/mnt/workload/output` files, and non-repository workspace archives stored on the server, including work rescued when a launch ended `TimedOut` or `Failed`.

```console
$ af agent diff --stat agent_launch_01mb7f0000e008000000000001
 internal/parser/parse.go      | 14 +++++++-------
 internal/parser/parse_test.go | 22 ++++++++++++++++++++++
 2 files changed, 29 insertions(+), 7 deletions(-)

$ af agent diff agent_launch_01mb7f0000e008000000000001 | git apply --check
```

```console
$ af agent output agent_launch_01mb7f0000e008000000000001 --out ./collected/
wrote 3 files (18.4 KiB) to ./collected/
```

- **`diff` options:** default prints the unified binary patch from the start commit to the final workspace tree (committed checkpoints and uncommitted edits together, per [workspace contents](../../engineering/architecture/workspaces/contents.md#the-patch-in-the-first-part)). `--stat` and `--name-only` summarize the changes. `--commits` exports committed checkpoints as a Git patch series when available without altering the agent's commit history. `--json` returns patch metadata (`size_bytes`, `sha256`, `base_commit`, `nested_repositories`) and a bounded diff summary.
- **`output` options:** `--results` prints `results.json` to `stdout`, and `--out DIR` unpacks `/mnt/workload/output` (or `--workspace-files` unpacks the archive of a non-repository workspace) using afakt's strict unpacking rules (refusing `.git`, absolute links, escaping links, devices, and case collisions).
- **Exit statuses:** `0` (exported or empty diff), `1` (patch/output missing, too large, forbidden archive entry, or launch still running), `4` (auth error).

## `af agent watch`

Reads the server's filtered monotonic event history starting after a cursor.

```console
$ af agent watch --after h1:4820 --session "$SESSION" --follow
{"schema_version":"v1","cursor":"h1:4821","kind":"launch.ended","agent_id":"agent_01...","launch_id":"agent_launch_01...","revision":4,"state":"Ended","outcome":"Succeeded","reason":"","exit_code":0,"needs_input":false}
```

- **Options:** `--after CURSOR`, `--follow` (`-f`), `--owner`, `--session ID`, `--label K=V`, `--kind launch.queued|launch.started|launch.ended|launch.needs_input|launch.unreachable`, `--limit N` (default 100 in one-shot mode), `--ack SUBSCRIPTION_ID` (advance a durable wake-up subscription cursor after reading).
- **Expiry handling:** on HTTP `410 cursor-expired`, `watch` exits `1` with code `cursor-expired` and hint `af agent list --json` (with the same filters) so callers reload state cleanly instead of restarting without notice.
- **Exit statuses:** `0` (one-shot batch returned), `1` (cursor expired or error), `2` (Ctrl+C during `--follow`), `4` (auth error).

## `af agent delete`

Deletes an ended task or conversation along with its launches, prompts, answers, and stored files. Refuses an agent with an open launch (forced deletion of running agents or unreachable workers stays on `afakt`).

```console
$ af agent delete --dry-run agent_01mb7f0000e008000000000000
would delete agent_01mb7f0000e008000000000000 (1 launch, 1 workload, 4.7 KiB stored artifacts)

$ af agent delete agent_01mb7f0000e008000000000000
deleted agent_01mb7f0000e008000000000000
```

- **Options:** `--dry-run` (required by `ux-cli-agent-012`), `--json`. Deleting one named agent doesn't ask for confirmation (`ux-cli-human-024`).
- **Exit statuses:** `0` (deleted or dry-run previewed), `1` (still running, unknown ID, or forbidden to an agent caller), `4` (auth error).

## Exit status summary

Agent commands stay within the shared classes of [`errors-and-exit-codes-001`](../../../../../rules/engineering/errors-and-exit-codes.yaml#errors-and-exit-codes-001). Unlike `af workload exec`, `af agent run` and `af agent result` return `0` or `1` from the server's structured `outcome` instead of passing raw harness exit codes through or using `125`. A harness can exit `0` after an incomplete or empty turn, so the raw `exit_code` appears inside `result`, `view`, and JSON output.

| Exit status | Meaning across `af agent` |
| --- | --- |
| `0` | Success, help, `Succeeded` launch outcome, or already-ended `stop` |
| `1` | Non-`Succeeded` launch outcome, launch waiting at `needs-input` on `wait` (distinguished by `needs_input: true` / `state: "Running"` in JSON and `error: launch-needs-input` on `stderr`), command failure, refused request, `cursor-expired`, or `wait` timeout |
| `2` | Caller interrupted or detached (`SIGINT`, detach keys, or detach signal). The agent keeps running |
| `4` | Missing credentials or HTTP `401` on an authenticated route |
