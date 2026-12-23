---
description: The terms the architecture pages use, what each one means and what it's not.
generated:
  - role: generated
    harness: claude-code:2.1.353
    model: anthropic:claude-opus-5-5
    effort: medium
    surface: cli
    session: sha-256-64:6b1619eb031cf87a
    at: "2026-12-23T06:34:53Z"
status: draft
updated: "2026-12-23"
tags: [afakt, architecture]
title: Glossary
type: Architecture Overview
sidebar: {order: 12}
---

# 12. Glossary

These are the terms the architecture pages use. Where two terms are easy to confuse, the entry says what the term isn't.

## Processes and binaries

| Term | Meaning |
| --- | --- |
| `afakt` | The one client, server, and worker binary. It embeds the guest and container init binaries. |
| `afakt server` | The control plane process. It serves the API and the web UI. It ends the supervisor and worker links. It runs the LLM gateway, the Model Context Protocol (MCP) gateway, the session owners, and Cedar admission. It runs a worker in process, which enrolls like any remote worker, unless started with `--no-worker`. |
| `afakt worker` | The process on an enrolled machine that runs agent launcher activities and keeps the local Open Container Initiative (OCI) artifact cache. It also prepares workspaces and starts and adopts workload supervisors. |
| `afakt-workload` | The workload supervisor, with one process per workload on the worker's host. It keeps running when the worker restarts. It controls the workload's VM and maintains the supervisor link. It applies the egress floor and the mediator to each connection before dialing it. The hop and the doors run in its confined child, `afakt-workload-proxy`. |
| `afakt-workload-proxy` | The confined child of `afakt-workload`. It reads everything the guest sends, including the hop, exec streams, and model calls, and has no rights of its own. |
| s6 | The workload guest's Process Identifier (PID) 1. It starts and supervises containerd and `afakt-guest-agent`. It also loads the eBPF hooks and reaps orphans. It runs shutdown. |
| `afakt-guest-agent` | The guest supervisor, an s6 service in the workload guest. It handles the guest's side of the hop and prepares the workspace mounts. It also drives containerd to create and delete the workload's containers. |
| `afakt-launch` (proposed) | The launcher in each workload container. It starts the harness for each agent launch and each workload exec: it applies the Landlock ruleset and then becomes the command. It doesn't stay as a process. |

## Planes, modes, and placement

| Term | Meaning |
| --- | --- |
| control plane | The part of afakt that decides and orchestrates: the API, workflows, admission, placement, policy, the store and the operator's configuration, upgrade, and audit functions. It places work on workers but never runs workloads. The worker that `afakt server` runs in process belongs to the data plane. afakt has no separate management plane. |
| data plane | The part of afakt where work runs and its traffic flows: workers, workload guests, workload supervisors and the gateways that pass model and network traffic. It enforces the control plane's decisions. |
| embedded mode | One `afakt server` with SQLite, embedded Temporal, and the embedded NATS. |
| hosted mode | One or more `afakt server`s behind the ingress gateway, sharing external PostgreSQL, a Temporal cluster, and a replicated NATS JetStream cluster. |
| ingress gateway | The control plane's front door for the web UI, the command-line tool, session attach, previews, and sign-in. |
| link balancer | The TCP passthrough balancer that workers and workload supervisors dial in hosted mode, so mutual Transport Layer Security (TLS) ends at a server. |
| worker | An enrolled machine that runs workloads, through the `afakt worker` daemon or the worker inside `afakt server`. Use “host” for the operating system and hardware underneath it. |
| placement | Binding an agent launch to one worker and its task queue before the launch starts. |
| agent launch slot | One place on a worker for a reserved or claimed agent launch. A worker's slot capacity moves between configured bounds. |

## Agents, launches, and sessions

| Term | Meaning |
| --- | --- |
| agent | A durable identity for an AI model that reasons and acts. It has a configuration and a history. afakt fixes its entitlements at creation. |
| agent harness | The agent program that runs in a workload. It's Claude Code, Codex, or Antigravity (agy). “Harness” where the context is clear. |
| harness configuration | The settings files afakt renders for one run of a harness, such as hooks, permissions, and MCP servers. |
| agent profile | A blueprint for agents and launches. It sets the harness, model, accounts, MCP servers, skills, sandbox settings, and instructions. A launch may narrow a profile but never widen it. |
| agent launch request | A request by a person, an agent or automation to run an agent on a task. |
| agent launch | One run of an agent harness in a workload. A retry or resume makes a new launch linked to its predecessor. Its states run from `queued` through `placing`, `provisioning`, `running` and `stopping` to `ended`. |
| launch mode | Either `headless`, which captures the harness's output, or `acp`, which drives it over the Agent Client Protocol (ACP). |
| agent dispatcher | The workflow that admits an agent launch request and picks a worker. It also finalizes the launch spec and starts the agent launcher. Not the task dispatch of Temporal itself. |
| work key | The caller's name for a piece of work. A project allows one live launch per work key, and the dispatcher refuses a second as `twin`. |
| agent launcher | The workflow that prepares the workspace, then provisions the workload and runs the harness. Afterward it collects the result and cleans up. |
| agent session | The agent's conversation, made up of its state, the harness's session ID, and its transcript. A session can continue after its launch ends. A launch can run more than one session, one at a time. |
| ACP | The Agent Client Protocol, which drives an agent harness. afakt is the one ACP client of each session. People and other clients attach through afakt. |
| ACP adapter | The harness's own ACP agent, running in a workload container. |
| session owner | The one `afakt server` that holds a session's ACP client. It appends the transcript and fences writer actions. |
| attach | Connecting a client to an agent session over one WebSocket, which replays the transcript from a cursor and then follows it live. |
| attach envelope | One transcript event, `{seq, session, epoch, kind, payload}`. `seq` is the attach cursor. |
| writer lease | The right, over one attach connection, to prompt, cancel and answer permission requests in a session. Not the owner lease. |
| owner lease | A server's time-limited claim on a session, which lets another server take over when it lapses. Not the writer lease. |

## Workloads, workspaces, and images

| Term | Meaning |
| --- | --- |
| workload | The resource for one execution context and its supervisor. It's one microVM with one or more containers in it, which share its network and workspace and start and end with it. On a VM provider it lasts one VM's life: parking ends it, and resuming makes a new workload for the same workspace. Its type is `empty`, `job`, `agent`, `app` or `worker`. |
| workload guest | A workload's Linux microVM. Every guest runs Linux, whatever the host OS. “Guest” where the context is clear. |
| workload container | One of a workload's containers, with its command as PID 1, or `catatonit` if it has none. A workload has one or more, and agent launches and workload execs run as tasks in them. The design proposes init containers and sidecars too. |
| workload provider | The adapter that provisions, restores and releases a workload on one platform. |
| VM provider | A workload provider that runs the workload in a workload guest. It uses Virtualization.framework (`vz`) on macOS, `cloud-hypervisor` on Linux, and the Host Compute Service (HCS) on Windows. Agent launches require a VM provider. |
| local workload | Direction: a workload on this machine that `afakt workload` commands drive directly with `--local`. The server, the worker, Temporal, and the database take no part. |
| warm pool | Booted, single-use workload guests that a launch can claim, one pool per image, platform, and size. |
| workspace | The resource for the files mounted in the workload's containers. Its parts are its repository and start commit, the workspace image it started from, and its two writable disks (the workspace upper and the harness home). It outlasts its workloads, and at most one live workload attaches it at a time. |
| workspace image | A prepared filesystem for a repository at a commit, which guests can't write. A workflow builds it and publishes it as an OCI artifact. |
| park | Saving a workspace's writable disks, encrypted, and ending its workload. |
| park delay | How long a workspace's workload has had no running launch before afakt parks it: 5 minutes by default (proposed). |
| resume | Attaching a parked workspace to a new workload. |
| guest image | The image a workload guest boots from: kernel, init, and root disk. afakt builds and signs it. Not a workload image. |
| workload image | The container image a workload container runs. Not a guest image. |

## Links, identity, and traffic

| Term | Meaning |
| --- | --- |
| hop | A workload guest's one authenticated connection to its workload supervisor, which ends in `afakt-workload-proxy`: TLS 1.3 over the VM socket, a Hash-based Message Authentication Code (HMAC) proof, and then HTTP/2. Egress, control, and tunnels run over it. |
| supervisor link | The mutually authenticated HTTP/2 connection from a workload supervisor to the server. Control, tunnels, and gateway requests run over it. |
| link generation | A counter in the link registry that each link's hello raises. The server holding the older count closes its copy (proposed). |
| worker link | The mutually authenticated gRPC connection from a worker to the server. Enrollment, the version handshake, and certificate renewal run over it. |
| control stream | The full-duplex `POST /v1/control` stream on the hop or the supervisor link. It uses JSON-RPC 2.0. |
| tunnel | A separate HTTP/2 POST stream for one exec, port connection, ACP relay or transfer, opened by the dialing peer on request. |
| task log | The event file in the guest for one task. Writers append to it and never rewrite it, and a tunnel replays from it after a drop. |
| launch binding | How the server attributes a stream to the running agent launch, from its own records, when the stream opens. |
| SPIFFE Verifiable Identity Document (SVID) | A document that afakt issues as an X.509 SVID certificate from its own certificate authority to servers, workers, and workload supervisors. |
| trust domain | The SPIFFE namespace of one afakt deployment. It's set once and never renamed. |
| trace ID | The W3C trace ID that joins a request's records, spans, logs, and errors. Responses return it in `Afakt-Trace-Id`. |
| fencing token | A number that rises whenever an authority changes hands. Every write includes it. A stale holder's writes fail. Owner epochs, writer epochs, and generations are fencing tokens. |

## Gateways and credentials

| Term | Meaning |
| --- | --- |
| door | The handler in `afakt-workload-proxy` for a reserved internal name, such as `llm.afakt.internal` or `mcp.afakt.internal`. It ends the harness's TLS and passes each request to `afakt-workload`, which sends it to the server on the supervisor link. |
| door CA | Each workload's own certificate authority for its doors. `afakt-workload-proxy` keeps its key in memory and never sends it anywhere. |
| LLM gateway | The server component that passes harness model traffic to providers. It holds the real credential, forwards requests and bodies unchanged apart from credential fields, and never starts provider traffic of its own. |
| inference server | Direction, with its design open: an afakt component that runs models on GPU compute. Only the server calls it, over gRPC, and the server's model APIs hide whether an inference server or a remote provider answers. |
| MCP gateway | afakt's single MCP endpoint for each launch's harness. It stores every upstream credential and decides and records each tool call. It keeps calls that need approval pending. |
| tool table | The MCP gateway's map, for one launch, from each tool name it shows the harness to the upstream server and tool. It's fixed at the launch's first MCP request and can narrow but never widen. |
| tool approval | Permission for one tool call on the MCP gateway that's still pending, from a profile rule or from the holder of the session's writer lease. |
| secret | A stored sensitive value and its record. The secret store port keeps the value, in the OS keychain first, and afakt never shows it again. |
| provider secret | A secret for model access. It's either a subscription captured from a native command-line tool's sign-in or a provider API key. The LLM gateway and the server's native command-line tool runs hold the credential itself. Guests hold inert placeholders and never the credential. |
| credential capture | Subscription credentials come from one source: a native command-line tool's own sign-in, which runs in an isolated home. afakt captures the credential from there. afakt has no sign-in flow of its own. |
| usage credential | A separate secret that reads one provider's usage and cost reports, to reconcile a provider API key's spend ledger. It's not used for model traffic and doesn't enter a guest. |
| spend ledger | The LLM gateway's running cost estimate for one provider API key in the current Coordinated Universal Time (UTC) calendar month. A spend cap stops traffic once the ledger meets the cap. |

## Network policy and containment

| Term | Meaning |
| --- | --- |
| egress floor | The fixed rules in `afakt-workload` that no policy can lift. The supervisor checks each resolved name against the floor and a mediator decision, then dials the address it checked. |
| egress mediator | The per-workload component in `afakt-workload` that rules on each connection that the guest requests. It controls DNS and applies credential policy. It doesn't forward traffic. |
| fixed floor | The built-in egress denials that policy can't change: private, Carrier-Grade Network Address Translation (CGNAT), and link-local ranges, cloud metadata addresses, and host loopback. |
| Cedar | The policy language that afakt evaluates at the egress floor and at API admission. Egress rules compile to Cedar. |
| quarantine | A latched response to a misbehaving workload. It pauses the VM and severs every connection. It revokes the launch's authority, snapshots the VM, and then destroys or holds it. |

## Records and events

| Term | Meaning |
| --- | --- |
| outbox | The table that every store write appends to in the same transaction, which feeds the event stream. Not the launch history, which is the agent launch events. |
| outbox relay | The one workflow that publishes outbox rows to the `AFAKT_EVENTS` JetStream stream. |
| invalidation event | A CloudEvents document that says what changed, as `{kind, id, revision}`, and never the new state. Clients refetch on it. |
| agent launch event | One row in a launch's history of state changes. It records the outcome and the reason. |

## Health and faults

| Term | Meaning |
| --- | --- |
| fault | A detected cause that afakt handles automatically in most cases. |
| detector | A check for one fault that no code path runs into. It only looks, and a shared runner reports what it finds. |
| alarm | A condition that needs action from a responder in time. It goes first to an agent responder where one can act, then to the operator. Its definition is a repository file. |
| alert | A condition shown for awareness, with no responder, acknowledgement, or escalation. |
| refusal | An interlock or limit working as designed. Not a fault. |
| agent responder | An agent launch that answers an alarm occurrence with the alarm's procedure as its skill and the actions its authority levels allow. |
| responder chain | The responders for an alarm, in order, are an agent responder where one can act, then the operator. |
| authority level | How much authority a response needs: `act-alone`, `act-then-tell`, `act-immediately`, `ask-first` or `reserved`. |
