---
type: Threat Model
title: afakt threat model
sidebar:
  label: Overview
  order: 0
description: What afakt's threat model covers, the method behind it, and how far each phase has got.
tags: [afakt, security, threat-model, maestro]
status: draft
updated: "2026-12-29"
---

# afakt threat model

## Scope

The model covers the `create`, `run`, `list`, `view`, `exec`, `shell`, and `delete` commands of `afakt workload --local` on a Mac and on Linux. That includes the `afakt` command, the `afakt-workload` supervisor, the virtual machine, the guest, and the images it boots from. It also covers the copy of a Git repository that `create --repo` makes. For a workload with an LLM profile, it also covers the way of a model request through `afakt-server` to the model provider. That works only on a Mac, because the server can't store a credential on Linux. Agent runs on named workers add the connection [to Temporal](../boundaries/server-and-workers-to-temporal.md).

The server's download of afakt's private image is in scope too. Its route for [GitHub's webhooks](../boundaries/webhook-sender-to-server.md) is in scope as well, up to the event that it publishes.

Out of scope are the rest of the server, such as how it gets and stores a model credential, and the parts of macOS and Linux that afakt doesn't rely on.

## Trusted parts

**The user's computers, with every account on them** ([A1](../assumptions/trusted-computers.md)). If somebody else controls one of them, afakt can't protect anything there. The model covers only the ways there that lead through afakt:

- **Code in a workload** breaks out, or misuses what the workload gets.
- **An image or a repository** isn't what the user takes it for.

It also covers what leaves these computers, such as a model request or a telemetry record.

## Method

The model follows the Open Worldwide Application Security Project (OWASP) [MAESTRO Threat Modeling Playbook](https://github.com/agentic-threat-modeling/MAESTRO) v1.0.0. These pages have **Lightweight** depth. That fits a workload with neither a repository nor an LLM profile, because each of the playbook's five questions gets a no. With either, or with the webhook route, one gets a yes. These pages don't have the deeper analysis for those cases yet:

| Question | Answer |
| --- | --- |
| Is it business-critical or related to safety? | No. A person starts a local workload by hand, and nothing depends on it |
| Does it process Confidential or Restricted data? | No. The guest gets the commands and input that the user types. **Yes with `--repo`:** the files of a commit go into the guest. **Yes with an LLM profile:** the server uses the user's credential, and an agent sends the provider what it reads. **Yes for the webhook route:** the server has the [webhook secret](../assets/webhook-secret.md) |
| Is it externally facing? | No. A local workload doesn't listen on a network. Its programs can connect to public addresses and to private ones that the user allowed, and an agent there reads what others wrote. **Yes for the webhook route:** it's for requests from GitHub, through a proxy or tunnel that the operator sets up |
| Does it run with full autonomy? | No. The user starts each command, also an agent |
| Is it multi-agent? | No. afakt doesn't start agents in a local workload or connect them |

Lightweight depth can skip phases 3 to 5. This model includes short versions of them, because the boundary between guest and host is what afakt promises.

## Phases

| Phase | Page | State |
| --- | --- | --- |
| 1 Business context | [Business context](01-business-context.md) | Drafted |
| 2 Architecture | [Architecture](02-architecture.md) | Drafted |
| 3 Threat actors | [Threat actors](../actors/) | Drafted |
| 4 Trust boundaries | [Trust boundaries](04-trust-boundaries.md) | Drafted |
| 5 Asset flows | [Assets](../assets/) | Drafted |
| 6 Threat identification | [Threats](../threats/) | Drafted |
| 7 Risk assessment | [Threats](../threats/) | Provisional ratings |
| 8 Code validation | [Controls](../controls/) | Each control read in the code, with the tests that check it |
| 9 Mitigation | [Controls](../controls/) | Drafted |
| 10 Monitoring and review | | Not started |

---

*An AI model drafted this threat model with the MAESTRO playbook. A qualified security professional must review it before anyone relies on it to decide production risks.*
