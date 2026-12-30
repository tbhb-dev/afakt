---
type: RFC
title: The trust boundary of a workload
description: Proposes which host processes stand between a hostile guest and the network, what each one is trusted with, and where a brokered credential gets added.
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

A program in a virtual machine is hostile. One process on the computer reads what that program sends, the **workload proxy**. Today's design acts as if a guest had taken over that process already. The supervisor checks and opens each connection again and copies each byte, and the server signs the network rules. For the same reason, [RFC-0009](../0009-credential-brokering/index.md) sends each request with a credential through the server.

**The virtual machine is the boundary, and the proxy is on the trusted side.** The rest follows.

1. **Each workload has two processes.** `afakt-workload` runs the virtual machine, without a part in its traffic. `afakt-workload-proxy` reads the guest, checks the rules, connects, and has the link to the server.
2. **The proxy's sandbox is the one backstop.** The proxy can't open a file or start a program there. Once a guest has taken it over, though, the network rules no longer apply.
3. **The proxy adds the credentials of `credentials`,** and calls the site itself. The server checks and records each grant first. Then it sends the value to the proxy, which has it only in memory.
4. **Model accounts and signing keys stay in the server.** Each has a reason of its own, and neither reason is a hostile proxy.
5. **A rule picks the credential, and not a placeholder in the guest.** The model gateway keeps its placeholder.
6. **Tests go to the likelier failure,** in which a guest tricks a proxy that works. Each trick has one control in one place. A hostile guest tries it.

![In the virtual machine, a program's connections go to the guest agent, which is on one connection with the workload proxy. On the computer, afakt-workload starts and ends the proxy and hands sockets to it. The proxy is in a sandbox without files and programs. It has the encrypted link to the afakt server. It also connects to sites on the internet, but only at addresses that it has checked.](./processes.d2)

## Decided already

The operator decided on 2026-12-30:

- The virtual machine is the boundary, because the guest is always hostile, root included.
- The proxy counts as trusted. A guest that takes it over is one threat to reduce among others, and no other part of afakt gets machinery that exists only for that case.
- The sandbox is the only backstop. If a guest takes the proxy over anyway, the rules for the network no longer apply to it, so it can connect to whatever the computer can. The operator accepts that.
- Traffic skips the supervisor.
- The link to the server is always HTTP/2 with Transport Layer Security (TLS), also on one computer.
- RFC-0009 has the same mistake in its boundary. Who adds a credential is open again.

Some points of RFC-0009 don't change. A secret still never enters the guest, and the caller writes `credentials` as before, which one proxy uses to broker for all services, with a limit to paths for each credential. The operator also trusts [their computers and every account on them](../../engineering/security/assumptions/trusted-computers.md).

**Everything else in these pages is a proposal.** Nobody has built any of it.

## Questions for the operator

| | Question | Recommendation | What it changes |
| --- | --- | --- | --- |
| 1 | May the workload's proxy have a token for private clones in its memory? Until now, such clones pass through the server, so that no token reaches that computer | **Yes.** The server requests a [token from a GitHub App](credentials.md#private-clones) for the listed repositories, which lasts for an hour | Clones no longer cross the server. A guest that takes over the proxy can copy this token |
| 2 | May it have a long-lived token too, such as a personal access token? | **Yes,** with GitHub Apps as the usual way. [The other choice](credentials.md#long-lived-tokens) is to send only these requests through the server | One way for all brokered requests. A guest that takes over the proxy gets a token that works until somebody revokes it |
| 3 | On Linux, a guest that took over the proxy can connect to services on the same computer. With Temporal there, it could start agents in other workloads. Does the sandbox refuse the ports of afakt's own services? | **Yes,** if [the trial](steps.md#trials) shows that a start doesn't get much slower. Other services there have no such protection | One more rule set in the sandbox on Linux |
| 4 | Does a brokered host refuse a request that matches no entry? | **Not while egress is open.** Once a workload has a list of allowed destinations, [it does](credentials.md#a-request-that-matches-no-entry) | A guest can't use somebody else's key at such a host, once that matters |
| 5 | Does a workload keep its network when the server doesn't confirm its audit records? | **Yes,** as long as the link works and there's room for the records. An alarm tells the operator | The rule that closes all connections after 5 minutes without a receipt goes, and so do the signatures on records |

## Short answers

| Question | Answer | Page |
| --- | --- | --- |
| What does each process do, hold, and not do? | The supervisor has the machine, the time limits, and the files. The proxy has the traffic. Each connection is the proxy's own, or a socket that the supervisor hands over | [Processes](processes.md) |
| Who adds a credential? | The proxy does for each entry that goes over HTTP. For model accounts and signatures, it's the server | [Credentials](credentials.md) |
| A rule or a placeholder? | A rule | [Credentials](credentials.md#a-rule-or-a-placeholder) |
| What stops tricks? | A table of 15 tricks. Each one has a control in one place, and a test | [Tricks](tricks.md) |
| What goes, and what stays? | A table with each piece that expects a hostile proxy | [Machinery](machinery.md) |
| What does the threat model say then? | One new assumption, two new threats, and lower damage from a takeover | [Threat model](threat-model.md) |
| How does `main` get there? | In eight steps after the first real build run, which waits for none of them | [Steps](steps.md) |

[Changes](changes.md) lists the parts of older designs that go, what comes later, and the pages to update after approval. [Research](research.md) says how other products draw this boundary.

## Terms

- **Taken over:** a guest runs code of its own in a process on the host.
- **Tricked:** the process works as built, and a guest gets it to do something that it shouldn't.
- **Link:** the connection from a workload's proxy to the server. Older pages call it the supervisor connection.
- **Entry:** one item of the list `credentials` in a workload's spec.
- **Brokered host:** a host and port that an entry names.
