---
type: RFC Page
title: Floods
description: What a hostile guest can use up outside its virtual machine, and the fixed limits of a workload. Also says when afakt slows a guest down and when it ends the workload.
x-afakt-id: 01mb3ck77xetjanwj9xafeebs6
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T11:50:31Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Floods, order: 5}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Floods

**A hostile guest may ruin its own workload.** The computer, the server, and the other workloads have to run as before. For that, each limit here protects a part that workloads share.

## Slow down or end?

That depends on whether an honest program could do it by accident:

| | What afakt does | Example |
| --- | --- | --- |
| **Yes, by going too fast** | **It slows the guest down.** The request waits in the guest, and the program sees a slow network | A script with 200 short connections a second, a large rebase, or a program that prints without a pause |
| **Yes, by keeping too much open** | **It refuses the next one.** To wait could mean forever, and a program that hangs is [worse than one that fails](../../engineering/architecture/workloads/network-egress.md#limits) | A program that opens 65 connections and keeps them |
| **No, only a changed guest agent can** | **It ends the workload,** with the reason in its status | 5,000 empty frames a second, an answer to no call, or a message of 1 MiB |

Waiting costs the host nothing, because the bytes [stay in the guest](processes.md#needs-of-the-guests-http-api). There's no list of offenses and no score. Today, the guest resets a new connection over the rate, so that part changes.

## Limits of a workload

**The limits are the same for every workload.** Nobody can set them, and none depends on the profile.

| | Limit | Protects | Over it | On `main` |
| --- | --- | --- | --- | --- |
| 1 | **256 MiB of memory** for the proxy | The computer's memory | The system ends the proxy, and the workload with it | No |
| 2 | **2 processors** for the proxy (proposed), with Go's own setting `GOMAXPROCS`, which works on each system | The computer's processors | The workload's network gets slower | No |
| 3 | **64 open connections, and 64 starts a second** (proposed). A start is a new connection, a name lookup, or a brokered request | Open files, the link to the server with its resolver, and the router | One more open connection fails. Over the rate, it waits | The first number. The second one only in the guest |
| 4 | **The frames** of the `Guard`: 4,096 a second without data, and lower ones for some kinds | Processor time in Go's HTTP/2 | The workload ends | Yes |
| 5 | **64 KiB** for each message, each head, and the bytes on the way for each stream | Memory | A stream waits, and a head gets an error. A longer message ends the workload | Yes |
| 6 | **Time:** 10 seconds for a head, and 2 minutes for a write that can't go on. 5 minutes for the model and brokered hosts | Places that a slow reader or sender keeps | That connection resets | Yes, apart from brokered hosts |
| 7 | **The disk:** 50 MiB of logs for each container, and 1 MiB for the console. The file for audit records [has 64 MiB](../../engineering/architecture/audit/writing.md#limits) | The computer's disk | The oldest log goes. Without room for a record, new connections fail | The console |
| 8 | **In the server:** 16 model requests at a time, and 32 other requests (proposed). 200 signatures at once, and then one a second (proposed) | The server's memory, database, and disk | One more model request fails. The rest waits | The model requests |

The machine and its disks have a fixed size already ([C11](../../engineering/security/controls/fixed-machine-size.md)).

**Limit 3 replaces three.** RFC-0009 has separate numbers for brokered requests, and the design of name lookups would need one more. One counter in one place, right before the work starts, covers them all.

## Each flood

| Flood | What's shared | What stops it |
| --- | --- | --- |
| **Connections** | Open files, and the router's table of connections | 3. On `main`, a hostile guest can open 512 a second, and the host looks up a name for each |
| **Frames that cost much and carry little** | Processors | 4 stops the known ones, and 2 the unknown. [Go's holes of this year](ranking.md#evidence-for-the-guess) were unknown ones |
| **Answers without an end** | Memory, and the disk for logs | 5 and 7. The host reads at most as much as it stores |
| **Slow reading and slow sending** | Places for connections, and memory | 5 and 6. The windows of all 144 streams fit into the connection's window. Streams that stand still then can't hold up a call. The flood test checks that, because the trial's control stream froze |
| **A guest that doesn't read at all** | Nothing | Commands into this workload wait. A destroy doesn't use the connection |
| **Name lookups** | The link, and the server's resolver | 3 and 8. A workload also has at most [16,384 names](../../engineering/architecture/workloads/network-egress.md#name-lookups) for each boot |
| **Requests for a signature** | The server's disk, because each one gets a record | 8. A day without a pause makes about 86,600 records |
| **Log lines** | The disk | 7. For connections that fail, `main` writes [100 lines in 10 minutes](../../engineering/architecture/workloads/network-egress.md#in-the-first-iteration), and for each rule about addresses 1,000 in all |
| **Brokered requests** | The site's limit for that secret, with every other workload that has it | **Nothing reliable,** see below |
| **Model requests** | The server's 512 MiB for them, and the account | 8, and 128 MiB for each workload |

## What stays

- **A guest can use up a site's limit for a secret.** GitHub allows an App's installation [5,000 to 15,000 calls an hour](../../../../../constraints/github-call-limit.yaml), and 64 a second would be 230,400. A lower limit would stop honest installs of packages long before it stops an attacker. The remedy is a secret of its own for work that nobody trusts. RFC-0009 accepts this already.
- **A group of four hostile workloads can fill the server's memory for model requests.** Each upload ends after 5 minutes, but they can start the next one. Other workloads get errors for model requests until somebody ends one of the four. This is the one flood here that gets to other workloads through the server.
- **A guest can fill the internet connection.** A limit on the speed would slow each honest download. The design has [a later one](../../engineering/architecture/workloads/containment.md#traffic-limits) for each workload.
- **A workload that ends is work lost.** A hostile guest can do that anyway.

## Test

A hostile guest runs each flood for 60 seconds, on each system. A second workload and the server run beside it.

- **Pass:** a command in the second workload answers within 1 second, each time. Its model requests work too. During the slow reading and slow sending, a command in the hostile workload also answers. The proxy stays below 256 MiB and 2 processors. A destroy of the hostile one takes less than 1 second.
- **A flood counts only if it hurts without its limit.** Otherwise a pass doesn't prove that the limit works.
