---
type: RFC
title: The trust boundary of a workload
description: Secures the boundary between a hostile guest and afakt-workload with its proxy. Says how a credential gets to the proxy, and lists the whole attack surface.
x-afakt-id: 01mb38ej1mfq7tnh1fczm3abbh
x-afakt-label: RFC-0019
x-afakt-rfc-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T10:38:04Z"
tags: [workloads, security, secrets]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The trust boundary of a workload

## Summary

A program in a virtual machine is hostile. One process on the host reads what that program sends, the **workload proxy**. Today's design acts as if a guest had compromised that process already. The supervisor checks and opens each connection again and copies each byte, and the server signs the network rules. For the same reason, [RFC-0009](../0009-credential-brokering/index.md) used to send each request with a credential through the server.

**This RFC secures one boundary. On one side is the guest, and on the other are `afakt-workload` and its proxy.** It assumes that a guest has compromised neither of the two. The rest follows:

1. **Each workload has two processes.** `afakt-workload` is the supervisor. It runs the virtual machine, and the traffic doesn't pass through it. `afakt-workload-proxy` reads the guest, checks the rules, and connects.
2. **The supervisor gets each credential from the server and gives it to the proxy,** without a copy of its own. The proxy adds it to a matching request and calls the site itself.
3. **Requests with a credential don't go through the server.** Of everything that needs a secret, only model requests and signatures still go there.
4. **A rule picks the credential,** and not a placeholder in the guest.
5. **Each entry point has one reader with limits, and a test with a hostile guest.** [One table](attack-surface.md) lists the whole attack surface, and it's the main result.
6. **The work follows the evidence.** Most of it goes to a guest that uses the proxy as a [confused deputy](confused-deputy.md), and then to [denial of service](denial-of-service.md).
7. **The proxy's sandbox is the last line of defense:** no files, and no programs.

![A person sends commands to the afakt server and gets a status back. The server sends the workload system a spec and credentials, and gets model requests and audit records. It exchanges model requests and answers with the model provider. The workload system, which is behind the host boundary, sends requests to the Internet and gets answers.](./system.d2)

[Processes](processes.md#data-flows) shows the inside of the workload system, and [Confused deputy](confused-deputy.md#one-place-for-each-job) the inside of the proxy.

## Decided already

The operator decided on 2026-12-30:

- A guest is always hostile, and its virtual machine is the boundary.
- The proxy is on the trusted side, and its sandbox is the last line of defense. If a guest compromises it anyway, the network rules no longer apply, and the operator accepts that.
- Traffic skips the supervisor.
- For a credential, the supervisor gets the value from the server and gives it to the proxy. That one injects it and connects to the service. That includes long-lived ones, because not every service has short-lived ones. A guest that compromises the proxy can get its workload's credentials, and the threat model accepts that risk.
- After that, the supervisor doesn't have the value anymore.
- Only model requests and requests for a signature go through the server, which keeps the signing key.
- An entry can have a [placeholder](../0009-credential-brokering/rules.md#placeholders). An answer that repeats the credential still goes to the program, and the proxy [redacts it](../0009-credential-brokering/requests.md#answers). People can [set the limits](denial-of-service.md#limits-of-a-workload).
- Fewer parts are better.

**In [trials of this design](steps.md#trials), a compromised proxy also connected to services on the host's loopback.** On Linux, it did so directly, and on Windows through the server socket that the supervisor passes on. On macOS, it didn't, with the profile whose last rule refuses loopback. The built-in Temporal is one of those services.

The work starts with [one small version](steps.md#the-first-version), and everything else can come later. Private clones went through the server in an older decision, which this replaces. `githubPersonalAccessToken` also covers GitHub's API now. RFC-0009's other decisions still apply. afakt doesn't put a credential that the proxy adds into the guest. Callers write `credentials`, and one proxy brokers for all services. Limits to paths apply to each credential, apart from [GitHub's API with a stored token](../0009-credential-brokering/rules.md#githubs-api). An `http` secret has a fixed list of host names. Each connection to the server uses HTTP/2 with Transport Layer Security (TLS). As before, the operator trusts [their computers and every account on them](../../engineering/security/assumptions/trusted-computers.md).

**The operator approved the rest of these pages with this RFC,** apart from the [open choices](#first-version), and each part of it works only after somebody has built its step.

## First version

**The [first version](steps.md#the-first-version) is as small as possible:** an agent in a workload calls GitHub's API with a brokered personal access token. The operator decided that. A generated placeholder lets `gh` start. Right after this version come the encrypted connections, then a proxy that starts the containers itself, and then its sandbox. That order is the operator's decision. Only after the sandbox come the placeholder check, limits that people can set, redaction, more checks of addresses, renewal, and network rules. Windows is in every step, beside Linux and macOS, and a step only counts once it works on all three. These pages describe the later steps too.

**The approval of this RFC includes the [new text of `confined-reader`](compromised-proxy.md#the-new-requirement),** an approved requirement. These other choices are proposals, and each one comes up with its own step:

| Choice | Proposal | Step |
| --- | --- | --- |
| Whether requests with a credential stop while the server is away | After 5 minutes, the same as for the network rules. A long clone breaks off in a long outage | Renewal and withdrawal |
| What happens to a request that matches no entry, at a destination with a credential | It passes while egress is open. Once a workload has a list of allowed destinations, it's refused | Network rules |
| The limit for signatures of one workload | 200 at once, and then one a second. More of them wait, and none fails | `gitSigning` |
| A guest that compromised the proxy could use the built-in Temporal on the same host, which has no sign-in | A part of the accepted risk. A sign-in for Temporal is work of its own | None |

## Pages

| Page | Covers |
| --- | --- |
| [Processes](processes.md) | The work of each one, the data flows, and the sandbox. Also what happens when one ends, and how to isolate a workload |
| [Credentials](credentials.md) | How a credential gets to the proxy, its renewal and withdrawal, the two kinds for GitHub, pushes, and signatures |
| [Attack surface](attack-surface.md) | **The main table:** each entry point from the guest to the host |
| [Ranking](ranking.md) | The threats by evidence, and where the work goes |
| [Denial of service](denial-of-service.md) | What a guest can use up, and the limits that people can set |
| [Confused deputy](confused-deputy.md) | The ways to mislead a working proxy. Each has one control and a test |
| [Compromised proxy](compromised-proxy.md) | Each defense that expects a hostile proxy, and whether it goes |
| [Threat model](threat-model.md) | The new assumption, a compromise of the proxy, and the accepted risks |
| [Changes](changes.md) | What each page says today, and what it says then |
| [Steps](steps.md) | The first version, the later steps, and their trials |
| [Research](research.md) | How other products draw this boundary |

## Terms

- **Host:** the computer that runs a workload's virtual machine and supervisor, and also the worker. A **host name** is the name of a site.
- **Compromised:** a guest runs code of its own in a process on the host.
- **Confused deputy:** the process works as built, and a guest gets it to do something that it shouldn't.
- **Entry:** one item of the list `credentials` in a workload's spec.
- **Destination with a credential:** a host name and port that an entry has.
- **Value:** the secret text that goes into a request, such as a token.
- **Head:** the first line and the headers of an HTTP request or answer.

A **connection** has the name of the side that opens it, and then the one that accepts it:

| Connection | Carries |
| --- | --- |
| Guest-proxy. In the first version **guest-supervisor**, because the guest dials the supervisor | All traffic and all calls of one virtual machine |
| Supervisor-server | Credentials, rules, and audit records |
| Proxy-server | Model requests, signatures, and name lookups |
| Worker-server | The workloads to start, and reports |

For the proxy-server connection, the supervisor [opens the socket](processes.md#sockets-that-the-supervisor-passes-on), and the proxy speaks over it as the client.
