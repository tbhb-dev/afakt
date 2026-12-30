---
type: RFC
title: The trust boundary of a workload
description: Secures the boundary between a hostile guest and afakt-workload with its proxy. Says how a credential gets to the proxy, and lists everything that crosses.
x-afakt-id: 01mb38ej1mfq7tnh1fczm3abbh
x-afakt-label: RFC-0019
x-afakt-rfc-status: draft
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

A program in a virtual machine is hostile. One process on the computer reads what that program sends, the **workload proxy**. Today's design acts as if a guest had taken over that process already. The supervisor checks and opens each connection again and copies each byte, and the server signs the network rules. For the same reason, [RFC-0009](../0009-credential-brokering/index.md) used to send each request with a credential through the server.

**This RFC secures one boundary. On one side is the guest, and on the other are `afakt-workload` and its proxy.** It assumes that a guest has taken over neither of the two. The rest follows:

1. **Each workload has two processes.** `afakt-workload` is the supervisor. It runs the virtual machine, and the traffic doesn't pass through it. `afakt-workload-proxy` reads the guest, checks the rules, and connects.
2. **The supervisor gets each credential from the server and hands it to the proxy,** without a copy of its own. The proxy adds it to a matching request and calls the site itself.
3. **Brokered connections don't go through the server.** Of everything that needs a secret, only model requests and signatures still go there.
4. **A rule picks the credential,** and not a placeholder in the guest.
5. **Each thing that crosses the boundary has one reader with fixed limits, and a test with a hostile guest.** [One table](crossings.md) lists it all, and it's the main result.
6. **The work follows the evidence.** Most of it goes to a guest that tricks a working proxy, and then to one that floods it.
7. **The proxy's sandbox is the only backstop:** no files, and no programs.

![In the virtual machine, a program's connections go to the guest agent, which has one connection to the workload proxy. On the computer, afakt-workload starts and ends the proxy. It also gives it sockets and credentials. It has a link to the afakt server for credentials, rules, and audit records. The proxy is in a sandbox without files and programs. It has a link of its own to the server, for model requests, signatures, and name lookups. It also connects to sites on the internet, but only at checked addresses. That's where it adds the credentials.](./processes.d2)

## Decided already

The operator decided on 2026-12-30:

- A guest is always hostile, and its virtual machine is the boundary.
- The proxy counts as trusted, and its sandbox is the only backstop. If a guest takes it over anyway, the network rules no longer apply, and the operator accepts that.
- Traffic skips the supervisor.
- For a credential, the supervisor gets the value from the server and gives it to the proxy. That one injects it and connects to the service. That includes long-lived ones, because not every service has short-lived ones. A guest that takes over the proxy can get its workload's credentials, and the threat model accepts that risk.
- After the handover, the supervisor doesn't have the value anymore.
- Only model requests and requests for a signature go through the server, which keeps the signing key.
- Fewer parts are better.

The work starts with [one small version](steps.md#the-first-version), and everything else can come later. Private clones went through the server in an older decision, which this replaces. `githubPersonalAccessToken` also covers GitHub's API now. RFC-0009's other decisions still apply. No secret enters the guest. Callers write `credentials`, and one proxy brokers for all services. Limits to paths apply to each credential, and an `http` secret has a fixed list of hosts. Each link to the server uses HTTP/2 with Transport Layer Security (TLS). As before, the operator trusts [their computers and every account on them](../../engineering/security/assumptions/trusted-computers.md).

**Everything else in these pages is a proposal.** Nobody has built any of it.

## First version

**The [first version](steps.md#the-first-version) is as small as possible:** an agent in a workload calls GitHub's API with a brokered personal access token. The operator decided that. The sandbox, limits against floods, more checks of addresses, encrypted links, renewal, network rules, and Windows come later. These pages describe the later steps too.

**The operator still has to approve one text:** the [new `confined-reader`](machinery.md#the-new-requirement), before a build relies on it. These other choices are proposals, and each one comes up with its own step:

| Choice | Proposal | Step |
| --- | --- | --- |
| Whether brokered requests stop while the server is away | After 5 minutes, the same as for the network rules. A long clone breaks off in a long outage | Renewal and withdrawal |
| What a brokered host does with a request that matches no entry | It passes while egress is open. Once a workload has a list of allowed destinations, it's refused | Network rules |
| The limit for signatures of one workload | 200 at once, and then one a second. More of them wait, and none fails | `gitSigning` |
| A guest that took over the proxy could use the built-in Temporal on the same computer, which has no sign-in | A part of the accepted risk. A sign-in for Temporal is work of its own | None |

## Pages

| Page | Covers |
| --- | --- |
| [Processes](processes.md) | The work of each one, its data, and its sandbox. Also what happens when one dies, and how to cut a workload off |
| [Credentials](credentials.md) | The way of a credential, its renewal and withdrawal, the two kinds for GitHub, pushes, and signatures |
| [Crossings](crossings.md) | **The main table:** everything that gets from the guest to the host |
| [Ranking](ranking.md) | The threats by evidence, and where the work goes |
| [Floods](floods.md) | What a flood can use up, and the limit for it |
| [Tricks](tricks.md) | The ways to trick a working proxy. Each has one control and a test |
| [Machinery](machinery.md) | Each piece that expects a hostile proxy, and whether it goes |
| [Threat model](threat-model.md) | The new assumption, the takeover, and the accepted risks |
| [Changes](changes.md) | What each page says today, and what it says then |
| [Steps](steps.md) | The first version, the later steps, and their trials |
| [Research](research.md) | How other products draw this boundary |

## Terms

- **Taken over:** a guest runs code of its own in a process on the host.
- **Tricked:** the process works as built, and a guest gets it to do something that it shouldn't.
- **Entry:** one item of the list `credentials` in a workload's spec.
- **Brokered host:** a host and port that an entry names.
- **Value:** the secret text that goes into a request, such as a token.
