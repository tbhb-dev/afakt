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

Send a prompt from one Mac, choose another Mac to run it, and get Claude Code's answer back. Claude Code runs there in a fresh virtual machine (VM), and your Claude sign-in stays on the first Mac.

**This is a planned design.** Where `main` already has something, the page says so. The design is one part of [tbhb-dev/afakt#38](https://github.com/tbhb-dev/afakt/issues/38), which remains open.

## What you can do

You need:

- A server Mac that runs `afakt-server` with a `ready` large language model (LLM) profile, here `claude-code:primary`.
- One or more Apple Silicon Macs as workers, here `alpha` and `beta`. See [Set up a worker](#set-up-a-worker) and [Network links](#network-links).

On the server Mac, send a prompt to `alpha` with the [helper below](#the-helper):

```sh
run_agent alpha 'Reply with exactly READY-A'
```

The helper prints the server's first answer and the launch's path. At the end, you see this result, with your own IDs:

```json
{
  "launch_id": "agent_launch_01jg0000000000000000000000",
  "worker": "alpha",
  "workload_id": "workload_01jg0000000000000000000001",
  "outcome": "succeeded",
  "exit_code": 0,
  "stdout": "READY-A\n",
  "stderr": "",
  "reason": ""
}
```

By then, afakt has removed the VM. `run_agent beta …` does the same on `beta`, with the same server and sign-in. There's no new `afakt` command.

### The helper

The server's default API socket is `$HOME/Library/Application Support/dev.afakt/run/server.sock`. `main` has neither route.

```sh
API_SOCKET="$HOME/Library/Application Support/dev.afakt/run/server.sock"

run_agent() (
  set -eu
  body=$(jq -cn --arg worker "$1" --arg prompt "$2" \
    --arg digest "$AGENT_IMAGE_DIGEST" \
    '{worker:$worker,harness:"claude",llm_profile:"claude-code:primary",
      image_digest:$digest,prompt:$prompt}')

  # Prints the answer, and keeps the Location header, also from a 503.
  location=$(curl -sS --unix-socket "$API_SOCKET" \
    -H 'Content-Type: application/json' -d "$body" \
    -o /dev/stderr -w '%header{location}' \
    http://afakt/api/v1/agent-launch-requests)
  [ -n "$location" ] || exit 1
  printf '\n%s\n' "$location" >&2

  while true; do
    result=$(curl -fsS --unix-socket "$API_SOCKET" "http://afakt$location")
    [ "$(printf '%s' "$result" | jq -r .outcome)" = running ] || break
  done
  printf '%s\n' "$result" | jq -a .
)
```

- `POST` answers `202` with a `launch_id` and a `Location` header. A `GET` of that path waits up to two seconds, then answers `202` with `outcome` `running`, or `200` with the result. `exit_code` is `null` if unknown.
- A `503 temporal-unavailable` answer to `POST` means that the run may have started. It still has the `Location` header, and the helper asks there. If `curl` stops with an error, run the `GET` again later with the printed path. `404 launch-not-found` means that the server has no record of the run.
- Each `POST` starts a new run under new IDs. If `POST` doesn't get an answer at all, you don't have an ID, and posting again can run the prompt twice.
- `jq -a` prints model output as American Standard Code for Information Interchange (ASCII), so that it can't control your terminal.

## Path of one run

![The curl caller posts a prompt to afakt-server, which checks the caller, the request, and the profile, starts AgentLauncher on agents/alpha in Temporal, and returns 202 with the launch ID. afakt-worker polls that queue and gets RunHarness once, which makes afakt-workload boot a VM that runs Claude Code. Model requests go from the VM through afakt-workload over link.sock to afakt-server. The server puts in the real credential and calls the model provider, and the response returns the same way. Output, exit status, and VM removal go back to Temporal as the result. In a loop until the run has ended, curl asks for the result, and afakt-server waits up to two seconds on Temporal and answers 202 running or 200 with the result.](./remote-agent-path.d2)

1. **Submit.** `afakt-server` admits only its own user, by the peer's user ID on the Unix socket, as it does for secrets and profiles. It checks the body and that the profile is `ready`, with a longer HTTP write deadline for the keychain, as profile views have.
2. **Start the Temporal workflow.** The server makes an `agent_launch` TypeID and sets the `Location` header. Then it starts `AgentLauncher`, ID `agent-launch/<id>`, on the queue `agents/<worker>` through the Temporal client that it already has (`internal/bootstrap/server/temporal.go`).
3. **Poll the queue.** The standalone `afakt-worker` on that Mac polls only `agents/<name>`.
4. **Run once.** `AgentLauncher` schedules one activity, `RunHarness`, on the same queue. It checks the payload again, and that `worker` is its own name.
5. **Launch the workload.** A new cancellable entry point in `internal/bootstrap/localworkload` starts `afakt-workload` with automatic removal, the image `ghcr.io/tbhb-dev/afakt-workload-agents@<digest>`, and the arguments `["claude", "-p", prompt]`. There's no shell, host harness, terminal, repository copy, or extra environment variable.
6. **Forward model requests.** Claude Code calls `llm.afakt.internal` with a placeholder token. The supervisor (`internal/bootstrap/workload`) sends each request as `message/http` over HTTP/2 to the worker's `link.sock`, which SSH forwards to the server's LLM gateway.
7. **Capture and remove.** The activity captures output up to the limits. On completion or cancel, it interrupts the streams and stops the workload. After it joins the output reads, it closes the lifetime pipe and removes the VM under a fresh bounded context.
8. **Return the result.** `RunHarness`'s `AgentResult` is also the workflow's result. A run is `succeeded` only with a confirmed exit code `0`, complete output within the limits, and confirmed VM removal.
9. **Read the answer.** For `GET`, the server checks the peer and the ID, then calls `GetWorkflow(...).Get` for two seconds, below the default write timeout of five. A disconnect doesn't cancel the workflow. If the workflow ended without an `AgentResult`, the answer is `200` with `exit_code: null` and `timed-out` (workflow, start, or schedule timeout) or `lost` (missed heartbeat or other failure).

### Planned contract

| Boundary | Contract |
| --- | --- |
| Worker flags | `afakt worker start --name NAME --temporal-address ADDRESS --temporal-namespace NAMESPACE`, also on `afakt-worker`. Without `--name`, the worker fails at startup. `main` has no `--name`, and it accepts and ignores the two Temporal flags. |
| Placement | Queue `agents/<name>`. Names match `^[a-z][a-z0-9-]{0,62}$`, one per computer. |
| Submission | `POST /api/v1/agent-launch-requests` with the fields `worker`, `harness` (`claude`), `llm_profile` (a `claude-code` profile), `image_digest`, and `prompt`. The server refuses unknown fields, duplicate keys, and invalid UTF-8. |
| Input limits | Body: 64 KiB. Prompt: UTF-8, 1 B to 4 KiB, not blank, without NUL bytes or a leading `-`. Digest: `sha256:` and 64 lowercase hex digits. |
| Result | `GET /api/v1/agent-launches/{id}/result` with `launch_id`, `worker`, `workload_id`, `outcome`, `exit_code`, `stdout`, `stderr`, and `reason`. |
| Errors | On `main`: `400 invalid-request`, `403 not-allowed`, `404 profile-not-found`, `413 request-too-large`. New: `404 launch-not-found`, `422 profile-not-ready`, `503 temporal-unavailable`. |
| Output limits | `stdout` 256 KiB and `stderr` 16 KiB, before JSON encoding. One extra byte detects overflow, which ends `failed` with `output-too-large`. |
| Deadlines | Work: 5 min. Activity start-to-close: 6 min. Schedule-to-close: 7 min. Heartbeat: every 10 s, expiring after 60 s. Workflow: 8 min. |
| Retries | One activity attempt, no workflow retry, and duplicate workflow IDs refused. |
| Outcomes | From `internal/domain/agentrun` on `main`: `succeeded`, `failed`, `timed-out`, `lost`. |

## Computers and connections

![The server Mac opens one SSH session to each of the worker Macs alpha and beta. Each session forwards a port and a socket from the worker to the server Mac: the worker's port 127.0.0.1:17233, which afakt-worker uses, goes to Temporal in afakt-server, and the worker's link.sock, which the VM with Claude Code uses, goes to the LLM gateway in afakt-server. Only the gateway reads the provider sign-in in the server's keychain and calls the model provider over HTTPS.](./remote-agent-hosts.d2)

The server Mac runs `afakt-server` as the operator, because the keychain and the database lock need the same user. It holds the API socket, the profile database, the sign-in in the keychain, the LLM gateway on `link.sock`, and the built-in Temporal, which listens only on loopback and keeps everything in memory. The server never starts a worker or a VM. It links no VM driver today, but [tbhb-dev/afakt#1670](https://github.com/tbhb-dev/afakt/pull/1670) plans to import `internal/bootstrap/localworkload` for image downloads, which brings in the Mac's driver.

### Set up a worker

Workers are Apple Silicon Macs because only macOS has a working production workload supervisor. Each one needs:

- `afakt`, `afakt-worker`, and the signed `afakt-workload`. `afakt worker` is to hand off to `afakt-worker`, because `//cmd/afakt:deps_test` keeps the Temporal SDK out of `afakt`.
- A unique name. Workers that share a name take each other's runs.
- The folder `$HOME/Library/Application Support/dev.afakt/run`, user-owned with mode `0700`. Only `afakt-server` creates it, so make it by hand on a Mac without a server.
- The agent image in its cache (below).
- No provider sign-in and no keychain entry for models.

The agent image is private, and workers don't get a registry token. Download it on the server Mac, then copy the cache over SSH. `main` can't download it on the server yet. This needs tbhb-dev/afakt#1670 and a stored [`github-packages-token`](../secrets/access.md#tokens-for-private-images):

```sh
# On the server Mac. WORKER is user@host.
AGENT_IMAGE_DIGEST=$(curl -fsS --unix-socket "$API_SOCKET" \
  -H 'Content-Type: application/json' -d '{"reference":"TAG_OR_DIGEST"}' \
  http://afakt/api/v1/image-pulls | jq -er .digest)
ssh "$WORKER" 'mkdir -p -m 700 Library/Caches/dev.afakt/blobs'
rsync -a "$HOME/Library/Caches/dev.afakt/blobs/" \
  "$WORKER:Library/Caches/dev.afakt/blobs/"
```

The server checks the image's signature. The worker checks only that each cached file matches its digest, and it doesn't need to sign in for a pinned digest.

Then, on the worker, check the image before the first timed run. `main` has this command:

```sh
afakt workload run --local --rm \
  --image ghcr.io/tbhb-dev/afakt-workload-agents@DIGEST -- claude --version
```

It also downloads the public VM image, `ghcr.io/tbhb-dev/afakt-vm-base-arm64`, at the digest that this build pins (`internal/adapter/outbound/vmimage/images.txt`), so the first run doesn't spend its five minutes on that.

### Network links

On the server Mac, as the server's user, log in as each worker's user:

```sh
ssh -N -o ExitOnForwardFailure=yes \
  -R "127.0.0.1:17233:$TEMPORAL_FRONTEND" \
  -R "$WORKER_LINK:$SERVER_LINK" \
  "$WORKER"
```

- The server logs `$TEMPORAL_FRONTEND` as `temporal`, and the namespace as `namespace`, at startup.
- `$SERVER_LINK` and `$WORKER_LINK` are the absolute `link.sock` paths on each Mac.
- The worker's SSH daemon must allow Unix socket forwarding. OpenSSH doesn't replace a leftover `link.sock`, so remove it before you reconnect.
- A worker on the server Mac doesn't need SSH.

Then start the worker on its Mac, with the logged namespace:

```sh
afakt worker start --name alpha \
  --temporal-address 127.0.0.1:17233 --temporal-namespace NAMESPACE
```

Each server restart makes a new Temporal address and namespace, so restart the forwards and the workers, too.

SSH doesn't forward the API socket, and the gateway stays on a Unix socket, not TCP.

## Keeping the sign-in on the server

Keeping it on the server Mac is a security goal. It's also the only choice today, because afakt's secret store needs a Mac, its login keychain, and a locked database file.

The launch request, the Temporal history, and the worker's configuration carry only the profile's name. The guest gets `ANTHROPIC_BASE_URL=https://llm.afakt.internal`, a placeholder `CLAUDE_CODE_OAUTH_TOKEN`, and the workload's certificate authority, as on `main`. When a request arrives on the server Mac, `internal/adapter/inbound/supervisorlink` checks the peer's user. Only then does `internal/app/llmgateway` swap the placeholder for the keychain credential, and because it passes the response on without changing or scanning it, a provider that echoes a credential back gets through. Tokens stay out of workflow input, logs, errors, and worker Macs.

### Trust boundary limitation

The peer checks authenticate only the local SSH processes. Trust between the Macs comes from SSH and your control of both accounts:

- A worker's user account can use every profile on the server, not only the launch's.
- The built-in Temporal has no authentication ([tbhb-dev/afakt#1391](https://github.com/tbhb-dev/afakt/issues/1391)), so any account on either Mac can start workflows or read prompts and answers in its history.
- Prompts also appear in the private workload specification and the guest's process arguments, and answers in worker memory.
- The guest has no network device and can't reach SSH or the server's API directly.

Use only computers whose local accounts you trust. A planned enrollment and certificate design narrows this to identities per worker and per launch.

## When something breaks

Fault pages without a link come with the code. Diagnostics, error bodies, and logs never quote the prompt or raw SDK or store errors.

| Failure | What happens | Fault pages |
| --- | --- | --- |
| Worker stopped, not started, or misnamed | No other worker takes the run. It ends `timed-out` within eight minutes. | `remote-worker-unavailable` |
| Worker crashes or restarts | The supervisor's lifetime pipe ends the workload, though a failure during startup can leave files. The run ends `lost` after 60 s without a heartbeat. | [run-client-disconnects](../../faults/run-client-disconnects.md), [create-interrupted](../../faults/create-interrupted.md), [supervisor-crash](../../faults/supervisor-crash.md) |
| Image missing or damaged, disk full, or VM doesn't boot | `failed` with a stable reason. Claude Code never starts. | [cached-image-damaged](../../faults/cached-image-damaged.md), [image-registry-unreachable](../../faults/image-registry-unreachable.md), [mac-disk-full](../../faults/mac-disk-full.md), [guest-boot-fails](../../faults/guest-boot-fails.md), [virtualization-unavailable](../../faults/virtualization-unavailable.md) |
| Output breaks or is too large, or VM removal fails | `failed` (`output-too-large`, or unconfirmed cleanup, with the `workload_id` if known), or `lost` if the exit is unknown. | [main-output-stream-breaks](../../faults/main-output-stream-breaks.md), [run-output-blocked](../../faults/run-output-blocked.md), [workload-left-running](../../faults/workload-left-running.md), `agent-result-incomplete` |
| SSH drops or `link.sock` is missing | Model requests fail with the gateway's diagnostics. A leftover socket blocks reconnecting, and with a bad Temporal forward, the worker doesn't start. | [model-socket-missing](../../faults/model-socket-missing.md) (to extend), [server-away-during-request](../../faults/server-away-during-request.md) |
| Answer to `POST` lost in Temporal | `503 temporal-unavailable` with the `Location` header. The server never submits again by itself. | `remote-worker-unavailable` |
| Temporal can't start, or the server restarts | The server doesn't start, or it loses all histories (`404 launch-not-found`). | [built-in Temporal can't start](../../faults/built-in-temporal-cannot-start.md), [service-down-at-start](../../faults/service-down-at-start.md), [server-crash](../../faults/server-crash.md), `agent-result-lost` |
| Keychain locked, profile not ready, or provider fails | A missing or unready profile refuses the `POST` (`404` or `422`). Later errors come back through the gateway. | [keychain-locked](../../faults/keychain-locked.md), [provider-refuses-secret](../../faults/provider-refuses-secret.md), [provider-unreachable](../../faults/provider-unreachable.md), [usage-limit-reached](../../faults/usage-limit-reached.md) |
| `curl` stops | The run goes on, and a later `GET` reads the result. | [run-client-disconnects](../../faults/run-client-disconnects.md) |

## Toward the full launch API

The [planned agent launch](../06-runtime-view.md#agent-launch) keeps this request route and `AgentLauncher`. An agent dispatcher goes between them to record each launch and pick its worker.

More activities join `RunHarness`, and afakt keeps the workload afterward, so that you can read its diff and drafts. [tbhb-dev/afakt#1686](https://github.com/tbhb-dev/afakt/pull/1686) has scripts that start, poll, and stop an agent in such a guest, so launches should reuse them rather than add a second runner. They expect a repository today. A prompt-only launch needs that requirement lifted.

## Deferred features

| Left out | What it needs later |
| --- | --- |
| Linux and Windows workers | Linux has a `cloud-hypervisor` driver and confined launcher, but `vmprovider` and `localworkload` refuse production runs outside macOS. It needs the supervisor lifecycle in shared code, a replacement for Darwin's cloning, and a host with Landlock ABI 8. Windows needs its [privileged VM service](windows-vmm.md) and proxy sandbox. |
| Worker enrollment | HTTP routes, single-use grants, a certificate authority for SPIFFE X.509 certificates, enrollment keys with renewal, and queue assignment from the database. The `workers` table exists, with no handlers. |
| Runs that survive restarts | Persistent Temporal, tables for launches, events, and the outbox, supervisor adoption, and retained workspaces. On a Mac, a supervisor crash still ends its workload. |
| More than one server | PostgreSQL with safe failover that keeps epochs and fences, shared Temporal and NATS JetStream clusters, per-server intermediate certificates, a TCP passthrough link balancer, and a shared secret store. |
| The rest of [tbhb-dev/afakt#38](https://github.com/tbhb-dev/afakt/issues/38), and later | Repository copies, drafts, session continuation, warm pools, Codex and other harnesses, streaming logs, interactive sessions, automatic placement, image pulls from workers, and UI views. |

## Decisions and alternatives considered

| Decision | Alternative, and why it lost |
| --- | --- |
| One Temporal queue per named worker | Enrolled workers and a scheduler: more than two known Macs need. |
| OpenSSH reverse forwards | A new Transport Layer Security (TLS) listener or tunnel adds code and attack surface. Forwarding the API or opening the gateway on TCP widens access. |
| Results in the in-memory Temporal | New tables or an object store: bounded answers fit in workflow history. |
| Standalone `afakt-worker` | A worker inside `afakt` would link Temporal into every command. |
| One-shot attached VM, removed after | `WorkloadCreate` and warm pools model long-lived workloads, with stale VMs to clean up. |
| Sign-in stays on the server Mac | Copying it to workers, or into workflow input, spreads a long-lived credential. |
| No retries | A retry can run a prompt twice. |
| Only the outcome names of `internal/domain/agentrun` | Its request needs a local repository, which a prompt-only run doesn't have. |
