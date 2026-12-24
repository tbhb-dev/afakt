---
description: Definitions of architecture terms that still need their own pages.
generated:
  - role: generated
    harness: claude-code:2.1.353
    model: anthropic:claude-opus-5-5
    effort: medium
    surface: cli
    session: sha-256-64:6b1619eb031cf87a
    at: "2026-12-23T06:34:53Z"
status: draft
updated: "2026-12-24"
tags: [afakt, architecture]
title: Glossary
type: Architecture Overview
sidebar: {order: 12}
---

# 12. Glossary

See [Terms](/knowledge/terms/) for entries that have their own pages. The remaining entries are below.

## Agents, launches, and sessions

| Term | Meaning |
| --- | --- |
| agent | A durable identity for an AI model that reasons and acts. It has a configuration and a history. afakt fixes its entitlements at creation. |
| agent harness | The agent program that runs in a workload. It's Claude Code, Codex, or Antigravity (agy). “Harness” where the context is clear. |
| harness configuration | The settings files afakt renders for one run of a harness, such as hooks, permissions, and Model Context Protocol (MCP) servers. |
| agent profile | A blueprint for agents and launches. It sets the harness, model, accounts, MCP servers, skills, sandbox settings, and instructions. A launch may narrow a profile but never widen it. |
| agent launch request | A request by a person, an agent or automation to run an agent on a task. |
| agent launch | One run of an agent harness in a workload. A retry or resume makes a new launch linked to its predecessor. Its states run from `queued` through `placing`, `provisioning`, `running` and `stopping` to `ended`. |
| launch mode | Either `headless`, which captures the harness's output, or `acp`, which drives it over the Agent Client Protocol (ACP). |
| agent dispatcher | The workflow that admits an agent launch request and picks a worker. It also finalizes the launch spec and starts the agent launcher. Not the task dispatch of Temporal itself. |
| work key | The caller's name for a piece of work. A project allows one live launch per work key, and the dispatcher refuses a second as `twin`. |
| agent launcher | The workflow that prepares the workspace, then provisions the workload and runs the harness. Afterward it collects the result and cleans up. |
| agent session | The agent's conversation, made up of its state, the harness's session ID, and its transcript. A session can continue after its launch ends. A launch can run more than one session, one at a time. |
| ACP adapter | The harness's own ACP agent, running in a workload container. |
| session owner | The one `afakt server` that holds a session's ACP client. It appends the transcript and fences writer actions. |
| attach | Connecting a client to an agent session over one WebSocket, which replays the transcript from a cursor and then follows it live. |
| attach envelope | One transcript event, `{seq, session, epoch, kind, payload}`. `seq` is the attach cursor. |

## Links, identity, and traffic

| Term | Meaning |
| --- | --- |
| hop | A workload guest's one authenticated connection to its workload supervisor, which ends in `afakt-workload-proxy`. It runs Transport Layer Security (TLS) 1.3 over the VM socket, a Hash-based Message Authentication Code (HMAC) proof, and then HTTP/2. Egress, control, and tunnels run over it. |
| supervisor link | The mutually authenticated HTTP/2 connection from a workload supervisor to the server. Control, tunnels, and gateway requests run over it. |
| worker link | The mutually authenticated gRPC connection from a worker to the server. Enrollment, the version handshake, and certificate renewal run over it. |
| control stream | The full-duplex `POST /v1/control` stream on the hop or the supervisor link. It uses JSON-RPC 2.0. |
| tunnel | A separate HTTP/2 POST stream for one exec, port connection, ACP relay or transfer, opened by the dialing peer on request. |
| task log | The event file in the guest for one task. Writers append to it and never rewrite it, and a tunnel replays from it after a drop. |
| launch binding | How the server attributes a stream to the running agent launch, from its own records, when the stream opens. |
| trust domain | The SPIFFE namespace of one afakt deployment. It's set once and never renamed. |
| trace ID | The W3C trace ID that joins a request's records, spans, logs, and errors. Responses return it in `Afakt-Trace-Id`. |
| fencing token | A number that rises whenever an authority changes hands. Every write includes it. A stale holder's writes fail. Owner epochs, writer epochs, and generations are fencing tokens. |

## Gateways and credentials

| Term | Meaning |
| --- | --- |
| door | The handler in `afakt-workload-proxy` for a reserved internal name, such as `llm.afakt.internal` or `mcp.afakt.internal`. It ends the harness's TLS and passes each request to `afakt-workload`, which sends it to the server on the supervisor link. |
| door CA | Each workload's own certificate authority for its doors. `afakt-workload-proxy` keeps its key in memory and never sends it anywhere. |
| LLM gateway | The server component that passes harness model traffic to providers. It holds the real credential, forwards requests and bodies unchanged apart from credential fields, and never starts provider traffic of its own. |
| LLM profile | A name such as `claude-code:primary` that pairs an LLM provider with a secret. |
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
| alarm | A condition that needs action from a responder in time. It goes first to an agent responder where one can act, then to the operator. Its definition is a repository file. |
| alert | A condition shown for awareness, with no responder, acknowledgement, or escalation. |
| refusal | An interlock or limit working as designed. Not a fault. |
| agent responder | An agent launch that answers an alarm occurrence with the alarm's procedure as its skill and the actions its authority levels allow. |
| responder chain | The responders for an alarm, in order, are an agent responder where one can act, then the operator. |
| authority level | How much authority a response needs: `act-alone`, `act-then-tell`, `act-immediately`, `ask-first` or `reserved`. |
