---
type: Architecture
title: Network egress
description: How traffic leaves a workload that has no network card. Covers capture in the guest, name lookups, connections on the guest-proxy connection, the addresses that afakt always refuses, the connection to the server, limits, and failures.
x-afakt-id: 01mag7azt9fy4rzcsqp14s4mdf
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-25T02:31:22Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      at: "2026-12-25T02:31:22Z"
tags: [afakt, workloads, architecture]
sidebar: {order: 18}
x-afakt-paths:
  - internal/adapter/outbound/egress/
  - internal/app/supervisor/
  - internal/bootstrap/workload/workload.go
  - internal/domain/network/
  - internal/guest/capture/
  - internal/guest/dns/
x-afakt-relations:
  describes:
    - ../../../../../../systems/supervisor.yaml
    - ../../../../../../requirements/supervisor/allowed-destination.yaml
    - ../../../../../../requirements/supervisor/refused-connection.yaml
    - ../../../../../../constraints/docker-local-dns.yaml
    - ../../../../../../constraints/landlock-single-ports.yaml
    - ../../../../../../constraints/linux-redirect-incoming-only.yaml
    - ../../security/controls/public-addresses-only.md
    - ../../security/threats/data-sent-out-by-a-guest.md
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Network egress

A workload's virtual machine has no network card, and it never gets one. Its programs can still open connections as usual. Software in the guest catches each connection and reports it to the host. The [workload proxy](supervision.md) on the host checks the rules, and then connects or refuses.

**This puts the decision outside the virtual machine.** With a network card, afakt would have to filter packets, and every gap in the filter would be a way out. Without one, a guest has one way out. A program of afakt is at the end of it, and even root in the guest can only ask.

[Workload model](model.md) defines the terms. The rules for a connection are in [Network policies](network-policies.md), and connections into a workload are in [Network ingress](network-ingress.md). This page describes the approved design, and [In the first iteration](#in-the-first-iteration) says what `main` does today.

[RFC-0019](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps) builds the design in steps. Its first version brings the proxy. Later ones bring its sandbox, name lookups through it, the resolver in the server, limits that people can set, and network rules. That first version is for Linux and macOS. A later step gives Windows the split, the sandbox, and the same tests, as on the other systems.

![In the guest, a program sends its name lookups to the DNS stub, and its connections go through the capture rules in the kernel. Both reach afakt-guest-agent. Over the guest-proxy connection, afakt-workload-proxy on the host sends it requests, and gets answers and events back. The proxy checks each connection, and connects to sites itself. It sends model requests and name lookups to the afakt server over a connection of its own. afakt-workload gives the proxy its sockets, values, and rules, and has a separate connection to the server.](./network-egress.d2)

## Path of a connection

This is what happens when a program in a container opens `https://example.com`:

| Step | What happens | Where |
| --- | --- | --- |
| 1 | The program looks up `example.com`. Its resolver is the DNS stub | Guest agent |
| 2 | The host checks the name and resolves it. It keeps the real addresses. The guest gets a **virtual IP address**, which stands for this name and nothing else | Proxy |
| 3 | The program connects to the virtual IP address on port 443 | Guest kernel |
| 4 | The capture rules hand the connection to the guest agent, with its original destination | Guest kernel |
| 5 | The guest agent turns the address back into the name and reports the connection as an event, with an ID, the protocol, the name, and the port | Guest agent |
| 6 | The proxy reads the name, the port, and the protocol from the event | Proxy |
| 7 | It checks the rules and connects to one of the addresses that it has checked. Then it opens the streams for the ID. Otherwise, it answers with a refusal | Proxy |
| 8 | Bytes flow both ways. The proxy copies them without a look inside | Proxy |

- **Programs don't need settings.** They use ordinary sockets and the resolver of their C library. afakt doesn't inject a library or set proxy variables.
- **afakt doesn't open encrypted traffic.** A session with Transport Layer Security (TLS) runs from the program to the site. The host sees the name, the port, and the number of bytes. [Network credentials](network-credentials.md) has the exceptions.
- **Traffic to the internet doesn't pass through the server.** The proxy connects from its own host. Otherwise, each package download would cross the server, which would limit the speed for everyone.
- **Each workload has its own supervisor and proxy.** If they crash, only this workload loses its connections. Both keep running when the worker restarts.

## Capture in the guest

The guest has a loopback interface and a second one with the name `afakt0`, of the kernel's `dummy` type. No hardware is behind it. Default routes for IPv4 and IPv6 point to `afakt0`. Without a route, `connect()` would fail at once, before anyone could catch it.

**Rules in `nftables` send all traffic for `afakt0` to the guest agent,** both for TCP and for the User Datagram Protocol (UDP). They use [TPROXY](https://docs.kernel.org/networking/tproxy.html), which delivers a packet to a local socket and doesn't change its destination. The guest agent has one TCP and one UDP socket for that, both on port 15001 and with the option `IP_TRANSPARENT`. From the socket, it reads the original destination.

**TPROXY only works in the `prerouting` hook,** and packets that programs in the guest send don't pass that hook. For that reason, a rule in the `output` hook marks them first. A routing rule sends marked packets to a table whose only route is `local`, on `lo`. They then arrive on `lo` like packets from outside, and pass `prerouting`. The mark leaves out the guest agent's own connections. Packets from a Docker network pass `prerouting` anyway.

**They aren't a security boundary.** If root in the guest deletes them, that guest is without a network, because they're only the wiring to the one way out.

Setting this up is a job of the boot. The `early` step of s6 creates the interface, the routes, and the rules before any container starts (proposed), so that they don't depend on the guest agent. It also sets the [kernel settings for the network](container-hardening.md#kernel-settings). [VM init](vm-init.md) describes the boot.

| Traffic | What happens to it |
| --- | --- |
| TCP and UDP to another machine | Captured |
| Between programs in the workload, on `localhost` | Stays in the guest |
| Between containers on a Docker network | Stays in the guest |
| `ping`, raw sockets, and protocols other than TCP and UDP | Fail. See [IP streams](#ip-streams) |
| `MPTCP` and `AF_PACKET` sockets | Fail. The [guest's kernel](https://github.com/tbhb-dev/afakt/blob/0015d668a4081a6858dc1e673bd536e07dc4093a/images/kernel/common.config) doesn't include them, because they could get around the capture or the port rules |

### Port rules come first

A launch or a command may only use the ports on a list. Landlock checks that. It's a security module in the guest's kernel, and it sees the port before the capture sees the connection. Any other port fails with `EACCES`, without a request to the host. [Container hardening](container-hardening.md) has the list. It also has the ports of the guest agent, which programs may never use. A new listener in the guest agent needs a port that's on neither, and outside the range of the next section.

A port on the list isn't a permission to connect. The host still checks each connection.

### Number of connections

The guest has only 1,024 local ports for outgoing connections, 60000 to 61023, because Landlock needs a rule for each of them. The price is a limit of **1,024 open connections to the same name and port**. This follows from how TCP works, and nobody has measured it here. A workload reaches its [limit of 64 open connections](#limits) long before that. Each process also has a limit of its own: 1,024 open files, sockets included.

A wider range would make each start of a task slower: with Linux's usual range of 28,000 ports, a start took about 55 milliseconds longer in a test.

## Name lookups

**The DNS stub** is part of the guest agent. It listens on port 53, with UDP as well as TCP. Its addresses are `127.0.0.53` and `afakt0`'s own. `resolv.conf` names the second one, because Docker [removes a loopback address](https://github.com/moby/moby/blob/95b2ac732bf79019685a8bf3461d5d2095f2f281/daemon/libnetwork/internal/resolvconf/resolvconf.go) there on its default bridge network, and uses public resolvers if no other address is left. If a program asks another resolver, such as `8.8.8.8`, the capture rules send that query to the stub as well.

**The query goes over the guest-proxy connection** as the whole DNS message, and the whole answer goes back the same way.

1. The proxy parses the message.
2. It checks the name, before anyone else hears about it. A refused name never leaves the host. A program can't use such a query to send data to a resolver outside.
3. An answer comes from the cache for this workload, or else from the host's name servers, which the proxy asks itself. With a [resolver in the server](#a-resolver-in-the-server), it asks that one instead.
4. The proxy checks **all** addresses in the answer against the [built-in deny list](#built-in-deny-list). If one of them is on it, the name fails.
5. It picks a virtual IP address for the name, and stores which real addresses belong to it.
6. It writes the answer for the guest, with the virtual IP address only.

| Question | Answer |
| --- | --- |
| Where do virtual IP addresses come from? | From blocks that nobody routes: `100.127.0.0/16`, and a `/64` of private IPv6 addresses (proposed). Each name gets its own, until the virtual machine stops. The proxy picks them, and never the server. In the next instance, names get new ones (proposed) |
| Can a guest use them up? | A workload can look up 16,384 different names in each boot (proposed). After that, new names get `SERVFAIL`, and known ones go on working. Without a limit, a hostile guest could fill the proxy's memory |
| What does a refused name return? | `NXDOMAIN`, as if the name didn't exist |
| What if a program connects to a virtual IP address without a name? | It fails, because the block is on the built-in deny list |
| What if a program uses a real address? | The guest agent sends that address in place of a name. The rules then decide by address |

**The virtual IP address keeps the name.** Sites can share a real address, and then a connection to that address doesn't show which of them it's for.

**A connection never resolves the name again.** The proxy connects to an address from step 4. A name that points to a public address during the check and to a private one afterwards gains nothing.

- **A guest can skip the lookup** and report a connection to any name. The proxy then resolves and checks the name in the same way.
- **`HTTPS` and `SVCB` records** contain addresses too, in `ipv4hint` and `ipv6hint`, and browsers use them to find HTTP/3. The proxy replaces those with the virtual IP address. It removes keys for Encrypted Client Hello (ECH), which would hide the name of the site.
- **`CNAME` records** lead from one name to another. Both the first and the last name have to pass the rules.
- **For programs that speak DNS over HTTPS themselves,** the guest agent answers at `https://dns.afakt.internal/dns-query`. The supervisor signs a certificate for this one name and puts it into the boot files (proposed).
- **The guest agent and the proxy** use version 2 of the Go library [`miekg/dns`](https://codeberg.org/miekg/dns). DNS over HTTPS is a small handler of afakt's own on top of Go's standard library.

### Saved answers

A saved answer is valid for the time that comes with it, its time to live. Once a workload has [rules](network-policies.md), the proxy also saves which names passed them. It uses that again only if nothing has changed in this list:

- the workload or the launch,
- the process, if a rule needs it,
- the name and the record type,
- the revision of the rules and of their data.

The start or the end of a launch makes it invalid.

An answer for an allowed name can outlast its time to live. If the server is away, or the host's name servers don't answer before there's a resolver in the server, the proxy uses it for up to 5 minutes after it expires. Then the name gets `SERVFAIL`.

With a [resolver in the server](#a-resolver-in-the-server), a new name waits for up to 4 seconds while the server is away, and then gets `SERVFAIL`. The usual C library gives up on a name server [after 5 seconds](https://man7.org/linux/man-pages/man5/resolv.conf.5.html), so this answer comes first.

**An old answer also works for a connection with a credential.** The proxy checks the site's certificate for the entry's host name before it sends the credential, so an old address can't get it. The check against private addresses stays for each connection.

### A resolver in the server

Later, the server gets a resolver of its own. Only the source of step 3 changes. For the guest, everything stays the same.

- **It knows all names under `afakt.internal`** and answers for them itself.
- **For all other names,** it checks DNSSEC signatures and has one cache for all workloads.
- **It only answers on the [proxy-server connection](#proxy-server-connection),** and never on a public port.
- **A workload then never falls back to the host's name servers.** Otherwise, one name could have two answers, depending on the time.

### Limits of names

**Names don't keep data in.** With open rules, a program can send data to any public address. It can also use a public resolver over HTTPS, or over TLS on port 853. Removing the ECH keys only affects programs that ask afakt's stub. A hostile one gets them elsewhere.

Refusing names protects private networks and the host. To keep data in a workload, it needs a list of allowed names and an inspection of its traffic, which [Network policies](network-policies.md) covers.

## Connections on the guest-proxy connection

All traffic shares the guest-proxy connection. The guest agent dials it, over the [socket between the virtual machine and its host](https://man7.org/linux/man-pages/man7/vsock.7.html), and TLS 1.3 protects it. On it, the guest agent is then the HTTP/2 server, and the proxy is the client. [Workload identity](identity.md#from-the-guest-to-the-host) has the certificates of this connection. [VM control API](vm-control-api.md) has its limits, and still describes the protocol of `main`'s released programs, with the guest as the client.

**A connection of a program arrives at the proxy as an event,** with an ID, the protocol, the name or the address, and the port. The proxy then opens the streams for that ID, or answers with a refusal. Until the streams are open, the program's bytes stay in the guest. A proxy that waits then slows the guest down, and the host doesn't have to store anything.

| Traffic | What goes over the guest-proxy connection |
| --- | --- |
| TCP | An event, and then the streams that the proxy opens |
| UDP, including HTTP/3 | The same |
| A name lookup | The whole DNS message in each direction |
| IP packets, later | Streams with whole packets (proposed) |

There's no second path to the server's services beside these, so the rules and limits on this page apply to them too.

### UDP streams

A program's UDP arrives in the same way, as an event with the protocol.

- **One ID for each pair of source socket and destination.** The destination is a name or an address.
- **The streams come after the decision.** The proxy checks the deny list and the rules first. Then it opens the streams, or refuses.
- **Each direction is a series of capsules** (proposed), as in [RFC 9297, section 3.2](https://www.rfc-editor.org/rfc/rfc9297#section-3.2). A capsule has a type, a length, and a value. The first two are [variable-length integers](https://www.rfc-editor.org/rfc/rfc9000#section-16).
- **Each packet is one capsule** of type `0x00`. Its value is the context ID `0`, followed by the packet's contents.
- **The receiver skips unknown types,** and drops a packet with another context ID.

HTTP/2 has a standard for UDP, [RFC 9298](https://www.rfc-editor.org/rfc/rfc9298), in which the client asks for each stream. Here, the host is the client, and the program that sends is in the guest. For that reason, afakt takes only the standard's packet format. It doesn't conform to RFC 9298, and other proxies can't use it.

The packets have worked with the standard's `CONNECT`, for HTTP/3, echo, and name lookups. Nobody has measured them with the guest's new HTTP API yet. That test comes before the code.

**The name of a UDP stream comes from the virtual IP address.** afakt doesn't look into the packets. A program that may use UDP on port 443 of a name can send any data there, and HTTP/3 hides which site it asks for. A rule for a name says where packets go, and not what's in them.

**HTTP/3 isn't an option for the guest-proxy connection.** It needs packets, and the socket between guest and host only carries streams.

### IP streams

Some workloads need `ping` or raw IP. For them, `afakt0` becomes a [virtual device for IP packets](https://docs.kernel.org/networking/tuntap.html), and the guest agent sends whole packets. The proxy unpacks them with the [network stack of gVisor](https://gvisor.dev/docs/user_guide/networking/). It checks each connection in them like any other.

- **It's off by default.** The request that creates the task or conversation has to ask for it, and the rules have to allow it. The proxy refuses the request otherwise. Neither the agent's profile nor the workload template has a field for this yet.
- **The capsules** are those of [RFC 9484](https://www.rfc-editor.org/rfc/rfc9484#section-4.7). The host sends `ADDRESS_ASSIGN` (`0x01`) and `ROUTE_ADVERTISEMENT` (`0x03`). The guest sends `ADDRESS_REQUEST` (`0x02`). A packet is a capsule of type `0x00` with the context ID `0` and one whole IP packet.
- **Name lookups still go to the stub.** Rules only see addresses, unless the program looked up a name before.
- **The host drops overlapping or ambiguous fragments,** because two readers could understand them differently. It also drops protocols that it doesn't support.
- **It's slow.** It took three to four times the CPU time of `CONNECT` in a test, and ran at 14 to 83 MiB/s. The test used the standard's `CONNECT` and `ping` over IPv4. IPv6 and the guest's new HTTP API are untested.

## Decision on the host

**The proxy decides and connects.** It reads what the guest sends, so it also resolves, checks, and connects. It gets the guest's connection from the supervisor, and [Supervision](supervision.md) explains the split. A guest that takes over the proxy can skip these checks. The operator [accepts that](../../../rfcs/0019-workload-trust-boundary/threat-model.md#accepted-risks), and until the proxy has a sandbox, such a guest has the rights of the user's account.

The proxy does this for each connection:

1. **Bring the destination into one form.** It handles IPv4 and IPv6 addresses, both ways to write an IPv4 address inside IPv6, zone IDs, dots at the end of a name, and capital letters. Without this step, `::ffff:127.0.0.1` could pass a check for `127.0.0.1`.
2. **Look for an internal name.** These have their own table below.
3. **Resolve the name,** unless a lookup already did.
4. **Check every address against the built-in deny list.** One bad address refuses the whole name.
5. **Check the rules.** See [Network policies](network-policies.md).
6. **Connect to one of the checked addresses,** and copy the bytes. For UDP, each packet stays a packet.

**A destination with an entry of [`credentials`](network-credentials.md#entries-of-credentials) is the exception to the copy.** There, the proxy ends the encrypted session and reads each request. To one that matches, it adds the credential. When somebody takes the value back, it [closes each connection that used it](../../../rfcs/0019-workload-trust-boundary/credentials.md#taking-a-credential-back).

### Built-in deny list

The built-in deny list has the addresses that afakt refuses to every workload by default. Rules in a network policy can't change it. Whoever may create a workload on the server may pass `--allow-private ADDRESS:PORT` at launch to allow one private IPv4 address (RFC 1918) and nonzero port in the worker's network, except the host's own addresses (proposed). In the first version, that's only the server's own user, because only programs of that user can open its socket. Once other people have access, the server refuses the option from them until a policy allows it. The proxy applies the exception.

| Refused | IPv4 | IPv6 |
| --- | --- | --- |
| The host itself | `127.0.0.0/8`, `0.0.0.0/8` | `::1`, `::` |
| Private networks | `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16` | `fc00::/7` |
| Shared addresses of providers, which VPNs use as well | `100.64.0.0/10` | |
| Link-local, with the metadata services of clouds | `169.254.0.0/16` | `fe80::/10` |

**afakt also refuses every range in the registries of special addresses for [IPv4](https://www.iana.org/assignments/iana-ipv4-special-registry/iana-ipv4-special-registry.xhtml) and [IPv6](https://www.iana.org/assignments/iana-ipv6-special-registry/iana-ipv6-special-registry.xhtml).** This covers public ranges that serve the operation of the network, such as `192.31.196.0/24` for AS112.

The list also has multicast, `168.63.129.16`, where Azure has a metadata service, and every IPv6 address outside `2000::/3`, the block with the public addresses. No address with a zone ID gets through.

Some IPv6 addresses contain an IPv4 address:

| Address | Rule |
| --- | --- |
| IPv4-mapped, `::ffff:0:0/96` | Counts as the IPv4 address |
| [NAT64](https://www.rfc-editor.org/rfc/rfc6052), `64:ff9b::/96` | Allowed if, and only if, the IPv4 address is. Networks with only IPv6 use these addresses for public sites that only have IPv4 |
| Local NAT64 `64:ff9b:1::/48`, 6to4 `2002::/16`, Teredo `2001::/32`, IPv4-compatible `::/96`, and IPv4-translated `::ffff:0:0:0/96` | Refused, whatever the IPv4 address is |

The addresses of the host belong on the list, public ones included, because a service on the host may listen on them. Even with `--allow-private`, afakt refuses an address that equals one of the host's own, with `the host's own address`. Each network that one of the host's interfaces is in belongs there too, because devices at home often have public IPv6 addresses. An allowed private IPv4 target passes the host's network check for neighbors on that network.

A workload uses the afakt server only through internal names, so the server's addresses are there too. For each check, afakt reads the addresses of the host, its networks, and the server again. If it can't list them, it refuses the connection. A proxy in its [sandbox](../../../rfcs/0019-workload-trust-boundary/processes.md#information-from-the-supervisor) can't read the host's addresses and networks. The supervisor then sends them at the start, and again when they change. It looks once a second (proposed). Without a list, the proxy refuses every connection.

Some cases aren't covered:

- **Public address of a router.** If a router forwards ports from that address to the host, a workload can use them, as anybody on the internet can. Some routers also show their settings there to devices inside.
- **Networks with their own NAT64 prefix.** Only the standard one is on this list. If the translator passes on private IPv4 addresses, a workload can use them.
- **Public addresses that only the host can get to.** A route of a virtual private network, or another IPv6 subnet in a home, can lead to such addresses. They aren't in the network of an interface, so a workload can use them.

Everything else is open by default.

### Internal names

Names under `afakt.internal` belong to afakt. For these too, the guest gets a virtual IP address. The proxy compares the whole name and never looks it up outside. It handles the request itself, or passes it on to the server.

| Name | Goes to |
| --- | --- |
| `llm.afakt.internal` | The LLM gateway in the server, over the [proxy-server connection](../../../terms/proxy-server-connection.md). See [Network credentials](network-credentials.md) |
| `dns.afakt.internal` | The guest agent. It never leaves the guest |
| `git-sign.afakt.internal` | The server, which [signs commits](../../../rfcs/0009-credential-brokering/signing.md#gitsigning) for a workload with a `gitSigning` entry. Comes with snapshots |
| `api.afakt.internal` | Reserved for afakt's own API. Refused until the [identity step](../../../rfcs/0023-spiffe-identities/changes-and-plan.md#steps) brings the [`afaktAPI`](../../../rfcs/0023-spiffe-identities/tokens-and-routes.md#a-program-in-the-workload) entry, and without that entry. With it, the proxy adds the workload's token, and the API decides by the [identity of the launch](identity.md). A workload without an agent has [rights of its own](../../../rfcs/0023-spiffe-identities/tokens-and-routes.md#from-a-token-to-an-agent) |
| `mcp.afakt.internal` | Refused until the server has a gateway for the Model Context Protocol (MCP) |
| Any other | Refused |

Until there's an MCP gateway, afakt starts Claude Code with `--strict-mcp-config` and an empty configuration, so that it doesn't try to use an MCP server. That setting of the harness protects nothing. The host refuses the name. Later, the gateway checks each call by the identity of the launch, and adds the credentials for other MCP servers itself. The same gateway serves afakt's own MCP server. Its operations use the server's API.

### Supervisor-server connection

**Each process has a connection of its own to the server,** also on the same computer. The supervisor connects both, and passes the socket of the second one to the proxy, which encrypts it.

| Connection | Carries |
| --- | --- |
| Supervisor-server | Everything from afakt itself, such as the values of entries with their renewal and end. Also the network rules and the audit records |
| Proxy-server | Requests that start in the guest, such as model requests and name lookups, and also signatures. Also the commands and published ports that the server opens |

In the [first version](../../../rfcs/0019-workload-trust-boundary/steps.md#the-first-version), both use the server's Unix socket as the same user, without TLS, and the supervisor shows the worker's claim. Later, they're HTTP/2 over TLS, where the server shows a certificate and each process a [token for one service](identity.md#audiences). On `main` today, a local workload has only the model connection. See [Network credentials](network-credentials.md#in-the-first-iteration).

- **They don't pass through the worker.** An answer from a model goes on while the worker restarts.
- **It's the same for a worker on another machine.** The server has one address for both.
- **They use HTTP/2 only.** HTTP/3 didn't get a connection in any of six tries in a test.
- **They lead to one server.** Moving a connection to another server when one fails comes later.

### Proxy-server connection

**A guest can fill this connection with its own requests.** The order to take a credential back still gets through on the supervisor-server connection. That's the reason for two.

Model requests are its first use. Name lookups for the server's resolver and signatures follow. Each of these is an ordinary HTTP request. Commands and ports use the same connection, with the [streams that VM control API describes](vm-control-api.md#from-the-guest-to-the-server).

## Containers

**All containers of a workload share one network,** so everything on this page applies to each of them. A launch never gets a network of its own.

**Containers that Docker starts inside a workload** can have networks of their own, and traffic between them stays on a bridge in the guest. A test with [`testcontainers`](https://testcontainers.com/) and PostgreSQL worked that way. For traffic to the outside, two details matter:

- **The capture rules run before Docker's.** Docker rewrites the source of outgoing packets. The capture rules are in an earlier chain, and see the original packet.
- **The kernel needs modules for bridges.** They're part of the [VM image](vm-images.md).

**A browser in a container** works without proxy settings:

- **Pages** load over TCP.
- **HTTP/3** starts when a site offers it, in an `HTTPS` record or an `Alt-Svc` header. The browser uses a UDP stream, or goes back to TCP when a rule refuses UDP.
- **Calls and other traffic between browsers (WebRTC)** use UDP. The rules treat them like any other UDP.
- **For sites that afakt decrypts,** Chromium needs the workload's certificate in its own store. [Container images](container-images.md#certificates) describes that.

## Limits

| What | Limit |
| --- | --- |
| Open connections of a workload | 64 to the outside. The next one fails |
| New connections, name lookups, and requests with a credential | 64 a second, all together (proposed). The next one waits |
| Streams for the connections of programs | Two for each open connection, so 128 (proposed) |
| Other streams on the guest-proxy connection | 32 (proposed) |
| TCP connections to the name server in the guest | 64. It closes any more at once. UDP has no limit |
| Open connections to one name and port | 1,024, from the local port range |
| Data in flight for each stream | 64 KiB |
| Connections to the LLM gateway | 16 at a time |
| Connections to the MCP gateway, later | 16 (proposed) |
| Looking up a name and connecting to it | 10 seconds for both together. With more than one address, each attempt gets a share of the time that's left |
| A write that can't go on, in either direction | 2 minutes, then the connection resets |
| An answer that stands still, from the model or at a destination with a credential | 5 minutes, then the connection resets |

The proxy does the counting, with one counter for the starts and another for the open connections. For one workload or for all, people can set these limits in [`proxy.limits`](spec/fields.md#fields-of-the-workload). [Limits of a workload](../../../rfcs/0019-workload-trust-boundary/denial-of-service.md#limits-of-a-workload) has the defaults and what each one ends.

[Containment](containment.md) describes the limits on speed and on new connections, and the circuit breaker for a site that's down.

**The limits for the whole guest-proxy connection apply here too.** [VM control API](vm-control-api.md#limits) has them, such as the number of frames per second. If a guest goes over one, the whole guest-proxy connection closes, and not only one stream.

**Browsers and package managers open dozens of connections.** Nobody has checked with real ones whether 64 open connections, or 64 starts a second, are enough. A connection over the limit of open ones doesn't wait, because a program that hangs is worse than one that fails. One over the rate only waits, in the guest.

**The guest-proxy connection has a count of frames of its own.** On `main`, the host ends it at 512 in a second. A [frame counter](../../../rfcs/0019-workload-trust-boundary/denial-of-service.md#the-frame-counter) that works with the guest's new HTTP API replaces that later.

**A large download** ran at 575 MiB/s with `CONNECT` in a test on macOS. Without afakt's requests, the speed was 642 MiB/s. That was before the split into proxy and supervisor. [Supervision](supervision.md) has the cost of the split.

## When something fails

| Failure | What a program in the guest sees | What afakt does |
| --- | --- | --- |
| A port isn't on the list of the task | `EACCES` from `connect` | Nothing. The host doesn't hear about it |
| A rule refuses the connection | The connection opens and then resets, because the guest's kernel has accepted it before the host answers | Logs the reason |
| A rule refuses the name | The name doesn't exist, `NXDOMAIN` | Logs the reason |
| The site doesn't answer | A reset, after the proxy's attempt has timed out | Nothing more |
| The host's name servers don't answer | Names that worked before still resolve for up to 5 minutes. Others get `SERVFAIL` | Tries again with the next query |
| The guest-proxy connection breaks | All open connections reset | Until the step for a [second session](../../../rfcs/0019-workload-trust-boundary/processes.md#a-broken-guest-proxy-connection), the supervisor destroys the virtual machine. After it, the guest has 30 seconds to connect again, without the time that the host sleeps |
| The guest agent crashes | The same | s6 starts it again after about a second. In the first version, it has no key then, and the workload ends. [Workload identity](identity.md#open-questions) says how that changes |
| The server is down | Model requests, signatures, and new names fail. Requests with a credential go on for 5 minutes (proposed) after the supervisor-server connection ends or a `PING` on it has no answer, and then get `503`. Other connections go on | The supervisor connects both again. With rules from the server, [Network policies](network-policies.md) sets a time limit |
| Somebody takes a value back | While the supervisor-server connection is up, requests that use it end within 1 second. Without it, the 5 minutes of the row above apply | [Forgets the value](../../../rfcs/0019-workload-trust-boundary/credentials.md#taking-a-credential-back). This comes in a later step |
| Someone blocks the workload's egress | New connections fail with a reset, and open ones reset | See [Containment](containment.md#egress-block) |
| The proxy ends | Its connections end with it | Until the step for a second session, the supervisor destroys the virtual machine. After it, a new proxy starts, its values come from the server again, and the guest has 30 seconds to connect, without the time that the host sleeps. See [End of a process](../../../rfcs/0019-workload-trust-boundary/processes.md#end-of-a-process) |
| The supervisor ends | The workload ends | See [Supervision](supervision.md) |

A connection that breaks isn't repaired. The program has to open it again, as it would after any network failure.

## What afakt records

The proxy gives the content of one line for each connection, and the supervisor writes it. It has the destination with name, address, and port, the bytes in both directions, the rule that decided, and the reason for the end. Contents are never in it.

- **Metrics** count connections, bytes, and refusals by reason, and measure the time to connect.
- **Traces** get one span for each stream, under the trace of the launch.
- **These records go to the server** over the supervisor-server connection, and never through the workload's own way out or straight to the internet. A buffer in memory covers interruptions of the supervisor-server connection.

Telemetry can lose lines. [Network policies](network-policies.md#audit) describes the audit records, which exist for each permitted connection. They wait on the host's disk, and not in memory.

## Tests that have to pass

A build of this part needs tests that act as a hostile guest:

- The list of the virtual machine's devices has no network card.
- With the capture rules deleted, nothing gets out except over the guest-proxy connection.
- For TCP and UDP, the host refuses loopback, metadata, and private addresses. The tests write each in every form: IPv4, IPv6, and IPv4 inside IPv6.
- When a name changes its address after the check, the proxy still connects to the checked one.
- Connections to the afakt server and to another machine in the private network fail. The test does this in an idle workload as well as during a launch.
- Landlock's port rules still work with TPROXY. Earlier tests only covered them with the capture of [Process identity](process-identity.md).
- Network streams that flood the guest-proxy connection, or stop reading, don't hold up control messages. An earlier test with hostile guests didn't cover network streams, or the write limit for them.

Each of them runs on every hypervisor, including the one of Windows.

## In the first iteration

On `main`, the released programs and the new programs of [RFC-0018](../../../rfcs/0018-module-layout/index.md) differ. In the released ones, **a local workload has public TCP access,** with or without an LLM profile, and its supervisor is the only process on the host that takes part. They have no workload proxy, and no server that sends rules. The built-in deny list is the only rule, and on `main` that stays so, apart from the `--allow-private ADDRESS:PORT` exceptions that a person sets at launch. [How local workloads work](../../../../manual/explanation/workloads/index.md) describes the rest.

**In the new programs,** `afakt-workload-proxy-next` holds the guest's connection for a workload that a worker claimed. The guest dials and is then the HTTP server, as this page describes. The proxy adds the token for GitHub's API. It refuses the addresses of the built-in deny list, and has no `--allow-private` exceptions and no sandbox.

**The released guest has its part:**

- **The guest sets its network up once,** when the host's first `container.create` arrives and before the container exists. The name server starts first, then `/etc/resolv.conf` gets its address, `127.0.0.53`. The capture of connections comes last. In a test on Linux, the sign-in and these steps took less than 0.1 seconds together.
- **It needs the loopback device.** `afakt-guest-init` brings that up before anything else in the network starts.
- **If one part fails, the container doesn't start.** The error identifies the part, such as `container did not start: set up the network: the guest's name server did not start`. The guest's own text stays out of that message.
- **The host sends names that need an address before the container starts.** Today that's `llm.afakt.internal`, and only for a workload with an LLM profile.
- **Public names get an address when a program looks them up.** The guest's name server answers by itself, with a virtual IP address from `100.127.0.0/16` and `fd61:6661:6b74::/64`, and doesn't ask the host. It has room for 65,534 names until the virtual machine stops. Then a new name gets `SERVFAIL`.
- **A connection to an address without a name** goes to the host with the address in place of the name.
- **The released guest is the HTTP client.** It sends each connection as a `CONNECT` request, and the code on a Mac answers `502` for a refusal.
- **Tasks have no list of ports yet,** so a program can use every port.
- **The network ends with the session.** A save doesn't wait for open connections.

A program in the container sees this:

| Attempt | Result |
| --- | --- |
| A lookup of a public name, also one that doesn't exist | A virtual IP address, at once |
| A connection to a name that doesn't exist | A connection that resets |
| An address or a name that the host refuses | A connection that resets |
| A server that doesn't accept the connection | A connection that resets, after at most 10 seconds |
| A lookup of another record type, such as `TXT`, `MX`, or `SRV` | No records |
| A name under `localhost`, or one under `afakt.internal` that the host didn't send | The name server says that the name doesn't exist |
| UDP to another computer | `operation not permitted` |

**Programs of one workload can see each other's open connections** and their addresses. They share the network, so `/proc/net/tcp` shows the connections of all.

**The host connects each tunnel:**

- **`connectPublic`** in `internal/bootstrap/workload` gives each local workload the dialer of `internal/adapter/outbound/egress`, with its defaults and the workload's allowed targets. The supervisor resolves the name with the resolver of the Mac and checks every address. Resolving and connecting have 10 seconds together. It doesn't keep answers. Each connection resolves the name again.
- **`llm.afakt.internal` is the only internal name on the host that works,** and the only connection that needs a server.
- **`ModelDialer` in `internal/app/supervisor` decides for a workload with an LLM profile.** It sends only this name on port 443, in this one spelling, to the model proxy, and every other target to the public dialer. A failed connection to the model never goes there. A refusal has a status, and never a reason, because that could tell a program which internal names exist.
- **An idle connection has no time limit.** A write that can't go on resets the connection after 2 minutes, or 5 for the model.
- **The log `ID.model.log` has a line for each connection, to the model or not, and each refusal of another kind,** with the name, the port, and the reason. In any 10 minutes, it writes at most 100 lines for the LLM gateway and 100 for all other names. `unlogged` in a line counts the ones of its kind that are missing before it.
- **Refusals by an address rule or an internal name go to the supervisor's log,** with or without an LLM profile, and aren't repeated in `ID.model.log`. The first refusal of each target under a rule writes a warning line (`WARN refused a connection of the guest name=... port=... protocol=tcp rule="..." reason="..."`, prefixed with the timestamp) before returning the refusal to the guest. Each rule records at most 1,000 different targets. On target 1,001, it writes one line saying that the rule's list is full, and then nothing more for that rule. `afakt workload view --local ID` prints the log's full path in `Log` (and `log` in JSON). `delete` and `run --rm` remove this file.
- **The supervisor's log also has a line for each other connection that the public dialer couldn't make,** including one to a name that doesn't exist. In any 10 minutes, it gets at most 100 of these lines, and `unlogged` in a line counts the ones that are missing before it.

**Other parts of this page are still plans.** A lookup doesn't go to the host, which means that DNS over HTTPS, saved answers, and `NXDOMAIN` for a refused name don't exist yet. A query over UDP to another resolver fails, and one over TCP goes out like any connection. Rules, UDP, IP streams, and most of [what afakt records](#what-afakt-records) come later. The code in the guest runs in `afakt-guest-init`, which does the guest agent's work on this page. s6 and `afakt-guest-agent` come after that. Until then, a crash in this code ends the virtual machine, because `afakt-guest-init` is the first process of the guest.

## Open questions

- **Is the guest's new HTTP API fast enough for UDP?** Recommendation: measure DNS, HTTP/3, and echo with it on all hypervisors before writing the rest. Do the same with `ping` before IP streams.
- **Which resolver does the server get later?** Recommendation: run [Unbound](https://nlnetlabs.nl/projects/unbound/about/) beside the server, because it checks DNSSEC signatures. A small resolver inside the server would be simpler, but it would have to trust the one that it asks.
