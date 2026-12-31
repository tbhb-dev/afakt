---
type: RFC Page
title: Denial of service
description: What a hostile guest can use up outside its virtual machine, and the limits against that. Also says who can set each limit, and what it ends.
x-afakt-id: 01mb3ck77xetjanwj9xafeebs6
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T11:50:31Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Denial of service, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Denial of service

**A hostile guest may ruin its own workload.** The host, the server, and the other workloads have to run as before. For that, each limit here protects a part that workloads share.

## Slow down or end?

That depends on whether an honest program could do it by accident:

| | What afakt does | Example |
| --- | --- | --- |
| **Yes, by going too fast** | **It slows the guest down.** The request waits in the guest, and the program sees a slow network | A script with 200 short connections a second, a large rebase, or a program that prints without a pause |
| **Yes, by keeping too much open** | **It refuses the next one.** To wait could mean forever, and a program that hangs is [worse than one that fails](../../engineering/architecture/workloads/network-egress.md#limits) | A program that opens 65 connections and keeps them |
| **No, only a changed guest agent can** | **It ends the workload,** with the reason in its status | 5,000 empty frames a second, an answer to no call, or a message of 1 MiB |

Waiting costs the host nothing, because the bytes [stay in the guest](processes.md#needs-of-the-guests-http-api). There's no list of offenses and no score. Today, the guest resets a new connection over the rate, so that part changes.

## Limits of a workload

**People can set these for one workload or for all.** A value in the workload's spec replaces the default. Defaults are in the server's configuration: `workloads.limits.proxy` for `proxy.limits`, and `workloads.limits.logs` for `logs.limits`. There, the names below are in `snake_case`. If the server later gets settings that people can change while it runs, they have these names too.

```yaml
proxy:
  limits:
    memory: 512MiB
    egress: {openConnections: 128, pushTimeout: 2h}
```

| Field in the spec | Default | What it limits | Over it | What ends |
| --- | --- | --- | --- | --- |
| `proxy.limits.memory` | 256 MiB | Memory of the proxy | The system ends the proxy. On Windows, [the supervisor does](processes.md#the-sandbox-on-each-system) | The workload |
| `proxy.limits.cpus` | 2 processors | Go's setting `GOMAXPROCS` in the proxy, which works on each system | The workload's network gets slower | Nothing |
| `proxy.limits.egress.openConnections` | 64 connections | Open connections to the outside | The next one fails | One connection |
| `proxy.limits.egress.startsPerSecond` | 64 a second | New connections, name lookups, and requests with a credential, all together | The next one waits | Nothing |
| `proxy.limits.egress.headSize` | 64 KiB | A head that the proxy reads | `400`, or `502` for a site's answer | One connection |
| `proxy.limits.egress.headTimeout` | 10 seconds | The time for a whole head from a program | The connection closes | One connection |
| `proxy.limits.egress.connectTimeout` | 10 seconds | Looking a name up and connecting | The connection resets | One connection |
| `proxy.limits.egress.writeTimeout` | 2 minutes | A write that can't go on | The connection resets | One connection |
| `proxy.limits.egress.answerTimeout` | 5 minutes | An answer without progress, from the model or at a destination with a credential | The connection resets | One connection |
| `proxy.limits.egress.idleTimeout` | 1 minute | A decrypted connection without a request | The connection closes | One connection |
| `proxy.limits.egress.pushSize` | 2 GiB | The files of [one push](../0009-credential-brokering/signing.md#the-start-of-a-push) | The push fails | One request |
| `proxy.limits.egress.pushTimeout` | 1 hour | The time of one push | The push fails | One request |
| `logs.limits.containerSize` | 50 MiB | Stored output of one container | The oldest goes | Nothing |
| `logs.limits.consoleSize` | 1 MiB | Stored text of the console | afakt drops the rest | Nothing |

This RFC proposes the names, the 2 processors, and the 64 starts a second. `main` has the 64 open connections, the size of a head, the times without those for a push, and the size of the console, all as fixed numbers.

- **Who raises `openConnections` raises `memory` too.** Each connection of a program needs up to 128 KiB for bytes on the way from the guest. With 64 of them and the calls, that's 10 MiB, and with 256 it's 34 MiB.
- **`startsPerSecond` replaces three limits.** RFC-0009 had separate numbers for requests with a credential, and the design of name lookups would need one more. One counter in one place, right before the work starts, covers them all.
- **Other designs have limits of their own.** The machine and its disks have [a fixed size](../../engineering/security/controls/fixed-machine-size.md). The file for audit records [has 64 MiB](../../engineering/architecture/audit/writing.md#limits), and there are at most 16,384 [names for each boot](../../engineering/architecture/workloads/network-egress.md#name-lookups).

### Limits in the server

**These protect all workloads, so they're only in the server's configuration,** under `workloads.limits.server`. A spec can't change them.

| Name | Default | Over it |
| --- | --- | --- |
| `model_requests` | 16 at a time for each workload | The next one fails |
| `model_memory` | 128 MiB for each workload | The next model request fails |
| `model_memory_total` | 512 MiB for all workloads | The same |
| `other_requests` | 32 at a time for each workload (proposed) | The next one waits |
| `signature_burst` | 200 signatures at once for each workload (proposed) | The next one waits |
| `signatures_per_second` | 1 a second after that (proposed) | The same |

### Fixed numbers

These are the numbers of the guest-proxy connection. A message has at most 64 KiB, and a frame 16 KiB. Each stream has a window of 64 KiB, and the host makes at most 16 calls at a time. The frame counter has fixed numbers too. **No honest program can get to these numbers,** so nobody has a reason to change them. A stream with a full window only waits. The rest needs a changed guest agent.

## Limits and the guest-proxy connection

**Does a limit that only slows or refuses something also break the one connection that commands use? No.** The table's last column says what each limit ends. That's one request or one connection of a program, and for the memory it's the workload. **Only a limit that an honest program can't get to may end the shared connection.** The proxy's memory follows that rule too. Each buffer in it has a limit, and the test shows that their sum stays below 256 MiB.

**Egress can't use up the room of the calls.** Its streams have a count of their own, and the window of the connection has room for all streams. In a trial with virtual machines on Linux, 16 streams sent at full speed, and nobody read 16 others. Meanwhile, 99% of 1,000 calls took at most 2.2 ms.

### The frame counter

**No honest guest may trip the counter, because that ends the workload.** With [the guest's HTTP API](processes.md#needs-of-the-guests-http-api), `main`'s fixed numbers would do it. In the same trial, an honest guest at full load sent up to 13,900 `HEADERS` frames a second, and `main` allows 512. A counter from the trial replaces them. Since the host starts everything with that API, **its own frames pay for the guest's:**

| The host sends | That pays for |
| --- | --- |
| A new stream | Two `HEADERS` and one `RST_STREAM` |
| A `PING` | One answer |
| 2 KiB of data | One `WINDOW_UPDATE` |

At most 256 unpaid frames a second may arrive, of all kinds together, and fewer of some kinds. The honest guest had at most 1. Frames with data in them are the windows' job, and not the counter's. A frame for a stream that isn't open also ends the workload, and so does a setting for frames above 16 KiB.

In the trial, each flood of frames ended within 42 ms.

**For the first version, afakt doesn't need this counter.**

### A second connection for calls

**It stays the fallback, and the [test](#test) decides.** Calls get a connection of their own if a command doesn't answer during one of the attacks there. Windows, streams, and frames are then separate. Both connections still use the same memory and processors of the proxy.

**Nobody has measured any of this** on macOS or Windows, or with the real supervisor and server.

## Each attack

| Attack | What's shared | What stops it |
| --- | --- | --- |
| **Connections** | Open files, and the router's table of connections | `openConnections` and `startsPerSecond`. On `main`, a hostile guest can open 512 a second, and the host looks up a name for each |
| **Frames that cost much and carry little** | Processors | The frame counter stops the known ones, and `cpus` the unknown. [Go's holes of this year](ranking.md#evidence-for-the-hypothesis) were unknown ones |
| **Answers without an end** | Memory, and the disk for logs | The size of a message, and the limits on logs. The host reads at most as much as it stores |
| **Slow reading and slow sending** | Places for connections, and memory | The windows and the time limits. The windows of all streams fit into the connection's window, so streams that stand still can't hold up a call |
| **A guest that doesn't read at all** | Nothing | Commands into this workload wait. A destroy doesn't use the connection |
| **Name lookups** | The proxy-server connection, and the server's resolver | `startsPerSecond` and `other_requests`. A workload also has at most 16,384 names for each boot |
| **Requests for a signature** | The server's disk, because each one gets a record | The limits on signatures. A day without a pause makes about 86,600 records |
| **Log lines** | The disk | The limits on logs. For connections that fail, `main` writes [100 lines in 10 minutes](../../engineering/architecture/workloads/network-egress.md#in-the-first-iteration), and for each rule about addresses 1,000 in all |
| **Requests with a credential** | The site's limit for that secret, with every other workload that has it | **Nothing reliable,** see below |
| **Model requests** | The server's memory for them, and the account | The limits on model requests in the server |

## What stays

- **A guest can use up a site's limit for a secret.** GitHub allows an App's installation [5,000 to 15,000 calls an hour](../../../../../constraints/github-call-limit.yaml), and 64 a second would be 230,400. A lower default would stop honest installs of packages long before it stops an attacker. The remedy is a secret of its own for work that nobody trusts. RFC-0009 accepts this already.
- **A group of four hostile workloads can fill the server's memory for model requests.** Each upload ends after 5 minutes, but they can start the next one. Other workloads get errors for model requests until somebody ends one of the four. This is the one attack here that gets to other workloads through the server.
- **A guest can fill the internet connection.** A limit on the speed would slow each honest download. The design has [a later one](../../engineering/architecture/workloads/containment.md#traffic-limits) for each workload.
- **A workload that ends is work lost.** A hostile guest can do that anyway.

## Test

A hostile guest runs each attack for 60 seconds, on each system. A second workload and the server run beside it.

- **Pass in the second workload:** each command answers within 1 second. Its model requests work too.
- **Pass in the hostile workload:** a command answers too, during each attack that a program can run without changing the guest agent. A changed agent can always refuse an answer.
- **Pass on the host:** the proxy stays below 256 MiB and 2 processors. A destroy of the hostile workload takes less than 1 second.
- **An attack counts only if it hurts without its limit,** because a pass doesn't prove anything otherwise.
