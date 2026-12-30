---
type: RFC Page
title: The processes and their sandboxes
description: What the supervisor and the workload proxy each do, hold, and can't do on Linux, macOS, and Windows, how sockets get to the proxy, and what happens when a process ends.
x-afakt-id: 01mb38ej1re4qs773v43dfg6dk
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-30T10:38:04Z"
x-afakt-relations: {part-of: [index.md]}
tags: [workloads, security]
sidebar: {label: Processes, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The processes and their sandboxes

## Who does what

| | Supervisor, `afakt-workload` | Workload proxy, `afakt-workload-proxy` |
| --- | --- | --- |
| Does | Starts, pauses, and destroys the virtual machine. Keeps the lease and the time limits. Starts and ends the proxy. Serves the control socket. Writes the workload's files. Gets the credentials from the server | Reads everything from the guest. Starts and watches the containers. Checks each name, address, and rule, and connects. Adds the credentials |
| Holds | The machine, the folder, the control key, the quarantine flag, and the keys of this boot | The keys of this boot that it uses, and the values of the instance's entries. They're only in memory |
| Doesn't | Read a byte from the guest, or keep a credential | Open a file, start a program, or reach the control socket |
| Number | One for each instance | One for each instance |

**afakt doesn't have a process that only sends.** The hypervisor process doesn't change, and has [its own sandbox](../../engineering/architecture/workloads/vm-hardening.md#hypervisor-process). [Machinery](machinery.md#two-processes) says what the split still gives.

## Sockets that the supervisor hands over

The proxy opens each connection to a site itself. It gets three kinds of socket from the supervisor:

| Socket | Who opens it | Why not the proxy |
| --- | --- | --- |
| The guest's connection | The guest dials, and the supervisor accepts | It belongs to the hypervisor's driver |
| The proxy's link to the server | The supervisor connects, and the proxy encrypts it | On one computer, the server listens on a Unix socket, which is a file |
| A stream on the control socket, such as `exec` | The worker, and the supervisor accepts | The supervisor checks the control key first |

The supervisor reads nothing from the first two. After the handover, the bytes go straight to the proxy.

| System | How a socket gets there |
| --- | --- |
| Linux | The hypervisor connects to a Unix socket of the supervisor. The supervisor sends the accepted socket with [`SCM_RIGHTS`](https://man7.org/linux/man-pages/man7/unix.7.html) over a pair of Unix sockets that both have from the start |
| macOS | The supervisor gets an [object with the connection](https://developer.apple.com/documentation/virtualization/vzvirtiosocketconnection) from Apple's framework. It sends a copy of its file descriptor in the same way, and keeps the object until the instance ends |
| Windows | [`WSADuplicateSocket`](https://learn.microsoft.com/en-us/windows/win32/api/winsock2/nf-winsock2-wsaduplicatesocketw) makes a copy for the proxy's process, whose description goes through a pipe. Nobody has tried it with a Hyper-V socket and this sandbox, so it's [open](steps.md#trials) |

- **The supervisor accepts until the proxy reports a sign-in.** It hands over each new connection, at most ten a second and four at a time, as `main` does. After the sign-in it closes the port, as [one connection for each boot](../../engineering/security/controls/one-connection-per-boot.md) requires.
- **The code** for the handover belongs to the driver of each system. A shared package that picks between systems isn't necessary.

## Information from the supervisor

This page calls the private channel between the two processes the **pipe**. Go code reads files and calls the system in places that are easy to miss. In the sandbox, that fails. For each of these cases, the supervisor sends the proxy what it needs:

| The proxy needs | Then |
| --- | --- |
| The computer's own addresses and networks, for the [deny list](../../engineering/architecture/workloads/network-egress.md#built-in-deny-list) | The supervisor sends them at the start, and again when they change. It looks once a second (proposed). Without a list, the proxy refuses every connection |
| The addresses of the computer's name servers | In the same message. The proxy only needs them [without a resolver in the server](#name-lookups) |
| The authorities that sign certificates of websites | Mozilla's list, [built into the program](https://pkg.go.dev/golang.org/x/crypto/x509roots/fallback). An authority that a person added to the computer comes later |
| The keys of this boot, for the guest connection, the workload's certificate authority, and its own link | The supervisor makes them all and sends them at the start |
| The values of the entries, and later the network rules | The supervisor passes them on [as the server sends them](credentials.md#the-way-of-a-credential) |

The proxy sends back a small fixed set of messages. Some report that the sandbox is on, that the guest has signed in, or that a main container has ended. Others have contents for a log or a record, and one requests a new link. The supervisor never takes a path or a command from them.

## The sandbox on each system

As in [today's design](../../engineering/architecture/workloads/vm-hardening.md#proxy), a virtual machine doesn't start before the proxy is in its sandbox. This section shows the later design, because the first version has no sandbox and [starts the machine first](steps.md#order-of-the-start). The network is new. Until now, the sandbox refused every connection.

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Made of | An allow list of system calls, and Landlock, with a rule set that doesn't grant any file | A profile that denies by default | A less privileged AppContainer and a job object |
| New for connecting | `socket` for TCP and UDP over IPv4 and IPv6, `connect`, `sendto`, and `sendmsg` | Outgoing IP connections | The capabilities `internetClient` and `privateNetworkClientServer` |
| Still refused | Files, programs, Unix sockets, `netlink`, `vsock`, raw sockets, and `io_uring` | Files, programs, Unix sockets, and any listener | The person's files, and programs. Windows also [blocks loopback](https://learn.microsoft.com/en-us/windows/uwp/communication/interprocess-communication) for such a process |
| Memory | 256 MiB, by cgroup | 256 MiB, by `taskpolicy` | 256 MiB, by the job object |

**The sandbox doesn't sort addresses.** That's the proxy's job, and a second check would only help after a takeover.

**Chromium is the precedent for a sandboxed process that connects by itself.** Its network process has a [profile on macOS](https://chromium.googlesource.com/chromium/src/+/1d47763938701f884062d72f682dde61db0f79ac/sandbox/policy/mac/network.sb), a [filter on Linux](https://chromium.googlesource.com/chromium/src/+/1d47763938701f884062d72f682dde61db0f79ac/sandbox/policy/linux/bpf_network_policy_linux.cc), and [an AppContainer on Windows](https://chromium.googlesource.com/chromium/src/+/1d47763938701f884062d72f682dde61db0f79ac/sandbox/policy/win/sandbox_win.cc). Its rules allow more than these, such as some files. Nobody has tried the stricter ones here yet.

## The links to the server

**Each process has one link,** HTTP/2 with Transport Layer Security (TLS) 1.3, also on one computer. Both ends show a certificate.

| Link of | Carries |
| --- | --- |
| Supervisor | Everything from afakt itself. That's each value with its renewal and its end, and also the network rules and the audit records |
| Proxy | The guest's model requests, signatures, and name lookups. Also the commands and published ports that the server opens |

**The second link has an ordinary reason.** A guest can fill the proxy's link with its own requests. The order to take a credential back then still gets through on the other one.

1. The supervisor makes two keys in memory, one for each link, and sends one request for both certificates. It goes to the worker and on to the server.
2. In its records, the server finds the instance and signs both. A name in the request doesn't count.
3. The proxy gets its key and certificate through the pipe.

- **A certificate has the workload's ID, the number of its instance, and which of the two processes it's for.** It replaces the workload's ID in a header, which the server believes today, and the [key for each boot](../0009-credential-brokering/security.md#the-link-to-the-server) of RFC-0009. The server gives values only on the supervisor's link.
- **It lasts for about an hour.** The supervisor renews both over its link. After a long sleep, it goes through the worker again.
- **The server refuses an ended instance** at once, whatever its certificate says.
- **Each link leads to one workload's rights only.** A trick that turns the proxy against the server must not affect another workload.
- **When a link breaks,** the supervisor dials again, after 100 milliseconds at first and then up to every 5 seconds (proposed). It hands the proxy's new socket over.

**Workloads always have a server.** By the operator's decision, each one starts through a server and a worker, also on one computer, and the flag `--local` goes. An approved requirement, [`local-without-server`](../../../../../requirements/command-line-tool/workload-commands/local-without-server.yaml), still says the opposite. It changes together with the design of workloads, and not with this RFC.

## Name lookups

1. A program sends its query to the guest agent. From there, the whole DNS message goes to the proxy.
2. For names under `afakt.internal`, the proxy has a table. It checks any other name against the rules, before somebody else hears of it.
3. Over the proxy's link, the query gets to the server's resolver.
4. **Every address in the answer gets a check** in the proxy. One refused address refuses the name.
5. The guest gets a [virtual IP address](../../engineering/architecture/workloads/network-egress.md#name-lookups). The proxy keeps the real ones, and connects only to those.

| Situation | What happens |
| --- | --- |
| The server is away | The proxy goes on using answers that it has, for up to 5 minutes after they expire. A new name waits for the link for up to 4 seconds, and then gets `SERVFAIL`. The usual C library gives up on a server [after 5 seconds](https://man7.org/linux/man-pages/man5/resolv.conf.5.html), so this answer comes first |
| The server doesn't have a resolver yet | The proxy sends the query to the computer's name servers itself, and checks the answer with the same code |

- **A workload never falls back to the computer's name servers,** once the server has a resolver. Otherwise, one name could have two answers, depending on the time.
- **Names from the computer's `hosts` file and from `.local` don't work.** They almost always lead to private addresses, which afakt refuses anyway.

## Records and logs

The proxy knows what happened, and the supervisor has the disk and the link for records. An [audit record](../../engineering/architecture/audit/writing.md) of a connection takes this way:

1. The proxy sends the record's content through the pipe.
2. The supervisor doesn't look at the content. It adds the number, and the fingerprint of the record before. Then it writes the line, and waits until that's on the disk.
3. It answers. Only now does the proxy connect.
4. Once a second, the supervisor sends the new lines to the server. It deletes them after the server's answer.

Logs and the loop's state need only step 1 and a plain write.

## Death of a process

| What ends | What happens to the rest |
| --- | --- |
| **Proxy** | Its connections end with it, and its copy of each value. A guest [signs in once for each boot](../../engineering/security/controls/one-connection-per-boot.md) and can't come back. Until the step for [a second session](steps.md#the-steps), the supervisor destroys the virtual machine and reports the instance as `Lost`. After it, the [30 seconds](#a-broken-guest-connection) apply. During a quarantine, it leaves the machine paused |
| **Supervisor** | The virtual machine ends [with it](../../engineering/architecture/workloads/supervision.md#dead-processes). The proxy's pipe closes, and it exits. Linux also sends it a signal, and on Windows the job object ends it. On macOS, a proxy that hangs can run on, until the worker or the next `afakt` command kills it |
| **Hypervisor process** | The supervisor gives the proxy 1 second to hand over the last log lines and records. Then it kills the proxy and writes the end |
| **Server** | The containers run on, and so do connections to sites. Model requests, signatures, and new names fail. Brokered requests [go on for up to 5 minutes](credentials.md#while-the-server-is-away). The supervisor dials both links until they're back |
| **Worker** | Nothing. The supervisor runs on, and [the next worker takes over](../../engineering/architecture/workloads/supervision.md#adoption) |

### A broken guest connection

**An approved requirement gives the workload [30 seconds](../../../../../requirements/supervisor/connection-comes-back.yaml)** if the connection breaks while the virtual machine still runs, without the time that the computer sleeps. Neither `main` nor the first version fulfills it, because a guest signs in once for each boot. The step for a second session does:

1. The supervisor keeps the virtual machine running, and accepts connections again.
2. If the proxy ended, a new one starts. Its values come from the server again, because the supervisor didn't keep them.
3. The guest's next connection goes to the proxy. On it, the guest shows that it's still the same boot.
4. If no connection comes in time, it destroys the machine and reports the instance as `Lost`.

A connection to a site ends with the old proxy. Programs have to open it again.

### Suspended instances

**A suspended instance has no processes.** For its [saved memory](../../engineering/architecture/workloads/kept-files.md#saved-memory), the supervisor writes the keys of the boot into the encrypted file, as in today's design. A value is never in there. After the resume, the new supervisor requests each one again.

## Cutting a workload off

**The end of the proxy cuts everything.** Each connection of the workload ends in that process, so no other part has to close one.

| Step | Who | How |
| --- | --- | --- |
| Destroy | Supervisor | Kills the hypervisor process and the proxy, and then answers. It asks neither one |
| Quarantine | Supervisor | Writes the flag and pauses the machine. Then it kills the proxy, which ends the traffic and the session in one step. It saves memory and disks, and at last destroys the machine |
| | Server | Revokes the launch, both certificates, and the tokens that it requested for the instance |
| Block the network | Proxy, on an order through the supervisor | Resets each connection, and refuses new ones and name lookups. Commands go on. Without an answer in 1 second, the supervisor kills it |
| End of the time limit | Supervisor | As a destroy. The proxy has no say |

- **These orders still come through the control socket,** from the worker, because they have to work while the proxy hangs. That socket also works for the worker while the server is away. A person's order needs the server.
- **Lifting a quarantine isn't possible with this.** It already isn't, because the guest can't sign in a second time. Both come back together with a [second session](../../engineering/architecture/workloads/containment.md#lift-a-quarantine).

## Needs of the guest's HTTP API

That API has a design of its own: the guest opens one connection and then serves HTTP on it, with the proxy as the client. For this RFC, it has to allow the following:

1. One host process accepts the connection and gives it to another, before either reads a byte.
2. Both ends show their certificates of this boot.
3. A connection of a program arrives as an event, with an ID, the protocol, the name or the address, and the port. The proxy then opens a stream for that ID, or answers with a refusal.
4. The program's bytes stay in the guest until the proxy has opened that stream. A proxy that waits then slows the guest down, and the host doesn't have to store anything.
5. For a name lookup, the whole DNS message goes in each direction.
6. A request to the SSH agent goes through as one message of at most 16 KiB, and its answer too.
7. During a block of the network, the proxy can refuse such events with one message.
8. Each event, head, and answer has a limit on its size, and so does the number of events that wait. The [table of crossings](crossings.md) has the numbers.

**The sides of HTTP/2 swap with this API.** The host's [limits on frames](../../engineering/security/controls/guest-message-limits.md) guard a server against a hostile client today. Then a client needs the same protection against a hostile server, and the [tests](steps.md#trials) have to run again that way.
