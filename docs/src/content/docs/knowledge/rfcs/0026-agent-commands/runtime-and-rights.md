---
type: RFC Page
title: Runtime, identity, and rights
description: What workers and the server need for builds, verified caller detection across Claude Code, Codex, and agy, and tree-scoped rights for agents inside workloads.
x-afakt-id: 01mb7fhfz1fagv8bjvcq63kps0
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
tags: [agents, security, workloads]
sidebar: {label: Runtime and rights, order: 4}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Runtime, identity, and rights

## Where builds run

The commands in this RFC can't run real builds until the server and workers gain six capabilities already scoped across existing designs:

| Needed for builds | Gap on `main` today | Owner design or RFC |
| --- | --- | --- |
| More than one workload per worker | Worker runs one slot at a time (`workloads: 1`) | [Workload scheduling](../../engineering/architecture/workloads/scheduling.md#more-than-one-workload-on-a-worker) |
| Configurable CPUs and memory per launch | `launch_run.go` hardcodes `4` virtual CPUs and `6GiB` memory | [Workload scheduling](../../engineering/architecture/workloads/scheduling.md#needs-of-a-workload) and [agent spec](../../engineering/architecture/agents/spec/fields.md) |
| Time limits above 2 hours | `agent/spec/fields.md` caps `timeLimit` at `2h`, while builds need `3h` to `4h` | Raise cap in `agent/spec/fields.md` to `6h` (configurable per profile) |
| Provider account limits and failover | Single `--llm-profile` fails exit 1 at once when exhausted (41 of 63 exit-1 local runs hit usage limits) | [An account at its limit](../../engineering/architecture/agents/execution.md#an-account-at-its-limit) and `AgentProfile.llmProfiles` |
| Synchronous admission checks | Missing worker match, oversize prompts, or bad refs fail late after queuing | [Agent spec refused requests](../../engineering/architecture/agents/spec/fields.md#refused-requests) and `NoWorkerFits` in scheduling. Prompts travel over stdin and the content store, never `argv` |
| Repository checkout, private repos, and toolchain cache | Local repo copy exists. Private repo brokering and a warmed toolchain cache are pending | [Workspace contents](../../engineering/architecture/workspaces/contents.md#the-toolchain-of-a-build) and [RFC 0019](../0019-workload-trust-boundary/index.md) |

## Callers outside a workload

A separate RFC specifies how callers **outside** a workload authenticate on the operator's computer. This RFC designs around it and doesn't redesign it.

What `af agent` needs from that identity layer is two facts:

1. **Who started a launch:** the operator's authenticated principal, with claimed session attributes (`harness`, `model`, `session_id`) stored on the launch row and in the event history.
2. **Who learns of its end:** those same session attributes let `af agent list --session` filter runs and let the wake-up bridge target the calling session.

**Authorization checks ignore claimed session attributes.** On the operator's computer, the server receives the operator's own sign-in for every local session, and the threat model treats the operator's computers and local accounts as trusted. Every outside session acts with the operator's rights and can view, steer, and stop any run. Operations that require a passkey under [RFC 0022](../0022-passkeys-and-oauth/index.md) still require a passkey. The first version works directly over the server's Unix socket on the operator's computer.

### Verified harness attribute detection

`af` detects `harness`, `model`, and `session_id` from what each unaltered harness provides. Each row below records how the check ran:

| Harness | Environment variables in child shell | Hook payload fields (`stdin` JSON) | How `af` reads all three | How this check ran |
| --- | --- | --- | --- | --- |
| **Claude Code** | `CLAUDECODE=1`, `CLAUDE_CODE_SESSION_ID` (provides session ID directly, with no model variable documented for child shells) | `session_id`, `model` on `SessionStart` and `PreToolUse` (documentation only) | Reads `CLAUDECODE` and `CLAUDE_CODE_SESSION_ID` directly for harness and session ID. An optional `SessionStart` hook exports `model` into `$CLAUDE_ENV_FILE` (`AFAKT_CALLER_MODEL`, documentation only) | `CLAUDECODE` checked in `internal/platform/cli/output.go`. `CLAUDE_CODE_SESSION_ID` observed directly in a Claude Code 2.1.358 shell tool's environment and confirmed in Claude Code documentation (`code.claude.com`). Absence of a model variable, hook payload fields, and `$CLAUDE_ENV_FILE` read in Claude Code documentation (`code.claude.com`, documentation only) |
| **Codex** | `CODEX_THREAD_ID` (provides thread and session ID directly, with no model variable documented for child shells) | `session_id`, `model` on `SessionStart` and tool hooks (documentation only) | Reads `CODEX_THREAD_ID` directly for harness and session ID. An optional `SessionStart` hook exports `AFAKT_CALLER_MODEL` (documentation only) | `CODEX_THREAD_ID` checked in `internal/platform/cli/output.go` and `codex queue --help` (`codex-cli 0.180.0` on the operator's computer, `0.171.0` on a Linux agent computer). Absence of a model variable and hook payload fields read in Codex documentation (`developers.openai.com`, documentation only) |
| **Antigravity (`agy`)** | `ANTIGRAVITY_CONVERSATION_ID`, `ANTIGRAVITY_AGENT`, `ANTIGRAVITY_APP_DATA_DIR` (all set, with no `ANTIGRAVITY_MODEL` variable) | `conversationId`, `modelName` (`camelCase`) in `hooks.json` (`SessionStart`, `PreToolUse`, documentation only) | Reads `ANTIGRAVITY_CONVERSATION_ID` directly for harness and session ID. An optional `SessionStart` hook records `modelName` (documentation only) | Environment variables and absence of `ANTIGRAVITY_MODEL` checked directly inside a running `agy` 1.6.7 shell via `env`. Hook payload fields read in `agy`'s built-in `hooks.md` documentation (documentation only) |

When a hook isn't installed, `af` still sends the detected `harness` and `session_id` for all three harnesses and leaves `model` empty rather than guessing.

## Callers inside a workload

Calling `af` from inside a workload requires **[RFC 0023](../0023-spiffe-identities/changes-and-plan.md#steps), step 4** (`afaktAPI` credential entry, `api` JSON Web Token (JWT) SVID audience, and server route caller-kind checks). Without in-workload API access, the first version of `af agent` still covers operator and outside-session runs. **No route may bypass RFC 0023 step 4** to let a workload call the API beforehand.

![Inside the parent workload guest on a worker computer, the parent harness and everyday command send an agent request with a placeholder over HTTPS to afakt-workload-proxy inside the proxy sandbox. The proxy replaces the placeholder with an API JWT-SVID and sends the request over HTTPS to the REST API on afakt-server. The REST API passes caller kind workload and the bound launch ID to profile intersection and tree checks, which read parent rights and tree counts and write the child launch in the server database, then emit a worker reservation for the child workload.](./rights-and-tree.d2)

Once RFC 0023 step 4 merges, every request with caller kind `workload` obeys these rules:

- **Profile allowlist and server-side intersection.** A parent's `AgentProfile` lists the child profiles it may start (`allowedChildProfiles`). When a parent starts a child, the server intersects the child profile's rights (LLM profiles, security max, allowed commands, credentials, and workload resource caps) with the parent's own stored rights from [creation](../../engineering/architecture/agents/identity.md#rights-fixed-at-creation). A child never gains a right its parent lacks.
- **Server-written parent and tree isolation.** The server fills `spec.parent` from the caller's bound launch ([from a token to an agent](../0023-spiffe-identities/tokens-and-routes.md#from-a-token-to-an-agent)) and refuses any `parent` field supplied in the request body (`400 invalid-request`). A `workload` caller can view, list, wait on, read logs or output of, steer, and stop **only its own descendants**. Requesting any other agent or launch ID returns `404`, identical to an unknown ID so callers can't probe sibling runs.
- **Whole-tree limits (proposed defaults, open for operator ruling).** Limits count across the entire tree rooted at the top human-started agent:
  - **Max depth:** `3` (root agent -> child -> grandchild -> great-grandchild refused).
  - **Max running children:** `8` open (`Queued`, `Running`, or `Stopping`) descendants at once across the tree.
  - **Max total children:** `32` cumulative descendants created in the tree's lifetime.
  - Exceeding any limit returns `429 tree-limit-exceeded` with the violated limit and current count.
  - **Whole-tree stop:** the operator can end a root agent and every open descendant in one call with `af agent stop --tree ID`.
- **Parent end leaves children running (proposed, open for operator ruling).** When a parent launch ends, its detached children continue running, which lets a short-lived coordinator dispatch work and exit. Tree limits remain tied to the root tree ID.
- **Steering isn't approval.** `af agent send` always records the verified sender (`human` or `agent/ID`) on the message row. Steering from an agent never fulfills a human approval gate, and the server labels every agent message with its agent sender instead of the operator.
- **Human-only routes.** Routes that manage administration, delete agents, force-stop unreachable workloads, or widen a conversation's profile omit `workload` from their allowed caller kinds. When `af` receives `403 human-required`, it prints a plain refusal: `error: human-required: this command requires a person`.

### Workload commands for an agent

An agent inside a workload may call `af workload` to run auxiliary test environments (such as a database or clean build check) under strict bounds:

| Command | Allowed to `workload` caller? | Constraints |
| --- | --- | --- |
| `create`, `list`, `view`, `logs`, `wait`, `stop`, `delete` | Yes, only for workloads this agent created | Images, CPU, memory, and disk sizes must fit the agent's profile caps. The new workload can't receive a credential the parent agent doesn't hold |
| `exec` | Yes, with restriction | Only into the agent's own workloads that have **no agent of their own** (prevents tampering with a child agent's environment) |
| `shell`, `debug`, `attach --take` | **No** (`403 human-required`) | Interactive shells and root debug containers are for people only |

**Evidence rule:** a result or test log produced inside a second workload started by a building agent isn't independent proof for a review or a merge. Workflows and reviewers verify changes in their own independent workloads.

### Threat model citation

An agent that misuses `af` inside a workload is an instance of **R21: brokered credential misused**, recorded in [RFC 0019's threat model](../0019-workload-trust-boundary/threat-model.md#new-threats) and extended to `afaktAPI` in [RFC 0023's threat model](../0023-spiffe-identities/threat-model.md). Its rating is `Medium` severity, `Likely` likelihood, and `High` risk (`engineering/security/threats/` on `main` doesn't yet have R21's standalone page because RFC 0019's code hasn't merged). The controls here (route caller-kind lists `C32`, server-side profile intersection, tree-scoped `404` isolation, and whole-tree caps) bound the damage of a misled or looping agent with an `afaktAPI` token.
