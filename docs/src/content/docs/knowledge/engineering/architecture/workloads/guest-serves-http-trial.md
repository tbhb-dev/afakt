---
type: Architecture
title: "Trial: the guest serves HTTP/2"
description: What a trial in real virtual machines showed about a guest that opens the one connection and is the HTTP/2 server on it, and what the host needs for that.
x-afakt-id: 01mb3dbhmrfcfaqv4vq6ky4red
x-afakt-architecture-status: draft
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T12:00:00Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 28}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Trial: the guest serves HTTP/2

In the [VM control API](vm-control-api.md), the guest dials and is the HTTP/2 client. [Network egress](network-egress.md) uses the same connection, with a `CONNECT` for each connection of a program. On December 30, 2026, a trial swapped the roles in HTTP. The guest still dials, but then the host sends the requests.

**This works in a virtual machine,** with two streams for each connection of a program, a `GET` and a `PUT`, and limits of afakt's own on the host. With 200 connections opened at once on a quiet computer, it's slower than a second connection with `CONNECT`.

Cloud Hypervisor ran afakt's kernel and base image. The launcher and the certificates were afakt's as well, but the supervisor and the guest agent weren't: the trial had small programs of its own for both, built with Go 1.27.5. Other work ran on the same computer. Only compare numbers within a table.

## Speed

Times are medians of three runs, in milliseconds.

| 1,000 small calls | p50 | p99 |
| --- | --- | --- |
| Nothing else going on | 0.08 | 0.29 |
| Beside 16 full streams from the guest | 0.83 | 2.67 |
| The same, and 16 streams that nobody reads | 0.86 | 2.19 |
| Beside 16 full streams to the guest | 1.25 | 3.60 |

Windows above 64 KiB for each stream moved no more data.

| From a program's `connect` to the server's first byte, p50 | A `GET` and a `PUT` | One `POST` | `CONNECT` on a second connection |
| --- | --- | --- | --- |
| One at a time | 0.27 | 0.25 | 0.23 |
| 200 at once | 13.76 | 7.92 | 6.89 |
| 200 at once, beside 16 full uploads | 8.92 | 7.53 | 28.93 |

Nobody knows yet what the time at 200 goes to. More CPUs for the guest didn't help, and neither did gathered writes on the host.

## Streams for a program's connection

| What TCP allows | Two streams | One stream | `CONNECT` |
| --- | --- | --- | --- |
| Much data both ways at once | Works | Works | Works |
| The server sends 64 MiB before it reads | Works | Hangs | Works |
| The program sends 64 MiB before it reads | Works | Works | Hangs |
| The program ends its output, then waits for the answer | Works | Reset | Works |
| The server ends its output, then goes on reading | Works | Works | Broken pipe |

With two streams, the answer to a `GET` has what the program sends, and the body of a `PUT` has what it receives. The end of each is the end of that direction. The hangs come from [golang/go#82615](https://github.com/golang/go/issues/82615). The `CONNECT` side was the trial's own, not the code on main.

## Name lookups

All lookups went over one stream, in the format of DNS over TCP. **None of 154,800 lookups got a wrong answer,** also with late answers, only 512 IDs, and a stream that broke every 50 milliseconds. A stub that reuses IDs at once and doesn't check the answers got 7,416 wrong of 30,000.

- The stub gives each query an ID of its own, and compares the question as well.
- An ID whose time ran out stays taken until its answer comes or the stream ends.
- After a break, the stub sends open queries again on the next stream. Without one, programs get `SERVFAIL` after the stub's limit.
- Each stream needs a new connection to the resolver, so that no late answer gets into the next one.

## A hostile guest

The trial had 42 cases, twice each. With Go's settings alone, most floods never ended:

| What the guest does | With Go alone | With limits of afakt's own |
| --- | --- | --- |
| Reports connections without end | Up to 787,000 goroutines and 4.6 GiB | 256 at once, then the host stops reading. 32 MiB |
| Sends an answer without end | 2.6 GiB, where the trial stopped it | Ends within 88 ms |
| Floods with `SETTINGS`, `PING`, resets, or empty data | 1.1 to 1.4 cores until the host closes the connection | Ends within 42 ms |
| Sends unknown frames | 30 million log lines in 6 seconds | Ends within 5 ms |
| Announces frames of 16 MiB | 512 KiB of memory for each upload | Refused at once |

## Settings and limits on the host

- **`http.Transport.NewClientConn`,** without a pool or `http.Client`. Those send refused requests again, try to dial, and follow redirects.
- **Go's settings:** turn compression off. Allow 32 KiB of response headers and frames of 16 KiB. The window of a stream is 64 KiB, and the connection's is the sum of all streams.
- **A frame counter in which the host's own frames pay for the guest's.** Each stream that the host opens pays for two header blocks and one reset, for example. An honest guest sent up to 13,900 header blocks in a second, and at most one unpaid frame.
- **Limits on each call with its body, on the size of each answer and line, and on open connections.** Go doesn't limit the streams of a client.
- **Closing the request's body to end a quiet stream.** Canceling its context alone left it open in every try.
- **No output from Go's `log` package,** because the transport has no logger of its own.

## The end of a session

| End | The host notices after |
| --- | --- |
| The guest closes | At most 3 ms |
| Something kills the hypervisor | At most 69 ms |
| The guest's kernel panics | About 1 s, the kernel's wait before its restart |
| The host pauses the machine | Never by itself |

With a limit of 2 seconds on writes, each of three busy machines lost its session in a pause of 5 seconds. Without one, all three went on. That supports the rule that [silence doesn't end a session](supervision.md#unresponsive-guest).

## What's open

- The same on macOS and Windows, above all how soon the host notices the end of a machine.
- The real supervisor, proxy, and guest agent, and a slow but honest guest.
- Calls that the host can repeat after a break.
- A first exchange of the boot ID and the build.
- The output of commands, with the exit code.
- DNS over HTTPS in the guest, and large answers.
