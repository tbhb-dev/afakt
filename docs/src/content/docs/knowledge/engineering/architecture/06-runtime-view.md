---
description: How an agent launch, a model request, a tool call, a session, suspend and resume, a restart, a fault and an upgrade run.
generated:
  - role: generated
    harness: claude-code:2.1.353
    model: anthropic:claude-opus-5-5
    effort: medium
    surface: cli
    session: sha-256-64:6b1619eb031cf87a
    at: "2026-12-20T17:00:41Z"
status: draft
updated: "2026-12-28"
tags: [afakt, architecture]
title: Runtime view
type: Architecture Overview
sidebar: {order: 6}
---

# 6. Runtime view

## Agent launch

![A caller's launch request goes through the API server to the agent dispatcher and agent launcher workflows, whose activities on a worker prepare the workspace, claim a warm guest and run the harness](./launch.d2)

Today, `POST /api/v1/agent-launch-requests` on the server's Unix socket accepts a request for a named worker from the server's own user. After checking the LLM profile, it starts `AgentLauncher` (`agent-launch/<id>`) directly on `agents/<worker>` in Temporal, with no object store, outbox, or agent dispatcher yet. `GET /api/v1/agent-launches/<id>/result` on the same socket reads that workflow's result from Temporal and waits up to two seconds for it. The server stores none of it. The steps below describe the planned design.

1. The caller sends `POST /api/v1/agent-launch-requests`. The API server stores the prompt and inputs in the object store, commits the request and its outbox row in one transaction and starts the agent dispatcher, workflow ID `agent-launch-request/<id>`. It never starts a guest itself.
2. The agent dispatcher checks the work key, the caller's name for the work, and that the account isn't blocked. A project allows one live launch per work key. It creates the launch in `queued` and waits for a slot. Then it picks a worker and finalizes the immutable launch spec. Last, it starts the agent launcher, `agent-launch/<id>`, on that worker's task queue.
3. `PrepareWorkspace` and `ProvisionWorkload` prepare the workspace and its workload, as in [Workspace preparation](#workspace-preparation).
4. `RunHarness` starts the harness in a workload container. It heartbeats every 10 seconds with the state, the log offset, and the turn count. Every byte the harness sends leaves over the hop.
5. `Collect` records whether the workspace changed and checks the declared drafts. `Cleanup` kills anything left in the workload's containers and ends the launch's gateway access. Afterwards the workload is `exited`, and its [auto-suspend delay](workspaces/suspend-and-resume.md#auto-suspend-delay) starts. The launch ends with one outcome: `succeeded`, `failed`, `cancelled`, `timed-out`, `lost` or `refused`.
6. The caller reads the result, the diff, and the drafts. afakt makes any signed commit after the launch, outside the guest.

A launch's state changes commit in one transaction with an agent launch event and an outbox row. A guarded update refuses a change from a state the launch has left.

## Model request

![Model request path from the harness through the guest connection and the model endpoint to the LLM gateway](./model-request.d2)

1. Configure the harness's base URL to point at `llm.afakt.internal`. A DNS stub in the guest returns a synthetic address, and `afakt-guest-agent` captures the connection and opens `CONNECT` on the hop.
2. The [model endpoint](../../terms/model-endpoint.md) ends the harness's Transport Layer Security (TLS) session with a certificate from the [workload certificate authority](../../terms/workload-certificate-authority.md). Its signing key stays in the supervisor. Before sending the request, the proxy checks that the `CONNECT` authority, the TLS server name, and `Host` agree, then sends one `POST /v1/llm/requests` on the supervisor connection with the harness's request as its body.
3. The LLM gateway binds the request to the running launch from the link's SPIFFE Verifiable Identity Document (SVID) and its own records, and writes the request record before it routes. If it can't write the record, nothing goes upstream.
4. Next, the gateway reads the body to its end and checks the account's state, the spend caps and the launch's model.
5. It puts the credential in place of the placeholder and forwards the request with every other byte unchanged. It takes any method and path, but only ever connects to the provider's own host. While the response streams back, compressed or not, the gateway passes on each chunk unchanged as it arrives. afakt doesn't search the response for secrets. After a response that breaks off, the gateway resets the stream, so that no part looks complete. When the response ends, the gateway bills the usage and completes the record.

Ending the launch cuts every stream within a second of the commit, and later requests get `403 launch-not-running`.

## Tool call

1. Harness calls go to `mcp.afakt.internal`, which reaches the Model Context Protocol (MCP) gateway through the workload proxy's tool endpoint in the same way as a model request.
2. At the launch's first MCP request, the gateway lists each allowed upstream with its credential and builds the launch's tool table, and stores its digest. From then on the table can narrow but never widen.
3. For each `tools/call` the gateway maps the exposed name through the tool table and decides again with the agent's creation-time entitlements and the current policy. It writes the intent record before dispatch. With no record, there's no call.
4. A call that needs approval waits for the writer lease holder or the profile's unattended rule. Meanwhile the gateway sends progress so the harness doesn't give up, and answers before the harness's own deadline.
5. Next, it injects the upstream's credential, dispatches and checks the result for echoed credentials. It never retries a call whose upstream may have acted. After a restart, open calls end `interrupted`.

## Session, attach, and takeover

1. `afakt agent start` queues an Agent Client Protocol (ACP) launch, which opens a session. Bytes of the ACP adapter's standard input and output go to the session owner through the guest agent, the hop, `afakt-workload`, and the supervisor link.
2. The session owner is the one ACP client, and it appends each accepted update to the session's capped JetStream stream, fenced by its owner epoch and the stream's expected last sequence.
3. A client attaches over one WebSocket and replays from its cursor, then follows live. One client at a time has the writer lease, and every writer action includes the writer epoch.
4. `afakt agent send` signals the session workflow, which hands messages to the owner in order.
5. If the owner's server stops, the restarted server, or in hosted mode another server, takes the lapsed owner lease at the next owner epoch. That owner records the running turn as `interrupted` and starts a fresh adapter. Then it loads the conversation. It never retries the turn.

## Workspace preparation

1. `PrepareWorkspace` runs before the workflow claims any VM. It resolves the repository and ref to a start commit and [picks a workspace image](workspaces/contents.md#picking-an-image). It then pulls the image into the worker's cache and makes the two blank writable disks. An empty workspace skips the image.
2. `ProvisionWorkload` claims a warm single-use guest, which has had its scratch disk since boot. `afakt-workload` hot-attaches the image without write access and the two disks with write access, then calls `workspace.populate`.
3. The guest checks out the start commit from the image and answers. Only then does the repository's setup script run. Whether a fill may start from an older image and fetch the rest from the forge is an [open question](workspaces/contents.md#open-question).

[Filling](workspaces/contents.md#filling) has the details.

## Suspend and resume

1. After the [auto-suspend delay](workspaces/suspend-and-resume.md#auto-suspend-delay) without a use of the workload (proposed 5 minutes), one guarded update of the server stops new launches and starts. Then the workspace is `suspending`, and the workload `terminating`.
2. Since the end of the workload, the host has its patch and `/output`. At that end, the guest synced and unmounted its disks, and raised the disk generation.
3. Next, the worker packs the workspace and home disks into encrypted chunks with the workspace's data key, and stores them as Open Container Initiative (OCI) artifacts in its cache and the server's registry. Once they're stored, the workspace is `suspended`, and the workload `terminated`.
4. A resume moves the workspace to `resuming` and creates a new workload. A worker gets, checks, and decrypts the disks. It then claims a warm guest for them. After a check of the generation in the guest, the harness continues its session.

[Suspend and resume](workspaces/suspend-and-resume.md) has the details.

## Restarts

- **Worker or server restart.** Workload supervisors keep running. Temporal retries `RunHarness`, which adopts the guest and resumes from the recorded offset. For a headless launch it raises the session's owner epoch. The old attempt's appends fail.
- **What doesn't survive.** If the worker can't adopt a guest, the launch ends `lost` `guest-lost`. On vz the VM runs inside `afakt-workload`, so a supervisor crash there ends the launch `lost`. On another provider the guest can keep running after its supervisor stops. Whether a new supervisor can re-key that guest is open.
- **Guest agent restart.** s6 restarts `afakt-guest-agent`. The workload's containers, their tasks and the pinned eBPF hooks survive, and the guest redials the hop. A dropped tunnel replays its task log from the last offset.

## Fault, response, and alarm

1. The code that runs into a fault reports it, or a [detector](fdir/detectors.md) finds it. The system that handles the fault tries to fix it, and the [fault manager](fdir/index.md) responds if it affects others. Both of these are proposals.
2. If that fails or can't apply, `RaiseAlarm` opens or updates the alarm occurrence for its subject in one transaction and starts `RespondToAlarm`.
3. The first responder in the alarm's chain takes a turn. An agent responder launches with the alarm's procedure as its skill and acts within its authority levels.
4. A responder that declines, fails verification, runs out of time or needs more authority passes the alarm to the next responder. The chain ends with the operator. The detector clears an occurrence. A responder can't.

Quarantine is the strongest automatic response. It records a latch outside the guest and pauses the VM. Next, it refuses new connections and cancels upstream calls. After that, it revokes the launch's authority and closes the session. Last, it snapshots the VM and destroys it or holds it.

## Upgrade

1. `afakt self-update`, or the server for its workers, downloads a release. It verifies the signature and digest. Then it swaps the binary by rename.
2. On a reload signal the new process inherits the listening sockets. The old one drains, hands over the list of guests to adopt and exits. On macOS and Linux, clients see a short pause. Windows closes and reopens its listeners, and clients retry. A failed handover leaves the old process serving.
3. Workflows use Temporal worker versioning, and CI replays recorded histories against each build. Workload supervisors keep running across the handover, and the new worker adopts them.
4. Workers follow the server's desired version. The server accepts workers at its own version and the one before.
