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
| Does | Starts, pauses, and destroys the virtual machine. Keeps the lease and the time limits. Starts and ends the proxy. Serves the control socket. Writes the workload's files | Reads everything from the guest. Starts and watches the containers. Checks each name, address, and rule, and connects. Adds brokered credentials. Has the link to the server |
| Holds | The machine, the folder, the control key, the quarantine flag | The host's key of the guest connection, the key of the link, the key of the workload's certificate authority, and the values of the instance's entries. They're only in memory |
| Can't | Read a byte from the guest, because it hands the socket over first | Open a file, start a program, or reach the control socket |
| Number | One for each instance | One for each instance |

**afakt doesn't have a process that only sends.** A third one between the proxy and the network would only help after a takeover, and each byte would pass through it again. The hypervisor process doesn't change, and has [its own sandbox](../../engineering/architecture/workloads/vm-hardening.md#hypervisor-process).

**Why two processes, and not one?** The supervisor has to end a machine when the proxy hangs, and it needs files and the hypervisor. The process that reads hostile bytes doesn't need them. If one process has both jobs, a sandbox has to leave it those rights.

## Sockets that the supervisor hands over

The proxy opens each connection to the outside itself. Some sockets come from the supervisor instead, because a sandbox that allowed them would allow more:

| Socket | Who opens it | Why not the proxy |
| --- | --- | --- |
| The guest's connection | The guest dials, and the supervisor accepts | It belongs to the hypervisor's driver |
| The link to the server | The supervisor connects, and the proxy encrypts it | On one computer, the server listens on a Unix socket. A sandbox on Linux that allows Unix sockets allows each of them, also the one that starts programs through systemd |
| A stream on the control socket, such as `exec` with `--local` | The `afakt` command, and the supervisor accepts | The supervisor checks the control key first |

The supervisor reads nothing from the guest's socket and nothing from the link. After the handover, the bytes go straight to the proxy.

| System | How a socket gets there |
| --- | --- |
| Linux | The hypervisor connects to a Unix socket of the supervisor. The supervisor sends the accepted socket with [`SCM_RIGHTS`](https://man7.org/linux/man-pages/man7/unix.7.html) over a pair of Unix sockets that both have from the start |
| macOS | The supervisor gets an [object with the connection](https://developer.apple.com/documentation/virtualization/vzvirtiosocketconnection) from Apple's framework. It sends a copy of its file descriptor in the same way, and keeps the object until the instance ends |
| Windows | [`WSADuplicateSocket`](https://learn.microsoft.com/en-us/windows/win32/api/winsock2/nf-winsock2-wsaduplicatesocketw) makes a copy for the proxy's process, whose description goes through a pipe. Nobody has tried it with a Hyper-V socket and this sandbox, so it's [open](steps.md#trials) |

- **The supervisor accepts until the proxy reports a sign-in.** It hands over each new connection, at most four at a time. After the sign-in it closes the port, as [one connection for each boot](../../engineering/security/controls/one-connection-per-boot.md) requires.
- **When the link breaks, the proxy requests a new socket.** The supervisor waits between tries, from 100 milliseconds up to 5 seconds (proposed).
- **The code** for the handover is one package below `internal/driver`, with one file for each system where they differ. The code for each sandbox belongs to the driver of its system. A shared package that picks between systems isn't necessary.

## Information from the supervisor

Ordinary Go code reads files and calls the system in places that are easy to miss. In a sandbox without files, that fails. The supervisor sends the proxy this information through the pipe instead:

| The proxy needs | Today it comes from | Then |
| --- | --- | --- |
| The computer's own addresses and networks, for the [deny list](../../engineering/architecture/workloads/network-egress.md#built-in-deny-list) | A call to the system at each check | The supervisor sends the list at the start and once a second (proposed), with the server's addresses in it. Without a list, or with one older than 5 seconds, the proxy refuses every connection |
| The addresses of the computer's name servers | The system's resolver | The supervisor sends them with that list. The proxy only needs them [without a resolver in the server](#name-lookups) |
| The authorities that sign certificates of websites | Files or services of the system | Mozilla's list, [built into the program](https://pkg.go.dev/golang.org/x/crypto/x509roots/fallback). An authority that a person added to the computer comes later |
| The host's certificate for the guest connection | The supervisor makes it, because its other half goes into the boot files | The same, through the pipe |
| The list of entries, and later the network rules | Nothing yet | The server sends both over the link |

## The sandbox on each system

As in [today's design](../../engineering/architecture/workloads/vm-hardening.md#proxy), a virtual machine doesn't start before the proxy is in its sandbox. The network is new. Until now, the sandbox refused every connection.

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Made of | An allow list of system calls, and Landlock, with a rule set that doesn't grant any file | A profile that denies by default | A less privileged AppContainer and a job object |
| New for connecting | `socket` for TCP and UDP over IPv4 and IPv6, `connect`, `sendto`, and `sendmsg` | Outgoing IP connections, but none to the computer itself | The capability `internetClient`. A workload with `--allow-private` also gets `privateNetworkClientServer` |
| Still refused | Unix sockets, `netlink`, `vsock`, raw sockets, and `io_uring` | Unix sockets, and any listener | Loopback, which Windows [blocks for such programs](https://learn.microsoft.com/en-us/windows/uwp/communication/interprocess-communication) |
| Can it tell addresses apart? | No. [Landlock only knows ports](../../../../../constraints/landlock-no-addresses.yaml), and a filter can't read an address | Only the computer itself from all others | Yes: [the internet from the local network](https://learn.microsoft.com/en-us/windows/apps/package-and-deploy/app-capability-declarations) |
| **A proxy that a guest took over reaches** | Every address, also services on the computer | Every other computer, also in private networks | The internet |

**Chromium is the precedent for a sandboxed process that connects by itself.** Its network process has a [profile on macOS](https://chromium.googlesource.com/chromium/src/+/1d47763938701f884062d72f682dde61db0f79ac/sandbox/policy/mac/network.sb) with outgoing TCP and UDP. It has a [filter for Linux](https://chromium.googlesource.com/chromium/src/+/1d47763938701f884062d72f682dde61db0f79ac/sandbox/policy/linux/bpf_network_policy_linux.cc) that allows `socket` for only some families, and [an AppContainer with `internetClient`](https://chromium.googlesource.com/chromium/src/+/1d47763938701f884062d72f682dde61db0f79ac/sandbox/policy/win/sandbox_win.cc) on Windows. Its rules allow more than these, such as some files. Nobody has tried the stricter ones here yet.

**The pipe to the supervisor belongs to the sandbox.** A supervisor that believed anything from it would be the way out. For that reason, there's only a small fixed set of messages, each with a size limit. The supervisor doesn't take a path or a command from any of them:

| From the supervisor | From the proxy |
| --- | --- |
| The keys and settings of this boot | That the sandbox is on, before any socket arrives |
| A socket, with its kind | That the guest has signed in, and a request for a new link |
| Addresses, networks, and name servers | A request for the link's certificate |
| Block the network, or lift the block | Contents for a log, an audit record, or the loop's state |
| Notice that the end comes in a moment | The end of the main containers, with their status |

### Services on a Linux computer

**This is the gap that matters most.** The server's built-in Temporal listens on loopback [without a sign-in](../../engineering/security/threat-model/02-architecture.md#links), and whoever connects to it [can start agents, and read the prompts and results of others](../../engineering/security/assumptions/trusted-computers.md#if-its-wrong). On Linux, a guest that took over the proxy could do that. It would then get out of its own workload, although it can't open a file on the computer.

Landlock can close it for afakt's own services. It gets a rule for every TCP port but theirs. [One rule covers one port](../../../../../constraints/landlock-single-ports.yaml), so that's about 65,500 rules. In a guest, about 27,000 more rules [took 55 milliseconds](../../engineering/architecture/workloads/network-egress.md#number-of-connections), which makes about 0.13 seconds for 65,500. A trial has to confirm that. The proxy itself never needs these ports, because no workload may connect to the computer's own addresses.

Other services that trust the whole computer, such as a database without a password, stay within reach. The operator accepted that with the network rules.

## The link to the server

**The proxy is one end of the link, and the server is the other.** Both show a certificate, even on one computer.

1. The proxy makes a key in its memory, and sends a certificate request through the supervisor.
2. From the supervisor, it goes to the worker and on to the server. For a workload with `--local`, the supervisor sends it to the server on the same computer itself, at the socket that only the user's own programs can open.
3. In its records, the server finds the instance, and signs a certificate for it. A name in the request doesn't count.
4. With this certificate and the server's authority, the proxy starts Transport Layer Security (TLS) 1.3 on the socket from the supervisor.

- **The certificate has the workload's ID and the number of its instance.** It replaces the workload's ID in a header, which the server believes today, and the [key for each boot](../0009-credential-brokering/security.md#the-link-to-the-server) of RFC-0009.
- **It lasts for about an hour,** and the proxy renews it over the link. After a long sleep, it goes through the supervisor again.
- **The server refuses an ended instance** at once, whatever its certificate says.
- **Everything uses this one connection:** model requests, grants, name lookups, rules, audit records, commands, and published ports.
- **The server still limits each link to its one workload.** A trick that turns the proxy against the server must not affect another workload.

A workload with `--local` doesn't need a server or a link, [as before](../../../../../requirements/command-line-tool/workload-commands/local-without-server.yaml), unless it has a model profile or `credentials`.

## Name lookups

1. A program sends its query to the guest agent, and can use DNS over HTTPS for it. From there, it goes to the proxy.
2. For names under `afakt.internal`, the proxy has a table. It checks any other name against the rules, before somebody else hears of it.
3. Over the link, the query gets to the server, whose resolver answers.
4. **Every address in the answer gets a check** in the proxy. One refused address refuses the name.
5. The guest gets a [virtual IP address](../../engineering/architecture/workloads/network-egress.md#name-lookups). The proxy keeps the real ones, and connects only to those.

| Situation | What happens |
| --- | --- |
| The server is away | The proxy goes on using answers that it has, for up to 5 minutes after they expire. A new name waits for the link for up to 4 seconds, and then gets `SERVFAIL`. The usual C library gives up on a server [after 5 seconds](https://man7.org/linux/man-pages/man5/resolv.conf.5.html), so this answer comes first |
| The server doesn't have a resolver yet | The proxy sends the query to the computer's name servers itself, with the same code for messages and checks. It has their addresses from the supervisor |
| A workload without a server | The same, and it stays that way |

- **A workload with a server never falls back to the computer's name servers,** once the server has a resolver. Otherwise, one name could have two answers, depending on the time.
- **That's a job for the proxy, and not for the supervisor.** Anybody can run a name server and choose its answers. They're hostile input too, and belong in the sandbox.
- **Names from the computer's `hosts` file and from `.local` don't work.** They almost always lead to private addresses, which afakt refuses anyway. The exception is a private address that a person allowed, and that one has no name.

## Records and logs

The proxy knows what happened, and the supervisor has the disk. An [audit record](../../engineering/architecture/audit/writing.md) of a connection takes this way:

1. The proxy sends the record's content through the pipe.
2. The supervisor adds the number, and the fingerprint of the record before. Then it writes the line without a look at the content, and waits until that's on the disk.
3. It answers with the finished line. Only now does the proxy connect.
4. Once a second, the proxy sends the new lines to the server. After the server's answer, it tells the supervisor which ones it can delete.

At the end, the worker sends the remaining lines to the server, as in today's design. If the supervisor had to end the proxy by force, it writes a record of that itself. The outcome of each open connection stays `unknown`. Logs and the loop's state need only step 1 and a plain write.

## Death of a process

| What ends | What happens to the rest |
| --- | --- |
| **Proxy** | Its connections end with it. A guest [signs in once for each boot](../../engineering/security/controls/one-connection-per-boot.md) and can't come back. The supervisor destroys the virtual machine and reports the instance as `Lost`. During a quarantine, it leaves the machine paused |
| **Supervisor** | The virtual machine ends [with it](../../engineering/architecture/workloads/supervision.md#dead-processes). The proxy's pipe closes, and it exits. Linux also sends it a signal, and on Windows the job object ends it. On macOS, a proxy can run on if it hangs, or if a guest took it over. The worker or the next `afakt` command kills it |
| **Hypervisor process** | The supervisor gives the proxy 1 second to hand over the last log lines and records. Then it kills the proxy and writes the end |
| **Server** | The containers run on, and so do connections to sites. Model requests, signatures, and new names fail. Brokered requests [go on for up to 5 minutes](credentials.md#while-the-server-is-away). The proxy requests a new link until it has one |
| **Worker** | Nothing. The supervisor runs on, and [the next worker takes over](../../engineering/architecture/workloads/supervision.md#adoption) |

**On macOS, a proxy without its supervisor now has a network.** Until now, it had no connection of its own. An honest one exits. It stays on purpose only after a takeover. Its certificate ends within the hour, and the server refuses it as soon as it knows about the end.

## Cutting a workload off

**The end of the proxy cuts everything.** Each connection of the workload ends in that process, so the other parts don't have to close one. The supervisor's own copy of the guest's socket goes with the machine.

| Step | Who | How |
| --- | --- | --- |
| Destroy | Supervisor | Kills the hypervisor process and the proxy, and then answers. It asks neither one |
| Quarantine | Supervisor | Writes the flag and pauses the machine. Then it kills the proxy, which ends the traffic, the link, and the session in one step. It saves memory and disks, and at last destroys the machine |
| | Server | Revokes the launch, the certificate, and the tokens that it requested for the instance |
| Block the network | Proxy, on an order through the supervisor | Resets each connection, and refuses new ones and name lookups. Commands go on. Without an answer in 1 second, the supervisor kills it |
| End of the time limit | Supervisor | As a destroy. The proxy has no say |

- **These orders still come through the control socket,** from the worker or from `afakt`. The reason is a new one: they have to work while the proxy hangs, and while the link is down.
- **Lifting a quarantine isn't possible with this.** It already isn't, because the guest can't sign in a second time. Both come back together with a [second session](../../engineering/architecture/workloads/containment.md#lift-a-quarantine).

## Needs of the guest's HTTP API

That API has a design of its own: the guest opens one connection and then serves HTTP on it, with the proxy as the client. For this RFC, it has to allow the following:

1. One host process accepts the connection and gives it to another, before either reads a byte.
2. Both ends show their certificates of this boot. The proxy has the host's.
3. A connection of a program arrives as an event, with an ID, the protocol, the name or the address, and the port. The proxy then opens a stream for that ID, or answers with a refusal.
4. The program's bytes stay in the guest until the proxy has opened that stream.
5. For a name lookup, the whole DNS message goes in each direction.
6. During a block of the network, the proxy can refuse such events with one message.
7. Events have a limit on their size. Another one limits the number that wait.

**The sides of HTTP/2 swap with this API.** The host's [limits on frames](../../engineering/security/controls/guest-message-limits.md) guard a server against a hostile client today. Then a client needs the same protection against a hostile server, and the [tests](steps.md#trials) have to run again that way.
