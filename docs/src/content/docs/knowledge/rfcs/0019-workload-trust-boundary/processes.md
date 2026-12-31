---
type: RFC Page
title: The processes and their sandboxes
description: What the supervisor and the workload proxy each do, hold, and can't do on Linux, macOS, and Windows, which data flows between them, and what happens when a process ends.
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
| Holds | The machine, the folder, the control key, the quarantine flag, the keys of this boot, and later its token for the server | The keys of this boot that it uses, later its own tokens, and the values of the instance's entries. They're only in memory |
| Doesn't | Read a byte from the guest's connection, or keep a credential | Open a file, start a program, or reach the control socket. On Windows, it can still [read some files of the system](../../engineering/architecture/workloads/vm-hardening.md#proxy) |
| Number | One for each instance | One for each instance |

**afakt doesn't have a process that only sends.** The hypervisor process doesn't change, and has [its own sandbox](../../engineering/architecture/workloads/vm-hardening.md#hypervisor-process). [Compromised proxy](compromised-proxy.md#two-processes) says what the split still gives.

## Trials of this design

**Trials on Linux, macOS, and Windows ran the supervisor, the proxy, and the guest in this design,** with real virtual machines. Their programs were throwaway ones on `main`'s drivers, with a stand-in for the server. A result of a trial doesn't mean that afakt does it already. Of the eight questions that each trial asked, all passed on Linux and macOS, and seven on Windows, where the sandbox needed changes. A second trial on Linux tried only the proxy's sandbox.

**The trials didn't try** the guest's name lookups through the proxy, the SSH agent, published ports, terminals, more than one container, a second session, or a quarantine.

## Data flows

![The afakt server is behind the server boundary, with a store for secrets and its database. Behind the host boundary are the worker, the supervisor with the workload's folder, the workload proxy, and the guest. A sandbox boundary is around the proxy, and the guest has a boundary too. Only the proxy exchanges data with the Internet and with the guest. For the 18 flows, see the table below.](./workload.d2)

| Flows | Connection | Protocol and encryption | Who shows what |
| --- | --- | --- | --- |
| 1, 2 | Worker-server | HTTP/2 over Transport Layer Security (TLS) 1.3 | Both ends show a certificate |
| 3, 4 | Control socket, opened by the worker | A Unix socket, unencrypted | The worker shows the control key |
| 5, 6 | Supervisor-server | HTTP/2 over TLS 1.3 | The server shows a certificate, and the supervisor a token |
| 7, 8 | None. Files in the workload's folder | Unencrypted | The rights of the folder |
| 9, 10 | Supervisor-proxy pipe. The supervisor makes it before it starts the proxy | A pair of Unix stream sockets, or a pipe on Windows. Unencrypted | Nothing. No other process has an end of it |
| 11, 12 | Proxy-server. Signatures and name lookups go here too | HTTP/2 over TLS 1.3 | The server shows a certificate, and the proxy a token for the service |
| 13, 14 | Guest-proxy | HTTP/2 over TLS 1.3, on a virtual socket | Both ends show a certificate of this boot. [Later](../0023-spiffe-identities/changes-and-plan.md#steps), only the host shows one |
| 15, 16 | From the proxy to a site | TCP, with whatever the program speaks. TLS at a destination with a credential | The site shows its certificate, and the proxy adds the credential |
| 17, 18 | Inside the server | [Its own design](../../engineering/architecture/secrets/stores.md) | |

**In the first version,** the connections to the server are Unix sockets on the same host. They have neither TLS, certificates, nor tokens. The picture leaves the hypervisor process out, because that one only passes blocks and bytes on. [Attack surface](attack-surface.md) has its entry points.

**The pipe on Linux and macOS is never a pair of datagram sockets.** In a trial on Linux, a hostile proxy could point such a pair at any path, also in the full sandbox.

## Sockets that the supervisor passes on

The proxy opens each connection to a site itself. It gets three kinds of socket from the supervisor:

| Socket | Who opens it | Why not the proxy |
| --- | --- | --- |
| Of the guest-proxy connection | The guest dials, and the supervisor accepts | It belongs to the hypervisor's driver |
| Of the proxy-server connection | The supervisor connects, and the proxy encrypts it | [It depends on the version](#the-socket-of-the-proxy-server-connection) |
| Of a call on the control socket, such as `exec` | The worker connects, and the supervisor accepts | The supervisor checks the control key first |

The supervisor reads nothing from the first two. After that, the bytes go straight to the proxy.

| System | How a socket gets there |
| --- | --- |
| Linux | The hypervisor connects to a Unix socket of the supervisor. The supervisor sends the accepted socket with [`SCM_RIGHTS`](https://man7.org/linux/man-pages/man7/unix.7.html) over the supervisor-proxy pipe |
| macOS | The supervisor gets an [object with the connection](https://developer.apple.com/documentation/virtualization/vzvirtiosocketconnection) from Apple's framework. It sends a copy of its file descriptor in the same way, and keeps the object until the instance ends |
| Windows | [`WSADuplicateSocket`](https://learn.microsoft.com/en-us/windows/win32/api/winsock2/nf-winsock2-wsaduplicatesocketw) makes a copy for the proxy's process, whose description goes through the supervisor-proxy pipe. A trial on Windows did that with a Hyper-V socket and the proxy's sandbox, and it works |

- **The supervisor accepts until the proxy reports a sign-in.** It passes each new connection on, at most ten a second and four at a time, as `main` does. After the sign-in it closes the port, as [one connection for each boot](../../engineering/security/controls/one-connection-per-boot.md) requires.
- **The code** for that belongs to the driver of each system. A shared package that picks between systems isn't necessary.
- **The proxy can point a passed TCP socket at another address** on Linux and Windows, as trials showed. On Linux, that gives the proxy nothing that it can't open by itself. On Windows, it gets the proxy to [the host's loopback](#the-sandbox-on-each-system).

### The socket of the proxy-server connection

**The supervisor opens it, for a reason that changes with the version:**

| Version | Why not the proxy |
| --- | --- |
| [First version](steps.md#the-first-version) | The server listens on a Unix socket, which is a file |
| Later, with TLS over TCP | That reason is gone. The proxy still can't look up the server's name in its sandbox |

- **On Linux, the name decides it.** In a trial, both ways worked with an address, and only this one worked with a name.
- **On macOS, there's a second reason.** The [profile](../../engineering/architecture/workloads/macos-vmm.md#proxy) refuses the Mac's own addresses, so the proxy can't dial a server on the same Mac. In a trial, a socket from the supervisor worked, also after a restart of the server.

## Information from the supervisor

Go code reads files and calls the system in places that are easy to miss. In the sandbox, that fails. For each of these cases, the supervisor sends the proxy what it needs through the supervisor-proxy pipe:

| The proxy needs | Then |
| --- | --- |
| The host's own addresses and networks, for the [deny list](../../engineering/architecture/workloads/network-egress.md#built-in-deny-list) | The supervisor sends them at the start, and again when they change. It looks once a second (proposed). Without a list, the proxy refuses every connection |
| The addresses of the host's name servers | In the same message. The proxy only needs them [without a resolver in the server](#name-lookups). The supervisor leaves out each address with a zone, such as `fe80::1%eth0` |
| The authorities that sign certificates of websites | Mozilla's list, [built into the program](https://pkg.go.dev/golang.org/x/crypto/x509roots/fallback). On Linux and macOS, the build also [has to set](#before-the-proxy-locks-itself-in) `x509usefallbackroots=1`. An authority that a person added to the host comes later |
| The keys for the guest-proxy connection and the workload's certificate authority, and later the tokens for the server | The supervisor makes the keys or gets the tokens, and sends them at the start |
| The values of the entries, and later the network rules and [the limits](denial-of-service.md#limits-of-a-workload) | The supervisor passes them on [as the server sends them](credentials.md#from-the-server-to-the-proxy) |

The proxy sends back a small fixed set of messages:

- reports that the sandbox is on, that the guest has signed in, or that a main container has ended
- the answer that the proxy has forgotten a value that the server took back
- contents for a log or a record
- the output of the main containers, because only the supervisor can write it to the workload's folder
- a request for a new proxy-server connection

**The supervisor never takes a path or a command from them.** It also closes any file descriptor that arrives from the proxy, because the proxy never has a reason to send one. It [limits how much the proxy can make it write](../../engineering/architecture/workloads/vm-hardening.md#supervisor) in a time.

**A name server with a zone in its address kills the proxy** in its sandbox on Linux, as a trial showed. For such an address, Go asks the kernel for the network interfaces.

### Before the proxy locks itself in

A trial on Linux showed that the proxy has to do three jobs before its sandbox is on:

1. Read the host's local time zone.
2. Ask once for the system's certificates.
3. Settle its number of processors.

**If it left one out, the filter killed it later.**

**The setting `x509usefallbackroots=1` is for Linux and macOS.** On macOS, Go otherwise asks a service of the system for the authorities, and the sandbox refuses that. On both systems, the build has to set it, because a `//go:debug` line in the source has no effect in afakt's build. Trials on Linux and macOS showed this.

## The sandbox on each system

As in [today's design](../../engineering/architecture/workloads/vm-hardening.md#proxy), a virtual machine doesn't start before the proxy is in its sandbox. This section shows the later design. The first version had no sandbox and [started the machine first](steps.md#order-of-the-start). The network is new. Until now, the sandbox refused every connection.

| | Linux | macOS | Windows |
| --- | --- | --- | --- |
| Made of | An allow list of system calls, and Landlock, with a rule set that doesn't grant any file | A profile that denies by default | A less privileged AppContainer and a job object |
| New for connecting | `socket` for TCP and UDP over IPv4 and IPv6, with the protocol 0, TCP, or UDP, and `connect` | Outgoing TCP and UDP | The capabilities `internetClient`, `privateNetworkClientServer`, and `registryRead` |
| Still refused | Files, programs, Unix sockets, `netlink`, `vsock`, raw sockets, sockets for pings, any listener, and `io_uring` | Files, programs, other processes, Unix sockets, Mach services, any listener, ping, and the Mac's loopback and own addresses, apart from the port of a name server on the Mac | The person's files, programs, and loopback for the proxy's own sockets |
| Memory | 256 MiB, by cgroup | 256 MiB, by `taskpolicy` | 256 MiB. The job object refuses more, and the supervisor ends the proxy |

**The sandbox doesn't sort addresses,** apart from the Mac's loopback and own addresses on macOS, where only the port of a name server on the Mac is open. That's the proxy's job, and a second check would only help after a compromise.

**Linux checks the protocol of a socket too.** With only the family and the type, a socket for pings got through in a trial. For the network, the filter has `connect` only. With `sendto` and `sendmsg` too, a hostile program in a trial got a UDP listener in the full sandbox. Without them, the filter killed it.

**On macOS, a rule for IP as a whole, `(remote ip)`, also allowed a ping** in a trial. The [profile](../../engineering/architecture/workloads/macos-vmm.md#proxy) names TCP and UDP, and refuses the Mac's loopback and its own addresses, which afakt refuses to a guest anyway. The one exception is the [port of a name server on the Mac](../../engineering/architecture/workloads/macos-vmm.md#proxy). In the trial, the profile refused every try of the hostile program at files, programs, other processes, Unix sockets, and Mach services.

**On Windows, sockets need a third capability.** With only `internetClient` and `privateNetworkClientServer`, Windows sockets didn't start in a trial. They did with `registryRead` added, and nobody found a narrower capability. With it, a compromised proxy could read [the person's part of the registry](../../engineering/architecture/workloads/windows-vmm.md#proxy).

**Windows [blocks loopback](https://learn.microsoft.com/en-us/windows/uwp/communication/interprocess-communication) for the proxy's own sockets.** In a trial, a hostile proxy pointed the socket that the supervisor had passed on at a service on the host's loopback, and got through. The design accepts it, because the proxy may connect anyway. afakt doesn't build more for the case that it falls. On Windows too, the supervisor still dials.

**The job object on Windows only refuses memory.** In a trial, the proxy then hung. The supervisor listens for the job's message on its limit, and ends the proxy. That worked in the trial.

**Chromium is the precedent for a sandboxed process that connects by itself.** Its network process has a [profile on macOS](https://chromium.googlesource.com/chromium/src/+/1d47763938701f884062d72f682dde61db0f79ac/sandbox/policy/mac/network.sb), a [filter on Linux](https://chromium.googlesource.com/chromium/src/+/1d47763938701f884062d72f682dde61db0f79ac/sandbox/policy/linux/bpf_network_policy_linux.cc), and [an AppContainer on Windows](https://chromium.googlesource.com/chromium/src/+/1d47763938701f884062d72f682dde61db0f79ac/sandbox/policy/win/sandbox_win.cc). Its rules allow more than these, such as some files. The [trials](#trials-of-this-design) ran stricter ones.

## Connections to the server

**Each process has one of its own,** also when the server is on the same host.

| Connection | Carries |
| --- | --- |
| Supervisor-server | Everything from afakt itself. That's each value with its renewal and its end, and also the network rules and the audit records |
| Proxy-server | The guest's model requests, signatures, and name lookups. Also the commands and published ports that the server opens |

**The second connection has an ordinary reason.** A guest can fill the proxy-server connection with its own requests. The order to take a credential back then still gets through on the other one.

**In the first version, both processes use the server's Unix socket** as the same user, and the supervisor shows the worker's claim. Later, each has a [token for one service](../0023-spiffe-identities/tokens-and-routes.md#audiences), and a worker has a certificate. Those tokens replace a certificate for each of the two connections, and the key for each boot of an older RFC-0009:

1. With its claim, the worker gets the supervisor a token for the workload API.
2. The supervisor requests the proxy's tokens, and passes them through the supervisor-proxy pipe. The proxy can't renew anything.
3. At each request, the server finds the instance in its own records. A name in the request doesn't count.

- **A token has the workload's ID and the number of its instance.** It replaces the workload's ID in a header, which the server believes today. The server gives values only for the supervisor's token.
- **It lasts for minutes,** and the supervisor renews it. After a long sleep, it goes through the worker again. It does that too after the server was away for longer than the token still had. In a trial on macOS, both connections stayed down after such an outage, because a renewal needs a valid proof. The trial didn't have the way through the worker.
- **A new token doesn't need a new connection,** because the server checks it at each request.
- **With each new token, the supervisor opens its long request for orders again.** Otherwise, an old proof stays in use. In a trial on macOS, which used certificates, an order came through 63 seconds after the certificate had ended. An answer of a model that has begun runs to its end. The server closes both when the instance ends.
- **The server refuses an ended instance** at once, whatever its token says.
- **Each token has the rights of one workload only.** A guest that turns the proxy against the server must not affect another workload.
- **When a connection breaks,** the supervisor dials again, after 100 milliseconds at first and then up to every 2 seconds. Each try ends after 2 seconds (proposed). Otherwise, the wait and the try together would exceed the 5 seconds that the [trials of the steps](steps.md#trials) test. The supervisor passes the proxy's new socket on.
- **A connection counts as up only after its first answer.** With TLS 1.3, the client finishes before the server has judged anything.
- **Both processes send HTTP/2 pings,** because a stalled connection doesn't report an error. A ping goes out after 5 seconds of silence, and its answer has 5 seconds (proposed). In a trial on Linux, times of 1 and 2 seconds noticed a break within 3.2 seconds, but once also closed a good connection while the host was busy. **Only the two connections to the server get this.** On the guest-proxy connection, [silence still ends nothing](../../engineering/architecture/workloads/supervision.md#unresponsive-guest).

**Workloads always have a server.** Each one starts through a server and a worker, also when both are on the same host.

## Name lookups

1. A program sends its query to the guest agent. From there, the whole DNS message goes to the proxy.
2. For names under `afakt.internal`, the proxy has a table. It checks any other name against the rules, before somebody else hears of it.
3. Over the proxy-server connection, the query gets to the server's resolver.
4. **Every address in the answer gets a check** in the proxy. One refused address refuses the name.
5. The guest gets a [virtual IP address](../../engineering/architecture/workloads/network-egress.md#name-lookups). The proxy keeps the real ones, and connects only to those.

| Situation | What happens |
| --- | --- |
| The server is away | The proxy goes on using answers that it has, for up to 5 minutes after they expire. A new name waits for the connection for up to 4 seconds, and then gets `SERVFAIL`. The usual C library gives up on a server [after 5 seconds](https://man7.org/linux/man-pages/man5/resolv.conf.5.html), so this answer comes first |
| The server doesn't have a resolver yet | The proxy sends the query to the host's name servers itself, and checks the answer with the same code |

- **An old answer also serves a connection with a credential.** The proxy checks the site's certificate for the entry's host name before it sends the credential, so an old address can't get it. The check against private addresses stays for each connection.
- **A workload never falls back to the host's name servers,** once the server has a resolver. Otherwise, one name could have two answers, depending on the time.
- **Names from the host's `hosts` file and from `.local` don't work.** They almost always lead to private addresses, which afakt refuses anyway.

## Records and logs

The proxy knows what happened, and the supervisor has the disk and the supervisor-server connection. An [audit record](../../engineering/architecture/audit/writing.md) of a connection takes this way:

1. The proxy sends the record's content through the supervisor-proxy pipe.
2. The supervisor doesn't look at the content. It adds the number, and the fingerprint of the record before. Then it writes the line, and waits until that's on the disk.
3. It answers. Only now does the proxy connect.
4. Once a second, the supervisor sends the new lines to the server. It deletes them after the server's answer.

Logs and the loop's state need only step 1 and a plain write.

## End of a process

| What ends | What happens to the rest |
| --- | --- |
| **Proxy** | Its connections end with it, and its copy of each value. A guest [signs in once for each boot](../../engineering/security/controls/one-connection-per-boot.md) and can't come back. Until the step for [a second session](steps.md#the-steps), the supervisor destroys the virtual machine and reports the instance as `Lost`. After it, the [30 seconds](#a-broken-guest-proxy-connection) apply. During a quarantine, it leaves the machine paused. In a trial on macOS, the guest powered itself off about 50 milliseconds after its connection ended, before the supervisor did anything. So the step for a second session needs a change in the guest too |
| **Supervisor** | The virtual machine ends [with it](../../engineering/architecture/workloads/supervision.md#dead-processes). The supervisor-proxy pipe closes, and the proxy exits. Linux also sends it a signal, and on Windows the job object ends it. On macOS, a proxy that hangs can run on, until the worker kills it. So the worker has to know its process ID |
| **Hypervisor process** | The proxy [doesn't exit](#the-end-of-the-virtual-machine) when the guest's connection ends. The supervisor gives it 1 second to send the last log lines and records. Then it kills the proxy and writes the end |
| **Server** | The containers run on, and so do connections to sites. Model requests, signatures, and new names fail. Requests with a credential [go on for up to 5 minutes](credentials.md#while-the-server-is-away). The supervisor dials both connections until they're back |
| **Worker** | Nothing. The supervisor runs on, and [the next worker takes over](../../engineering/architecture/workloads/supervision.md#adoption). Linux and Windows need [a step at the start](../../engineering/architecture/workloads/supervision.md#start) for that |

**On Linux, a supervisor only runs on after its worker with a systemd unit of its own,** outside the worker's unit. In a trial, that was a scope. In a control run without it, the supervisor and the proxy both ended with the worker. On Windows, the worker starts the supervisor outside its own job object.

**Nobody notices a proxy that hangs until it doesn't answer an order.** That's a known gap, which a trial on macOS showed.

### The end of the virtual machine

**The proxy doesn't exit when the guest's connection ends.** It sees that a moment before the supervisor sees the end of the machine. If it exited then, the end would count as the proxy's own, and afakt would lose the last records. It exits when its pipe closes, or when the supervisor kills it. A trial on Linux showed this. In the first version, the supervisor still ends the instance after a broken connection.

**On Windows, the end of a virtual machine first looks like the end of the proxy.** The supervisor then waits up to 1 second for the machine's own end before it records the proxy as the cause. A trial on Windows showed this.

### A broken guest-proxy connection

**An approved requirement gives the workload [30 seconds](../../../../../requirements/supervisor/connection-comes-back.yaml)** if the connection breaks while the virtual machine still runs, without the time that the host sleeps. Neither `main` nor the first version fulfills it, because a guest signs in once for each boot. The step for a second session does:

1. The supervisor keeps the virtual machine running, and accepts connections again.
2. If the proxy ended, a new one starts. Its values come from the server again, because the supervisor didn't keep them.
3. The guest's next connection goes to the proxy. On it, the guest shows that it's still the same boot.
4. If no connection comes in time, it destroys the machine and reports the instance as `Lost`.

A connection to a site ends with the old proxy. Programs have to open it again.

### Suspended instances

**A suspended instance has no processes.** For its [saved memory](../../engineering/architecture/workloads/kept-files.md#saved-memory), the supervisor writes the keys of the boot into the encrypted file, as in today's design. [Later](../0023-spiffe-identities/changes-and-plan.md#steps), that's only the key of the workload's certificate authority, and none for the guest's connection. Neither a value nor a token ever goes into the file. After the resume, the new supervisor requests each value again.

## Isolating a workload

**The end of the proxy ends all traffic.** Each connection of the workload ends in that process, so no other part has to close one.

| Step | Who | How |
| --- | --- | --- |
| Destroy | Supervisor | Kills the hypervisor process and the proxy, and then answers. It asks neither one |
| Quarantine | Supervisor | Writes the flag and pauses the machine. Then it kills the proxy, which ends the traffic and the session in one step. It saves memory and disks, and at last destroys the machine |
| | Server | Refuses the instance's own tokens, and revokes the launch and the tokens that it requested for the instance |
| Block the network | Proxy, on an order through the supervisor | Resets each connection, and refuses new ones and name lookups. Commands go on. Without an answer in 1 second, the supervisor kills it |
| End of the time limit | Supervisor | As a destroy. The proxy has no say |

- **These orders still come through the control socket,** from the worker, because they have to work while the proxy hangs. That socket also works for the worker while the server is away. A person's order needs the server.
- **Lifting a quarantine isn't possible with this.** It already isn't, because the guest can't sign in a second time. Both come back together with a [second session](../../engineering/architecture/workloads/containment.md#lift-a-quarantine).

## Needs of the guest's HTTP API

That API has a design of its own: the guest opens one connection and then serves HTTP on it, with the proxy as the client. For this RFC, it has to allow the following:

1. One host process accepts the connection and gives it to another, before either reads a byte.
2. Only the host shows a certificate, once the guest [checks a workload's certificate](../0023-spiffe-identities/changes-and-plan.md#steps). Until then, both ends show one of this boot.
3. A connection of a program arrives as an event, with an ID, the protocol, the name or the address, and the port. The proxy then opens the streams for that ID, or answers with a refusal.
4. The program's bytes stay in the guest until the proxy has opened them. A proxy that waits then slows the guest down, and the host doesn't have to store anything.
5. For a name lookup, the whole DNS message goes in each direction.
6. A request to the SSH agent goes through as one message of at most 16 KiB, and its answer too.
7. During a block of the network, the proxy can refuse such events with one message.
8. Each event, head, and answer has a limit on its size, and so does the number of events that wait. The [attack surface](attack-surface.md) has the numbers.

**The sides of HTTP/2 swap with this API.** The host's [limits on frames](../../engineering/security/controls/guest-message-limits.md) guard a server against a hostile client today. Then a client needs [another counter](denial-of-service.md#the-frame-counter) against a hostile server.
