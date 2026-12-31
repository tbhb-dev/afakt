---
type: Architecture
title: Process identity
description: How afakt finds out which program in a workload opened a connection. Covers the capture in the guest's kernel, the process information that the guest reports, what it's good for, and the gaps.
x-afakt-id: 01mag7aztqe7estr81dtm9sk6j
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T06:34:53Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: medium
      at: "2026-12-23T06:34:53Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 22}
x-afakt-relations:
  describes:
    - ../../../../../../systems/workload.yaml
    - ../../../../../../requirements/workload/refused-destination.yaml
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Process identity

An agent's workload runs dozens of programs, from the agent itself to a shell or a compiler. When one of them connects to an unknown site, the workload's ID alone doesn't say much. Process identity adds the program's path and the hash of its file. It also says which programs started this one.

It has two uses. People see in a log which program did something. And a rule can say that only one known program may use a site.

**The information comes from inside the guest, and the guest can lie.** For that reason, it never gives a right to anyone. [What it's good for](#use-of-the-information) has the details.

[Workload model](model.md) defines the terms. This whole page is a proposal. It comes after networking and after s6, and it needs the [network rules in the proxy](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps), which come in a later step.

![A program calls connect. In the guest's kernel, Landlock checks the port first. Then a hook stores the program's identity and changes the address, so that the connection goes to afakt-guest-agent. The guest agent finds the program and computes its hash. It sends the request with this information to afakt-workload-proxy, which checks the rules, and has afakt-workload store the audit record. The guest agent learns whether it's connected or refused. The guest agent stores a refusal in the kernel.](./process-identity.d2)

## Capture in the kernel

The capture with `nftables` in [Network egress](network-egress.md) delivers a connection, but it doesn't say which program is behind it. Process identity replaces it with the [Berkeley Packet Filter (BPF)](https://docs.kernel.org/bpf/). These are small programs in the kernel that run at fixed points, called hooks, and because they run while a program makes its call, they see which program that was. They read the kernel's own copy of the address, so the program can't change it afterwards.

A filter for system calls (seccomp) could hold a call until the guest agent has decided. Each connection would then wait for the guest agent, though, and containers from Docker would need the filter too.

| Hook | Runs when | Does |
| --- | --- | --- |
| `cgroup/connect4`, `cgroup/connect6` | A program connects over TCP | Stores the program and the destination, and changes the destination to the guest agent |
| `cgroup/sendmsg4`, `cgroup/sendmsg6` | A program sends a packet over the User Datagram Protocol (UDP) | The same for UDP |
| `cgroup/recvmsg4`, `cgroup/recvmsg6` | A program receives a UDP packet | Changes the sender back to the original address |
| `cgroup/sock_create` | A program opens a socket | Refuses raw sockets |
| `sockops` | The connection has its local port | Links the port to the stored entry |
| `cgroup_skb/egress` | The first packet of a name lookup leaves | Links the local port of the lookup to the program |

- **They're attached to the topmost cgroup,** so they cover every program in every container. That includes Docker's containers, and programs that don't use the C library.
- **The guest agent has a cgroup of its own,** which the hooks leave out. Its connections would otherwise come back to itself.
- **The step `bpf` of the boot loads them,** with the command `afakt-guest-agent bpf-pin`. It pins them and their tables under `/sys/fs/bpf/afakt`, and containers start after that. The guest agent only opens the pins, and never loads a hook. See [VM init](vm-init.md).
- **They stay when the guest agent crashes.** New connections then fail with `ECONNREFUSED`, because nobody listens. In a test without the pins, 4 to 5 connections got around the capture during each restart.

### From the hook to the guest agent

1. The hook writes an entry with the origin of the connection into a table in the kernel. That's the original destination, the process ID, the cgroup, and the device and `inode` of the program's file. The key is the cookie of the socket, a number that the kernel uses only once during a boot.
2. Next, it changes the destination to one of 250 addresses, `127.0.1.1` to `127.0.1.250`, on port 14443. It calculates the address from the cookie. The guest agent listens on each of them.
3. The guest agent accepts the connection. It can't see the cookie. For that reason, the `sockops` hook has stored the entry under a second key, which both ends of a connection know. It combines the network namespace and the protocol with the guest agent's address and the program's port.

**The 250 addresses are there because of the port range.** The guest has 1,024 local ports for outgoing connections. Each pair of local port and destination works once, so with one address, the whole guest could have only 1,024 connections. A test with one address stopped there. A launch that started right afterwards got 6 connections at most, because closed connections keep their port for a while. With 250, all 2,000 connections of a test opened, and each had the right program. The calculated limit is about 256,000.

**For IPv6, there's a block of addresses** on the loopback interface, used in the same way. `::1` alone would have the same limit. Nobody has tested this part yet.

**Containers with a network of their own** have their own `127.0.1.1`, where nobody listens. The guest agent has to enter each of these networks. In tests, that took 0.1 to 3.9 milliseconds for each container. There, it has to:

- listen on the 250 addresses,
- open a DNS stub,
- set the [kernel settings for the network](container-hardening.md#kernel-settings), because a new network starts with Linux's defaults, such as the range of local ports from 32768 to 60999.

Until that's done, connections from the container fail with `ECONNREFUSED`.

### Order with Landlock

Landlock checks a connection before the hook changes it. It sees the port that the program asked for:

- A port outside the program's list fails with `EACCES`. The hook never runs, and the host doesn't hear about it.
- An allowed connection goes on to port 14443, without a rule for that port.
- A program that connects to port 14443 itself gets `EACCES`.

[Container hardening](container-hardening.md) has the list of allowed ports, how to change it, and the ports of the guest agent.

## Process information

| Field | Where it comes from |
| --- | --- |
| `path` | `/proc/PID/exe` |
| `sha256` | The guest agent reads the program's file. It keeps the hash until the file's `inode` or time changes |
| `ancestors` | The programs that started this one, such as `claude`, `bash`, `gh` |
| `container` | The cgroup |
| `verified` | True if the next check passed |

**A process ID isn't enough.** Between the hook and the guest agent's look at `/proc`, the process could end, or start another program. To notice that, afakt compares the device and the `inode` of `/proc/PID/exe` with those in the entry, and sets `verified` to false if they differ. In that case, the other fields are empty. An `inode` alone wouldn't do, because it's only unique within its file system.

**The guest agent is to send this as JSON** with each report of a connection over TCP or UDP, and with each name lookup. The guest's [HTTP API](vm-control-api.md#connections-of-programs) has no field for it yet. The limit is 4 KiB. If necessary, the guest agent leaves out the oldest ancestors. The proxy checks the size, and then the content against a schema that refuses unknown fields. After that, it uses the report in the rules, and only to take access away. A claimed program, user, or container never grants an entry of `credentials`.

### Name lookups

A lookup has a program too, so that a rule can refuse a name to it. A UDP socket gets its local port late, after `connect` and `sendmsg`. The hook at `cgroup_skb/egress` sees the first packet with the port, and stores the program for it. The entry stays after the first question, because the C library sends one for IPv4 and one for IPv6 from the same socket.

## An example

The program `/usr/local/bin/gh` opens `api.github.com`, port 443. A rule says that only this build of `gh` may do that.

1. **Lookup.** `gh` asks for the name. After checking it for this program, the proxy returns a [virtual IP address](network-egress.md#name-lookups), and a list of the programs that may use the name. The guest agent updates the tables of the hooks first, and answers `gh` after that.
2. **Connection.** Landlock allows port 443. Then the hook looks into a table of refusals. It has no refusal for `gh`, so it stores the entry and changes the destination.
3. **Process information.** With the entry, the guest agent compares the file and gets the hash. It also finds the container and the ancestors, such as `claude` and `bash`.
4. **Report.** A connection to `api.github.com:443` goes to the proxy, with the information on the program.
5. **Decision.** First, a rule has to permit the site for any program. Then comes the rule about `gh`, where the hash counts and not the path. The proxy sends the content of the audit record to the supervisor, and connects only once that has stored it.
6. **Result.** The proxy connects to the address that it checked in step 1. `gh` gets its connection. As with any site, afakt doesn't see into the encrypted session.

If `curl` tries the same, the proxy answers `403`. The guest agent resets the connection. It also adds a refusal to the table, for this program with this address and port. The next try fails at once, with `EPERM`. The first refusal is a reset and not an error from `connect`, because a hook can't wait for an answer from the host. The list from step 1 avoids that in most cases, because the hook then knows the answer before the first connection. It remains for a connection without a lookup, such as one to a plain address, or to a name that another program has looked up.

**From the list to a file.** The list has paths and hashes. The guest agent opens the path as the asking program sees it, through `/proc/PID/root/PATH`, because each container has its own files. If the hash fits, it stores the device and the `inode` of the file in the hook's table.

**`gh` runs without a credential in this example,** because the workload's spec lacks an entry for that host. [Network credentials](network-credentials.md#other-services) says how an entry adds a secret to a request, whatever the program's name is.

## Use of the information

The guest's kernel and the guest agent collect it. Whoever has root in the guest can change both. They can claim that any program is `gh`.

| Use | Allowed |
| --- | --- |
| Show it to people in logs and in the dashboard | Yes, with a note that it comes from the guest |
| Refuse something that a rule would allow | Yes |
| Allow something that no other rule allows | Never. afakt refuses such a rule when it loads |
| Pick a secret | Never |
| Find out which launch made a request | Never. The server's own records say that. See [Workload identity](identity.md) |
| Count usage or cost | Never |

A lie can only switch off a rule that refuses something. The attacker then has what every program in the workload has. [Network policies](network-policies.md) has the rules for this, with examples.

**`verified` means that the guest checked it.** A guest under an attacker's control can set it too. [Claims of a workload](../audit/claims.md) says what the host can check by itself (proposed).

**For the server, the programs in a workload are still one party.** Process identity helps against a program that does something unexpected, but not against an attacker with root.

## Gaps

| Gap | Effect |
| --- | --- |
| UDP other than name lookups | A test didn't find the program in every case |
| Packets that Docker forwards between networks | The hook runs in the container's network, and the target there needs a listener |
| IPv6 | Nobody has tested it |
| `io_uring`, another way to make system calls | Nobody has tested it. The system call filter refuses it in containers, except in `Privileged` ones, which have no filter |
| A container with Docker's socket and the host's network | It can connect to the guest agent's port directly. Nobody has checked which program the information names then |
| Scripts | The program is the interpreter, such as `python3`. The script's name isn't in the information |

`AF_PACKET` sockets could get around the hooks, but the guest's kernel doesn't have them.

**What worked in tests:** with Landlock turned on, the hooks found the right program for each TCP connection. The tests ran on three hypervisors, but not on the one that afakt uses on Linux now.

**Until these gaps close, the capture with `nftables` stays the default** (proposed). The hooks replace it when they cover everything that it covers. One connection can't use both.

## When something fails

| Failure | Result |
| --- | --- |
| The hooks don't load at the boot | The guest powers off. See [VM init](vm-init.md) |
| The guest agent is down | New connections fail with `ECONNREFUSED`. In the first version, the workload [ends after a crash of the guest agent](vm-init.md#guest-agent-crashes) |
| The guest agent finds the hooks missing | It refuses all connections, and doesn't load the hooks itself |
| No entry for a connection | The request goes out without a process. Rules that need one refuse it |
| The process ended before the check | `verified` is false |
| The header is too long or malformed | The proxy refuses the request with `400` |

## Tests that have to pass

- 2,000 connections at a time, each with the right program.
- A program that starts another one right after `connect`. The information must not name the second one as verified.
- A killed guest agent, while programs keep connecting. Each connection has to fail.
- The same port in two container networks at once.
- A refusal for port 5432 of an address, and a connection to its port 443. The second one works.
- A copy of `gh` at another path, and another program at the path of `gh`.
- The same tests on each hypervisor, and with Landlock turned on.

## In the first iteration

- **It doesn't exist yet.** The network does, with its capture through `nftables`. All connections belong to the workload, without a program.
- **s6 and `afakt-guest-agent` come next,** and process identity after them. It needs the `bpf` step of s6.

## Open questions

- **How does the list of programs for a name get to the guest agent?** Recommendation: in a header of the answer to the lookup, which has the paths and the hashes of the programs. The limit is 4 KiB. The proxy leaves out a longer list, and then the first refusal is a reset. The list only makes errors clearer, because the proxy decides each connection anyway.
- **How does the guest agent learn about a new container network in time?** Recommendation: it prepares the listener when containerd or Docker reports the container, before the first program starts. For Docker, test whether its events come before that.
- **Which addresses does the capture use for IPv6?** Recommendation: 250 addresses from a private `/64` on the loopback interface. Test it with the number of connections from the IPv4 test.
- **Can the hooks find the program for all UDP traffic?** Recommendation: repeat the test with HTTP/3 and with programs that never call `connect`. Until that works, UDP stays with `nftables`.
- **Is a hash for each program fast enough?** A large binary takes time to read at its first connection. Recommendation: measure it with the harnesses, and compute the hash in the background if no rule needs it.
