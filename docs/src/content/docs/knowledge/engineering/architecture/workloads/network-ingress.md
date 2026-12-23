---
type: Architecture
title: Network ingress
description: How people reach a port in a workload that nobody can connect to directly. Covers finding ports, publications, the way in, forwards, previews in the browser, sharing, limits, and failures.
x-afakt-id: 01mag7aztdecca811fcgk5xv2m
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:27:19Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: medium
      at: "2026-12-23T02:27:19Z"
tags: [afakt, workloads, architecture]
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Network ingress

An agent has started a web server in its workload, and a person wants to look at the page. They can't connect directly, because a workload doesn't have an address outside. Network ingress is the way to such a port, from a browser or from any other program on the person's computer.

**The guest never listens for connections from outside.** All connections between guest and host start in the guest. To reach a port, the host sends a message to the guest agent, which connects to the program and opens a stream to the host.

[Workload model](model.md) defines the terms. For traffic in the other direction, see [Network egress](network-egress.md).

![A browser, or a port forward, connects to the afakt server. The server checks whether this person may open the port, and sends the request to afakt-workload-proxy. The proxy asks afakt-workload whether the publication and its generation are valid, and gets the permission. It sends the request on to afakt-guest-agent, which connects to the program in the container. The guest agent then opens a tunnel to the proxy, and the proxy opens one to the server. From then on, bytes flow between the person and the program.](./network-ingress.d2)

## Finding ports

The guest agent watches which ports programs listen on, so that `afakt workload port list` and the dashboard can show them. It uses the kernel's own records (proposed):

| Source | For |
| --- | --- |
| `sock:inet_sock_set_state`, a kernel event, with a [Berkeley Packet Filter (BPF)](https://docs.kernel.org/bpf/) program | TCP sockets that start or stop listening |
| BPF programs at `cgroup/post_bind4` and `cgroup/post_bind6` | Sockets for the User Datagram Protocol (UDP) that take a port |
| A list from the kernel, [`sock_diag`](https://man7.org/linux/man-pages/man7/sock_diag.7.html) | Everything that's there when the watch starts, and a comparison every 5 seconds |
| `/proc/net/tcp` and its siblings | When the others aren't available |

- **The BPF programs come with [Process identity](process-identity.md).** Until then, the guest agent only compares lists, once a second.
- **The guest's kernel needs `CONFIG_INET_DIAG` for `sock_diag`.** Its [configuration](https://github.com/tbhb-dev/afakt/blob/0015d668a4081a6858dc1e673bd536e07dc4093a/images/kernel/common.config) doesn't have the option yet. Without it, `/proc/net/tcp` is the only list.
- **Each network in the guest counts,** including those that Docker creates.
- **afakt's own sockets don't appear.** The guest agent leaves out its own, and those of system services.

### Record of a port

| Field | Meaning |
| --- | --- |
| `port`, `protocol`, `family` | The number, `tcp` or `udp`, and IPv4 or IPv6 |
| `bind_address` | `127.0.0.1`, `0.0.0.0`, or another address |
| `listener_id` | Stays the same while this socket exists |
| `generation` | Goes up when a new socket takes the same port |
| `netns` | Which network in the guest |
| `owner` | The program: process ID, start time, path, and container |

The messages `watchPorts` and `portChanged` have these records. A list has 4,096 entries at most, and the guest can send 64 changes per second. [Control API](vm-control-api.md) has the messages.

**The owner is a hint,** because it comes from the guest, which can lie. afakt shows the program's name, and uses it to follow a restart. A rule may forbid something because of it, but never allow anything.

**A port on this list isn't open to anyone.** Neither is one in the spec's `ports`. That takes a publication.

### Ports that a program can use

A program that runs under Landlock can only listen on the ports in its list. [Container hardening](container-hardening.md) has them. It includes the usual ports of development servers, such as 3000, 5173, and 8080. For others, there's `sandbox.ports`. Ports that Docker publishes aren't subject to this, because Docker opens them itself.

## Publications

A **publication** makes one port of one workload available, and says for whom. The server stores it. Every connection from outside belongs to one.

| Kind | For | Made by |
| --- | --- | --- |
| `forward` | A port on a person's own computer | `afakt workload port forward`, for as long as it runs |
| `preview` | A web page in the browser | A person, or an agent |
| `editor` | The editor of the workload | `afakt workload editor`. See [Command execution](command-execution.md) |

| State | Meaning |
| --- | --- |
| `live` | Connections work |
| `waiting` | No program listens on the port right now |
| `suspended` | afakt closed it, and a person has to confirm it |

- **It starts with one viewer,** the owner of the workload.
- **An agent may publish a port of its own workload** (proposed). Only the owner can see it then. The link goes to the owner and not to the agent. Sharing needs a person.
- **Rules decide who may publish, open, and share.** See [Network policies](network-policies.md).
- **The API** is `POST /workloads/ID/ports/PORT/publications`.

**A restart of the program keeps the publication.** Development servers restart often. If the new socket belongs to the same program in the same container, the publication follows it. Otherwise, afakt suspends it (proposed). Somebody might not want to show the new program. A person who confirms it gets a new publication with a new address.

## The way in

| Step | What happens | Who |
| --- | --- | --- |
| 1 | Check that this person may open the publication | Server |
| 2 | Send `openPort` over the supervisor link, with an ID for the tunnel, the port, and the generation | Server |
| 3 | Ask the supervisor, which checks that its copy of the data has the publication, that the generation fits, and that the limits allow it (proposed) | Proxy |
| 4 | Send `openPort` to the guest | Proxy |
| 5 | Connect to the program within 1 second, and answer | Guest agent |
| 6 | Open the tunnel, `POST /v1/ports/TUNNEL`, on the hop, within 1 second | Guest agent |
| 7 | Open the same on the supervisor link, and copy the messages between the two | Proxy |

**The server decides, and step 3 only guards against mistakes.** The supervisor gets its copy with the signed revisions that [Network policies](network-policies.md) describes. If it hasn't had news for 5 minutes, it refuses new connections and closes open ones.

**The worker isn't on this path.** It can restart while a person uses a preview.

- **A tunnel has a format of its own,** `afakt.tunnel.bytes.v1`. Channel 0 goes to the program, and channel 1 comes from it. A message on channel 255 ends one direction, while the other can go on. [Control API](vm-control-api.md) describes the format.
- **The guest agent connects from the program's own network.** For a container that Docker started, it enters that container's network first.
- **It connects to `localhost`** if the program listens there or on all addresses. It uses IPv4 or IPv6, whichever the program has. For a program on another address, it uses that one.
- **If the program doesn't answer,** the error is `connection_refused` or `timeout`. After a restart of the program, it's `stale_listener`, and the server asks again with the new generation.
- **The guest can only answer.** It can't start a connection to a person. A tunnel with an ID that the proxy never sent gets `404`, and counts as a violation of the protocol. See [Supervision](supervision.md).

### Protocols

| Protocol | Support |
| --- | --- |
| TCP | Yes |
| HTTP/1.1, WebSocket | Yes. This is the default for previews |
| HTTP/2 without encryption, such as for gRPC | An option of the publication: `upstream: h2c` |
| HTTPS in the workload | An option: `upstream: https`. The server doesn't check the certificate, because it comes from the guest anyway |
| UDP | Later, for forwards |
| HTTP/3 | Not to the program |

## Forwards

`afakt workload port forward WORKLOAD 3000` makes port 3000 of the workload available as port 3000 on this computer. `8080:3000` picks another local port.

- **Each connection is a WebSocket** to the server, `GET /workloads/ID/ports/PORT/forward`, with `afakt.tcp.v1` as its protocol.
- **The command listens on `127.0.0.1` only,** and prints that address in place of `localhost`. Browsers send cookies for `localhost` to each of its ports. A program in a workload could otherwise get the cookie of afakt's dashboard.
- **The publication ends with the command.**

**With `--local`, there's no server and no publication.** `afakt` opens a stream for each connection through the control socket. Whoever can use the workload's folder can use its ports. The supervisor passes the bytes to the proxy, and steps 4 to 6 are the same.

## Previews

A preview shows a web page from a workload in the browser. That page is code that nobody has checked. The browser must keep it away from the dashboard, and from other previews.

### Address

**Each publication has a host name of its own,** which afakt never uses again (proposed):

| Server | Address |
| --- | --- |
| On the internet | `https://PORT-ID.preview.example.com` |
| On the same computer | `http://PORT-ID.preview.localhost:SERVERPORT` |

`ID` is 80 random bits in 16 characters. It makes the name unique. It isn't a secret, because the server checks each request anyway.

A browser keeps data for each host name, including programs that can answer later requests, called service workers. If the next program on port 5173 got the same name, the old one's service worker could read its traffic.

### Opening a preview

The address alone doesn't open anything. For each request, the server needs to know who's asking. But a preview must not get the dashboard's cookie. For that reason, the dashboard passes on a code that works once:

1. The person opens the preview in the dashboard, which calls `POST /api/v1/publications/ID/handoffs`.
2. The server checks the rules and returns a code. It's valid for 30 seconds, and only for this preview.
3. In the body of a form, the dashboard sends the code to `/_afakt/enter` on the preview's host. It never appears in an address or a log.
4. The server exchanges it for a cookie that's valid for this host only: `__Host-afakt-pv`, with `Secure`, `HttpOnly`, and `SameSite=Lax`.
5. From then on, the server checks each request: the cookie, and whether this person may open the publication. It remembers the answer for up to 30 seconds.

- **Someone who opens the address directly** goes to the dashboard first. After signing in, they come back with a code.
- **A session lasts up to 12 hours.** It ends earlier if the person signs out of the dashboard, or loses access. The server then closes open streams at once.
- **A script can send an afakt token** in the `Authorization` header. The server removes it before the request goes to the workload.
- **Previews need a server with authentication.** While that's turned off, the server doesn't open the port for previews (proposed).

### Separation in the browser

| Between | What separates them |
| --- | --- |
| Preview and dashboard | Different hosts. The API refuses requests that come from a preview's page |
| Stored data of two previews | Different hosts |
| Requests from one preview to another | The server refuses them, as described below |
| Cookies of two previews | Nothing. A page can set a cookie for `preview.example.com` and every host under it. It can't change afakt's own cookie, but it can confuse another program |

The last gap closes when previews have a domain of their own that's on the [Public Suffix List](https://publicsuffix.org/). An installation can set the domain.

**Browsers say where a request comes from,** in [`Sec-Fetch-Site`](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Sec-Fetch-Site) and related headers. The server allows:

- requests from the preview's own page, and those that a person starts by typing an address,
- links from other sites, if they open a whole page with `GET` or `HEAD`,
- requests from another preview of the same workload, so that a page can call its own API on a second port.

All others get `403`, including a page that tries to show the preview in a frame. For the editor, the third kind isn't allowed either.

### Changes to requests

| Part | What the server does |
| --- | --- |
| `Host` | Sends `localhost:PORT`, because development servers often refuse other names. `host: preserve` turns that off. The real name is in `X-Forwarded-Host` |
| `Origin` | Changes it in the same way, if it's the preview's own |
| Cookies and `Authorization` of the program | Passes them on |
| Cookies and tokens of afakt | Removes them |
| `Set-Cookie` from the program | Drops it if it has a `Domain`, or a name that afakt uses |
| `Location` with `localhost` | Changes it to the preview's address |
| Paths under `/_afakt/` | Answers them itself |

The server doesn't store or compress answers, so streams arrive without a delay. Live reload of development servers works without a change to the program.

## Sharing

| For | How people prove their identity | Longest time | Default |
| --- | --- | --- | --- |
| `signed-in`: people with an account | They sign in | 7 days | On |
| `external`: people with an email address | A link to that address, which works once | 7 days | Off. Later |
| `public`: anyone with the link | Not at all | 24 hours | Off. Later |

- **Each share ends at some point,** and its owner can end it earlier. Its open connections close then.
- **For the first two, anyone may know the link,** because it only has the preview's address.
- **For a public share, the link has to contain a token.** It's in the part after `#`, which browsers don't send to servers. A page of afakt reads it and exchanges it for a cookie.
- **To share with people outside the server's network,** an installation needs a public address or a tunnel service. There's one tunnel for the installation. It ends at the server's port for previews, so afakt still checks each request.

## Agents and other programs in the workload

**A program in the same workload doesn't need any of this.** It connects to `localhost`. An agent that tests its page with a browser in the workload does the same. It can't use the preview's address, because the server is on the list of refused addresses, and because the agent has no session.

Over the Model Context Protocol, afakt offers an agent `ports_list` and `ports_publish`. `ports_share` only asks a person, who then shares the port under their own name.

**Another workload can't connect,** as [Workload identity](identity.md) says.

## Limits

These numbers are a proposal:

| What | Limit | Over it |
| --- | --- | --- |
| Connections into a workload | 32 at a time. 8 of them are for the owner only | `429` with `Retry-After` |
| New connections | 64 per second, with bursts of 128 | The same |
| Idle connection | 5 minutes. WebSockets that send pings don't count as idle | It closes |
| Unused connections that the server keeps for a preview | 4, for 30 seconds | They close |
| Upload in one request | 1 GiB. A setting | `413` |

They have their own part of the hop's streams. A browser with dozens of tabs can't block a command or a signal that way. On the supervisor link, the windows for flow control grow with the distance. With the 64 KiB of the hop, an upload to a host 20 milliseconds away would stop at about 3 MiB/s.

## When something fails

| Failure | Connections | What a person sees |
| --- | --- | --- |
| The program restarts | Close | A page that says so, and tries again every 2 seconds |
| Another program takes the port | Close | The publication is `suspended` |
| The worker restarts | Go on | Nothing |
| The server restarts | Close | The browser connects again. Publications, shares, and sessions are in the database |
| The supervisor link breaks | Close | A page that says so |
| The supervisor or the proxy crashes | Close | The workload is `lost`, and the preview returns `410` |
| The workload ends | Close | `410`, forever |

### Quarantine and egress block

**In a quarantine,** the server first suspends all publications of the workload, and ends their sessions and shares. That's part of its answer to the quarantine, and it doesn't wait for the host. Viewers get a page with `503`. [Containment](containment.md) has the steps on the host. The next workload has new publications with new addresses.

**An egress block** only suspends `external` and `public` shares (proposed). The owner can still look at the workload to find out what's wrong.

## Audit

afakt records each publication, share, session, and connection. The record of a grant comes first, and without it, the grant fails. Closing something never waits for a record. For a connection, it has the person, the publication, the generation, and the number of bytes. Single HTTP requests only show up in telemetry.

## In the first iteration

**A workload has no network, and its ports aren't available outside.** [No network](../../security/guarantees/no-network.md) covers this direction too.

The parts come in this order:

1. The list of ports, and `port forward`. With `--local`, both work without a server.
2. Previews and sharing with signed-in people, after the server's API has authentication.
3. `external` and `public` shares, and UDP.

## Open questions

- **Do browsers open `*.preview.localhost`?** Recommendation: test the current versions, including whether they accept the cookie without HTTPS. If one fails, local previews use `127.0.0.1` with a port for each. All previews then share their cookies.
- **What happens when another program takes a published port?** Recommendation: suspend the publication, as this page describes. The other options are to follow every program, or to suspend it after each restart.
- **May an agent publish a port without asking?** Recommendation: yes, for the owner only.
- **Can previews of different people share a domain?** They could set cookies for each other. Recommendation: accept that for one person. Before more people use a server, give previews a domain on the Public Suffix List.
- **Do previews work before the API has authentication?** Recommendation: no. A person can use `port forward` until then.
- **Which tunnel service comes first?** Recommendation: start with Cloudflare Tunnel, after a test in public with WebSockets, paths, and the end of a share.
- **Are 32 connections enough?** Nobody has measured previews over the new hop. Recommendation: test a page with live reload and a large upload before fixing the numbers.
- **Can one workload use a port of another one?** Recommendation: not now. It would need a rule on both sides, and the traffic would go through the server.
