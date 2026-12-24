---
description: Definitions of architecture terms that still need their own pages.
generated:
  - role: generated
    harness: claude-code:2.1.330
    model: anthropic:claude-sonnet-5-6
    effort: high
    surface: sdk-cli
    session: sha-256-64:62a5b28813a5f903
    at: "2026-12-24T02:47:06Z"
status: draft
updated: "2026-12-24"
tags: [afakt, architecture]
title: Glossary
type: Architecture Overview
sidebar: {order: 12}
---

# 12. Glossary

See [Terms](/knowledge/terms/) for entries that have their own pages. The remaining entries are below.

## Gateways and credentials

| Term | Meaning |
| --- | --- |
| door | The handler in `afakt-workload-proxy` for a reserved internal name, such as `llm.afakt.internal` for models or `mcp.afakt.internal` for Model Context Protocol (MCP) tools. It ends the harness's Transport Layer Security (TLS) session and passes each request to `afakt-workload`, which sends it to the server on the supervisor link. |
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
