---
type: Architecture
title: Agent execution on other hosts
description: Design for the first remote Claude run through afakt-server, embedded Temporal, SSH reverse forwards, and named Mac workers.
x-afakt-id: 01mapzqykyfgzama3taej6nrgb
x-afakt-architecture-status: draft
generated:
  by: antigravity/gemini
  at: "2026-12-25T16:15:00Z"
tags: [afakt, workloads, architecture]
sidebar: {label: Remote agents, order: 27}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Agent execution on other hosts

This draft describes the first design for remote agent execution. A person on the server computer sends a prompt to a worker on another Mac. That worker runs Claude Code inside a fresh virtual machine and returns the answer. One server and one provider sign-in serve two or more workers, using one explicit Temporal task queue per worker.

**The remote execution code doesn't exist on `main` yet.** Today, `afakt-server` serves probes, webhooks, secrets, and large language model (LLM) profiles. `afakt-worker` only serves health checks. `afakt worker start` still runs inside `afakt`. `afakt workload run --local` runs only on macOS. Each section below distinguishes what exists on `main` from what this draft proposes. This milestone covers only part of [tbhb-dev/afakt#38](https://github.com/tbhb-dev/afakt/issues/38), and that epic remains open.

## The command and its output

In this design, a person on the server computer sends one request per run over the server's Unix socket. The request targets a named worker computer such as `alpha` or `beta`. Both workers share the same `afakt-server` and the same stored Claude Code sign-in.

The shell helper below calls the two planned API routes (neither route exists on `main` yet):

```sh
run_agent() (
  set -eu
  body=$(jq -cn --arg worker "$1" --arg prompt "$2" \
    --arg digest "$AGENT_IMAGE_DIGEST" \
    '{worker:$worker,harness:"claude",llm_profile:"claude-code:primary",
      image_digest:$digest,prompt:$prompt}')

  accepted=$(curl -fsS --unix-socket "$API_SOCKET" \
    -H 'Content-Type: application/json' -d "$body" \
    http://afakt/api/v1/agent-launch-requests)
  id=$(printf '%s' "$accepted" | jq -er .launch_id)

  while true; do
    result=$(curl -fsS --unix-socket "$API_SOCKET" \
      "http://afakt/api/v1/agent-launches/$id/result")
    case $(printf '%s' "$result" | jq -r .outcome) in
      running) continue ;;
      *) printf '%s\n' "$result" | jq -a .; break ;;
    esac
  done
)

run_agent alpha 'Reply with exactly READY-A'
run_agent beta  'Reply with exactly READY-B'
```

Output and behavior:

- Each `POST` accepts the request with HTTP `202` and a `launch_id` shaped like `agent_launch_…`. It also sets a `Location` header pointing to `/api/v1/agent-launches/{id}/result`.
- While the run executes on the selected Mac, each `GET` waits up to two seconds and returns HTTP `202` with `{"launch_id":"…","outcome":"running"}`.
- Once the run finishes, `GET` returns HTTP `200` with JSON containing `launch_id`, `worker`, `workload_id`, `outcome`, `exit_code` (or `null` if unknown), `stdout`, `stderr`, and `reason` (empty on success).
- Each call produces distinct launch and workload IDs and runs on `alpha` or `beta`. It sends model requests through the server's gateway and removes its virtual machine automatically afterward.
- `jq -a .` escapes model output to American Standard Code for Information Interchange (ASCII) when printed to a terminal.
- Repeating a `POST` starts a new run. Repeating a `GET` reads the existing workflow's state.

This first version doesn't add a new `afakt` command-line tool subcommand.

## Path of one run

![A caller sends a launch request over the server's Unix socket to afakt-server. After checking the caller's user ID, request schema, and profile readiness, afakt-server starts AgentLauncher on the worker's queue in built-in Temporal and returns 202. The selected afakt-worker polls that queue and runs RunHarness once to start afakt-workload in attached mode with automatic removal. Inside the workload guest, Claude Code sends model requests through the forwarded link.sock to the server's LLM gateway, which swaps in the credential and calls the model provider. Bounded output, exit status, and cleanup confirmation return through the activity and workflow results to the caller's result poll.](./remote-agent-path.d2)

The steps below describe the draft design. They don't exist on `main` yet except where noted.

1. **Submit the request.** The caller sends `POST /api/v1/agent-launch-requests` with five required fields: `worker`, `harness`, `llm_profile`, `image_digest`, and `prompt`. `afakt-server` enforces the same-user Unix peer check by user ID that already protects secrets and profiles. It also caps the body at 64 KiB and rejects unknown fields, duplicate keys, and invalid UTF-8.
2. **Check the payload and profile.** The planned `AgentLaunch` contract checks the worker name (`^[a-z][a-z0-9-]{0,62}$`), harness (`claude`), profile reference (a `claude-code` profile), lowercase SHA-256 `image_digest`, and UTF-8 `prompt` (1 byte to 4 KiB, not blank, without NUL bytes or a leading `-`). Using the existing profile service, the server checks that the profile exists and is `ready`, extending the HTTP write deadline for keychain lookups as profile views already do.
3. **Call Temporal.** The server generates a canonical `agent_launch` TypeID and calls `ExecuteWorkflow` on its existing Temporal client (already initialized in `internal/bootstrap/server/temporal.go`). It starts workflow `AgentLauncher` with workflow ID `agent-launch/<id>` on queue `agents/<worker>`, with an eight-minute execution timeout, duplicate-ID rejection, and no retries. Before calling Temporal, it sets the `Location: /api/v1/agent-launches/{id}/result` header so that even a `503 temporal-unavailable` response tells the caller which launch ID may have started.
4. **Poll the queue.** On the target Mac, the standalone `afakt-worker` (started with `--name`, `--temporal-address`, and `--temporal-namespace`) connects to the forwarded Temporal frontend and polls only `agents/<name>`. Workers on other Macs poll their own queues and never pick up this run.
5. **Run the harness once.** `AgentLauncher` schedules one activity, `RunHarness`, on its own queue with one attempt (no activity retries), a six-minute start-to-close timeout, a seven-minute schedule-to-close timeout, and a 60-second heartbeat timeout. The activity checks the payload again and confirms that `worker` matches its own name. It heartbeats every ten seconds while giving the runner a five-minute working deadline.
6. **Launch the workload.** Through a new context-controlled entry point planned for `internal/bootstrap/localworkload`, the worker starts `afakt-workload` (with automatic removal enabled) using the pinned image `ghcr.io/tbhb-dev/afakt-workload-agents@<digest>` and command arguments `["claude", "-p", prompt]`. It skips any shell, host harness, terminal, repository copy, or extra environment variables.
7. **Forward model requests.** Inside the guest, Claude Code sends requests to `llm.afakt.internal` with a placeholder token. The existing supervisor model proxy (`internal/bootstrap/workload`) sends `message/http` over HTTP/2 to the worker's forwarded `link.sock`, which reaches the server's LLM gateway (`internal/app/llmgateway`). The gateway swaps in the real credential from the server's keychain and streams the provider response back unchanged.
8. **Capture output and remove the VM.** The activity captures at most 256 KiB of `stdout` and 16 KiB of `stderr` (measured before JSON encoding), retaining one extra byte to detect overflow and draining the rest. On completion or cancellation, it interrupts streams and stops the workload. It joins output reads and closes the lifetime pipe. Next, it removes the VM under a fresh bounded context.
9. **Return the result.** `RunHarness` returns the `AgentResult` struct directly as its activity result, which `AgentLauncher` returns as its workflow result. Only a confirmed exit code `0`, complete output within limits, and confirmed VM removal produce `succeeded`.
10. **Poll for the answer.** The caller sends `GET /api/v1/agent-launches/{id}/result`. The server checks the same-user Unix peer guard and the `agent_launch` ID. It then calls `GetWorkflow(...).Get` with a two-second wait (below the HTTP server's default five-second write timeout). A client disconnect or expired two-second wait doesn't cancel the workflow. If the workflow ended without returning an `AgentResult`, the server still returns `200` with `exit_code: null` and either `timed-out` (workflow or start/schedule timeout) or `lost` (missed heartbeat or other failure).

### Planned contract summary

| Boundary | Planned contract (not yet on `main`) |
| --- | --- |
| Worker flags | `afakt worker start --name NAME --temporal-address 127.0.0.1:17233 --temporal-namespace NS` (also on `afakt-worker`). Omitting `--name` keeps probe-only behavior. |
| Placement | Queue `agents/<name>`. Worker name matches `^[a-z][a-z0-9-]{0,62}$`. Each computer uses one unique name. |
| Submission | `POST /api/v1/agent-launch-requests` (64 KiB body cap, five required fields, rejecting unknown fields and duplicate keys). Returns `202` with `launch_id` and `Location`. |
| Result | `GET /api/v1/agent-launches/{id}/result` (waits up to 2 s). Returns `202` `running`, or `200` with final fields. |
| Error codes | Existing: `400 invalid-request`, `403 not-allowed`, `404 profile-not-found`, `413 request-too-large`. New: `404 launch-not-found`, `422 profile-not-ready`, `503 temporal-unavailable`. |
| Input limits | Prompt: UTF-8, 1 B to 4 KiB, not blank, without NUL bytes or a leading `-`. Digest: `sha256:` plus 64 lowercase hex digits. |
| Output limits | `stdout` up to 256 KiB and `stderr` up to 16 KiB (pre-JSON). Excess drains and ends `failed` with reason `output-too-large`. |
| Deadlines | Working deadline 5 min. Activity start-to-close 6 min. Schedule-to-close 7 min. Workflow execution 8 min. Heartbeat every 10 s with 60 s expiry. |
| Retries | One activity attempt and zero workflow retries. Callers shouldn't resubmit an ambiguous `POST` automatically. |
| Outcomes | Reuses the vocabulary from `internal/domain/agentrun` (already on `main`): `succeeded`, `failed`, `timed-out`, `lost`. |

## Computers and connections

![The server Mac runs afakt-server (Unix API socket, built-in Temporal on loopback, LLM gateway on link.sock, profile database), holds the provider sign-in in the macOS keychain, and opens outbound SSH sessions to each worker Mac. Each worker Mac (alpha and beta) runs OpenSSH daemon, terminates two reverse forwards (loopback port 17233 for Temporal and a private mode 0700 link.sock), runs afakt-worker and afakt-workload with a vz VM, and keeps a local verified blob cache. Only the server Mac calls the model provider over HTTPS.](./remote-agent-hosts.d2)

### Server computer on macOS

Runs `afakt-server` as the operator's user (needed for the macOS keychain and same-user database lock). It holds:

- The API Unix socket (checked by peer user ID on sensitive routes).
- The profile database and macOS keychain containing the provider sign-in.
- The built-in loopback, in-memory Temporal server (already in `internal/adapter/outbound/temporalserver/server.go`), which logs its address as `temporal` and its generated namespace as `namespace` at startup.
- The LLM gateway listening on `$HOME/Library/Application Support/dev.afakt/run/link.sock` (unless `AFAKT_STORAGE_ASSETS` moves it), already in `internal/bootstrap/server/models.go`.
- Outbound OpenSSH sessions to each worker computer, run as the server user.

The server never links VM drivers or starts a worker process.

### Worker computers on macOS

This first design uses Apple Silicon Macs (`alpha` and `beta`), because only macOS has a working production workload supervisor (`internal/bootstrap/localworkload/local_darwin.go` and `internal/adapter/outbound/vmprovider`). Each worker computer needs:

- `afakt-worker` and the signed `afakt-workload` binary. When a person runs `afakt worker` or `afakt worker start`, the planned handoff launches the standalone `afakt-worker` executable so `afakt` doesn't need to link the Temporal SDK (`//cmd/afakt:deps_test` forbids it).
- A unique worker name (`alpha`, `beta`). Sharing a name across workers causes them to compete for the same queue's runs.
- A private, user-owned socket directory at `$HOME/Library/Application Support/dev.afakt/run` with mode `0700` (unless `AFAKT_STORAGE_ASSETS` moves it). Only `afakt-server` creates that directory automatically, so a worker Mac without its own server needs it created manually.
- The agent image pre-populated in the verified blob cache at `$HOME/Library/Caches/dev.afakt/blobs` (each file named by its hex SHA-256 digest: index if present, arm64 manifest, config, and layers). `internal/adapter/outbound/vmimage/cache.go` already supports offline reconstruction from cached digests. The operator copies private image blobs over the trusted connection from a source that verified the digest. Registry credentials remain on the server.
- No provider sign-in and no keychain entry for models.

Before running a timed launch on a new worker Mac, a person can check the cached image offline with `afakt workload run --local --rm --image ghcr.io/tbhb-dev/afakt-workload-agents@DIGEST -- claude --version` so that the VM image downloads before the five-minute deadline.

### Network links

From the server Mac, run as the server's user and log in as the worker's user:

```sh
ssh -N -o ExitOnForwardFailure=yes \
  -R "127.0.0.1:17233:$TEMPORAL_FRONTEND" \
  -R "$WORKER_LINK:$SERVER_LINK" \
  "$WORKER"
```

- `$TEMPORAL_FRONTEND` is the loopback address logged as `temporal` by `afakt-server`.
- `$SERVER_LINK` and `$WORKER_LINK` are the absolute `link.sock` paths on each Mac.
- Remote TCP forwarding binds only to loopback (`127.0.0.1:17233`), and the worker's SSH daemon must permit stream-local (Unix socket) forwarding.
- OpenSSH doesn't remove a stale Unix socket file before binding `-R`, so remove any leftover `link.sock` on the worker before reconnecting.
- A worker on the server's own Mac doesn't need an SSH forward.
- Because the built-in Temporal generates a new address and namespace on every server restart, the operator restarts both the SSH forwards and the workers whenever `afakt-server` restarts.

The operator doesn't forward the server's general API socket, and the LLM gateway listens on a Unix socket rather than TCP.

## Keeping the sign-in on the server

Today's secure secret store requires macOS with cgo, a locked database file, and the user's login keychain. Linux servers and PostgreSQL deployments don't provide a matching store yet, so keeping the credential on the server Mac is both the security goal and an operational requirement.

During a remote run:

1. The launch payload, Temporal history, and worker configuration carry only the **profile reference** (for example, `claude-code:primary`).
2. Inside the guest, `internal/bootstrap/workload` configures Claude Code with `ANTHROPIC_BASE_URL=https://llm.afakt.internal`, a placeholder `CLAUDE_CODE_OAUTH_TOKEN`, and the workload CA certificate (already on `main`).
3. The supervisor sends the wrapped `message/http` request over HTTP/2 to the worker's forwarded `link.sock`.
4. OpenSSH carries that byte stream inside the encrypted SSH session to `link.sock` on the server Mac.
5. On the server Mac, `internal/adapter/inbound/supervisorlink` checks the peer user ID (the local SSH client). `internal/app/llmgateway` resolves the profile and replaces the placeholder with the keychain credential before calling the model provider over HTTPS.
6. The gateway streams the provider's response back unchanged. It doesn't scan provider responses, so this design can't prevent a provider from echoing a credential back.

All model traffic uses the existing OpenSSH session and the existing Unix gateway protocol, keeping provider tokens out of workflow input, logs, errors, and worker machines.

### Trust boundary limitation

Unix checks of the peer's user ID still run on both Macs, but they authenticate only the local OpenSSH processes. Trust across the host boundary comes from SSH and the operator's control of both accounts. This means:

- The worker user account can reach the server's LLM gateway and use every profile configured on that server, not only the launch's own profile.
- The built-in Temporal frontend has no authentication ([tbhb-dev/afakt#1391](https://github.com/tbhb-dev/afakt/issues/1391)), so any account on either Mac can start workflows or read prompts and bounded answers in Temporal history.
- Prompts also appear in the private workload specification and guest process arguments. Bounded answers appear in Temporal history and worker memory.
- Guest egress restrictions remain unchanged. The guest has no network device and can't reach SSH or the server API directly.

Only use computers whose local accounts you trust. A planned enrollment and certificate design narrows this authority to per-worker and per-launch identities.

## When something breaks

Fault pages referenced below live in `docs/src/content/docs/knowledge/engineering/faults/`. The planned fault pages listed here don't exist yet and come with the code changes.

| Where | Failure | Behavior in this design | Fault coverage |
| --- | --- | --- | --- |
| Worker | Worker not started, wrong name, or stopped | No fallback to another worker. The other worker remains idle. While Temporal stays up, the workflow ends `timed-out` within eight minutes. | Planned: `remote-worker-unavailable`. |
| Worker | Worker crashes or host reboots | The supervisor's lifetime pipe handles worker exit. Failures during startup may leave files. A lost activity heartbeat expires in 60 s and ends the run `lost` with no automatic retry. | [run-client-disconnects](../../faults/run-client-disconnects.md), [create-interrupted](../../faults/create-interrupted.md), [supervisor-crash](../../faults/supervisor-crash.md). |
| Worker | Image missing/damaged, disk full, or VM boot fails | Fails with `failed` and a stable kebab-case reason. Claude Code never starts. | [cached-image-damaged](../../faults/cached-image-damaged.md), [image-registry-unreachable](../../faults/image-registry-unreachable.md), [mac-disk-full](../../faults/mac-disk-full.md), [guest-boot-fails](../../faults/guest-boot-fails.md), [virtualization-unavailable](../../faults/virtualization-unavailable.md). |
| Worker | Output breaks, exceeds caps, or VM removal fails | Excess output drains and ends `failed` (`output-too-large`). Uncertain exit ends `lost`. Unconfirmed cleanup ends `failed` with the `workload_id` when known. | [main-output-stream-breaks](../../faults/main-output-stream-breaks.md), [run-output-blocked](../../faults/run-output-blocked.md), [workload-left-running](../../faults/workload-left-running.md). Planned: `agent-result-incomplete`. |
| Connection | SSH forward drops or `link.sock` is missing | Model requests fail with existing gateway diagnostics. A stale `link.sock` on the worker blocks SSH from rebinding until removed. A bad Temporal forward fails worker startup. | [model-socket-missing](../../faults/model-socket-missing.md) (to extend), [server-away-during-request](../../faults/server-away-during-request.md). |
| Connection | Lost acknowledgement on `POST` | Submission returns `503 temporal-unavailable` with the `Location` header and launch ID, noting the run may have started. It never resubmits automatically. | Planned: `remote-worker-unavailable`. |
| Server | Built-in Temporal can't start or server restarts | Server fails to start or loses all in-memory Temporal histories. Missing histories return `404 launch-not-found`. Existing workers must restart against the new address and namespace. | [the built-in Temporal can't start](../../faults/built-in-temporal-cannot-start.md), [service-down-at-start](../../faults/service-down-at-start.md), [server-crash](../../faults/server-crash.md). Planned: `agent-result-lost`. |
| Server | Keychain locked, profile not ready, or provider fails | Profile refusal (`404` or `422`) happens before workflow dispatch and doesn't start work. Runtime keychain or provider errors return through existing gateway paths. | [keychain-locked](../../faults/keychain-locked.md), [provider-refuses-secret](../../faults/provider-refuses-secret.md), [provider-unreachable](../../faults/provider-unreachable.md), [usage-limit-reached](../../faults/usage-limit-reached.md). |
| Person's terminal | `curl` exits, Ctrl-C, or two-second `GET` wait expires | Doesn't cancel the workflow. The worker finishes the run, and repeating `GET /api/v1/agent-launches/{id}/result` retrieves the result while the server keeps running. | [run-client-disconnects](../../faults/run-client-disconnects.md) (local contrast). |

Diagnostics, HTTP error bodies, and logs never quote the prompt or raw SDK/store error text.

## Deferred features

This design doesn't require a new infrastructure service, database table, authentication protocol, or image builder for the first remote run.

| Left out | What it needs later |
| --- | --- |
| Linux and Windows worker hosts | Linux already has a `cloud-hypervisor` driver (`internal/adapter/outbound/cloudhypervisor`) and confined launcher, but `vmprovider` and `localworkload` still reject production runs outside macOS. Enabling Linux requires moving the supervisor lifecycle to shared code and replacing Darwin-specific cloning, then wiring the driver on a host with Landlock ABI 8. Windows needs its privileged Host Compute Service (HCS) helper service (`afakt-vm-service`) and proxy sandbox. See [Windows virtual machines](windows-vmm.md). |
| Workers that enroll themselves | Production HTTP routes for enrollment, single-use short-lived grants, a certificate authority issuing SPIFFE X.509 certificates, permanent enrollment keys with renewal, and database-backed queue assignment. The SQL `workers` table exists in migrations today, but has no production handlers. |
| Runs that continue across a restart | Persistent Temporal storage instead of the in-memory embedded server. Launch, event, and outbox database tables. Supervisor adoption across worker restarts (vz runs inside `afakt-workload` today. A supervisor crash ends the workload). Workspace retention beyond one-shot removal. |
| More than one server | PostgreSQL with safe failover that preserves epochs and fences, a shared Temporal cluster, a NATS JetStream cluster, per-server intermediate certificates, a TCP passthrough link balancer, and a shared secret store instead of one Mac's keychain. |
| Other features for `#38` and later | Repository copies, retained workspaces, drafts, session continuation, warm pools, Codex and other harnesses, streaming logs, interactive sessions, automatic placement, image pulls from remote workers, and UI views. |

## Decisions and alternatives considered

| Decision | Alternatives considered | Why they lost |
| --- | --- | --- |
| Explicit Temporal task queue per named worker (`agents/<name>`) | Database-backed worker table with enrollment and automatic scheduler | Adds enrollment APIs, certificate lifecycle, and dispatcher logic not needed to target two known Macs. The SQL `workers` table exists, but no handler uses it. |
| Existing OpenSSH reverse forwards for Temporal and `link.sock` | New Transport Layer Security (TLS) listener, custom tunnel protocol, or forwarding the full API / opening the gateway on TCP | Custom networking and authentication add extra code and attack surface. Forwarding the full API or exposing TCP widens access unnecessarily. OpenSSH already encrypts, authenticates accounts, and forwards both TCP and Unix sockets. |
| Apple Silicon Mac workers only in this version | Completing Linux `cloud-hypervisor` or Windows HCS supervision first | Linux has a VM driver but lacks shared production supervisor wiring and Landlock ABI 8 in older environments. Windows still lacks its privileged VM service. Reusing the working macOS `vz` path reaches a real remote VM fastest. |
| Embedded in-memory Temporal with bounded result payloads | New database launch tables, NATS event stream, or object store for short answers | One bounded answer (256 KiB `stdout`, 16 KiB `stderr`) fits directly in Temporal history without adding tables, object storage, or cleanup jobs. Durability across server restarts waits for persistent Temporal. |
| Launch standalone `afakt-worker` from `afakt worker` and `afakt worker start` | Keep worker in-process and import the Temporal SDK into `afakt` | `//cmd/afakt:deps_test` forbids linking Temporal into the command-line tool binary so everyday commands avoid loading it. |
| One-shot attached VM with automatic removal | Persistent workloads, `WorkloadCreate` lifecycle, or warm VM pools | `WorkloadCreate` models long-lived resources without harness execution. Attached one-shot execution with a service-controlled context reuses the existing macOS launcher while avoiding stale VM leaks and hot-attach issues on macOS. |
| Keep provider sign-in on the server Mac via forwarded `link.sock` | Copy keychain entries, pass provider tokens in workflow input, or sign in separately on each worker | Violates the no-credentials-in-guests rule and spreads long-lived sign-ins across hosts. Linux and PostgreSQL also lack a matching secure store today. |
| Check profile readiness before dispatch, turn off retries, and return `Location` on `503` | Submit without checking the profile, turn on automatic retries, or omit launch ID on ambiguous errors | Checking the profile avoids pointless VM boots. Automatic retries can run a prompt twice or mask failures. Returning `Location` lets callers inspect whether an unacknowledged launch actually started. |
| Reuse `internal/domain/agentrun` outcome vocabulary only | Reuse its full repository-copy request struct | `internal/domain/agentrun` (added for local repository-backed runs) requires local repository copy fields that remote prompt-only runs don't use. Reusing its outcome names keeps vocabulary consistent without coupling the contracts. |
