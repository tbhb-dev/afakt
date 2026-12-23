---
type: Architecture
title: Network ingress
description: How people reach a port in a workload that nobody can connect to directly. Covers finding ports, published ports and their states, the path of a connection, port forwards, previews in the browser, the editor, sharing, limits, audit, and failures.
x-afakt-id: 01mag7aztdecca811fcgk5xv2m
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
sidebar: {order: 19}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Network ingress

An agent has started a web server in its workload, and a person wants to look at the page. They can't connect directly, because a workload doesn't have an address outside. Network ingress is the path to such a port, from a browser or from any other program on the person's computer.

**The guest never listens for connections from outside.** All connections between guest and host start in the guest. To reach a port, the host sends a message to the guest agent, which connects to the program and opens a stream to the host.

**A port opens only through a published port.** That's a record on the server with one port of one workload, and the people who may use it. What the guest reports about its ports never opens anything.

**Most of this page is proposed.** Decisions have settled the guest connection and the supervisor connection with their tunnels, the WebSockets between a person's programs and the server, and the commands `port list` and `port forward`.

[Workload model](model.md) defines the terms. For traffic in the other direction, see [Network egress](network-egress.md).

![A browser, or a port forward, connects to the afakt server. The server checks whether this person may open the port, and sends openPort to afakt-workload-proxy. The proxy asks afakt-workload whether the published port and its generation are valid, and gets the permission. It sends openPort on to afakt-guest-agent, which connects to the program in the container. The guest agent then answers and opens a tunnel to the proxy on the guest connection, and the proxy opens one to the server on the supervisor connection. From then on, bytes flow between the person and the program.](./network-ingress.d2)

## Finding ports

The guest agent watches which ports programs listen on, so that `afakt workload port list` and the dashboard can show them. It uses the kernel's own records (proposed):

| Source | For |
| --- | --- |
| `sock:inet_sock_set_state`, a kernel event, with a [Berkeley Packet Filter (BPF)](https://docs.kernel.org/bpf/) program | TCP sockets that start or stop listening |
| BPF programs at `cgroup/post_bind4` and `cgroup/post_bind6` | Sockets for the User Datagram Protocol (UDP) that take a port |
| A list from the kernel, [`sock_diag`](https://man7.org/linux/man-pages/man7/sock_diag.7.html) | Everything that's there when the watch starts, and a comparison every 5 seconds |
| `/proc/net/tcp` and its siblings | When the others aren't available |

- **The BPF programs run while a program makes its call.** They see its process ID, its cgroup, the cookies of the socket and of the network namespace, and the address with the port. A cookie is a number that the kernel uses only once during a boot.
- **An event only starts a comparison** (proposed). In a test, one development server caused several events for one socket. A program that takes a port doesn't have to listen on it either. After an event, the guest agent looks at the kernel's list and reports what's there.
- **The list repairs what an event missed.**
- **The BPF programs come with [Process identity](process-identity.md).** Until then, the guest agent only compares lists, every 100 milliseconds as in today's code.
- **The guest's kernel needs `CONFIG_INET_DIAG` for `sock_diag`.** Its [configuration](https://github.com/tbhb-dev/afakt/blob/0015d668a4081a6858dc1e673bd536e07dc4093a/images/kernel/common.config) doesn't have the option yet. Without it, `/proc/net/tcp` is the only list.
- **Each network namespace in the guest counts,** including those that Docker creates. The guest agent gets them from the list of running containers, or from `/proc/PID/ns/net` of a container's first process.
- **afakt's own sockets don't appear.** The guest agent leaves out its own, such as those for DNS and for captured connections, and those of system services such as containerd and Docker. It goes by the socket's owner. A list made at boot would miss a service that starts later.

### Record of a port

| Field | Meaning |
| --- | --- |
| `port`, `protocol`, `family` | The number, `tcp` or `udp`, and IPv4 or IPv6 |
| `listening` | Whether the port opened or closed. Only in `portChanged` |
| `bind_address` | `127.0.0.1`, `0.0.0.0`, or another address |
| `listener_id` | Stays the same while this socket exists |
| `generation` | Goes up when a new socket takes the same port and protocol in the same network namespace. It starts again with each boot, so it only counts together with the boot ID of the [hello](vm-control-api.md) (proposed) |
| `netns` | Which network namespace in the guest |
| `owner` | The program: process ID, start time, path, cgroup, and container |

The messages `watchPorts` and `portChanged` have these records. A list has 4,096 entries at most, and the guest can send 64 changes per second. [VM control API](vm-control-api.md) has the messages.

The guest agent finds the owner in the same way as [Process identity](process-identity.md) does. It compares the `inode` of `/proc/PID/exe` with the one from the event, and then reads the path, the start time, and the cgroup. It doesn't need the program's hash here.

### Value of the record

**The owner is a hint,** because it comes from the guest, which can lie. Even an honest guest can't tie a published port to one socket. With `SO_REUSEPORT`, more than one program can listen on the same port. In a test of that, 8 of 16 connections went to another program than the one that the check had found. That does little harm, because all programs in a workload count as one party. afakt uses the owner in three ways:

1. **To show it,** as in `5173 node main` for port 5173, the program `node`, and the container `main`. `port list` also shows which ports are published.
2. **To follow a restart** of the program. See [A new program on the port](#a-new-program-on-the-port).
3. **To refuse.** A rule may forbid something because of the owner, such as publishing a port of a database container. It can never allow anything because of it. See [Network policies](network-policies.md#rules-about-a-process).

**A port on this list isn't open to anyone.** Neither is one in the spec's `ports`. That takes a published port.

### Ports that a program can use

A program that runs under Landlock can only listen on the ports in its list. [Container hardening](container-hardening.md#ports) has them. It includes the usual ports of development servers, such as 3000, 5173, and 8080. On any other port, the program gets `EACCES`, unless `sandbox.ports` adds it.

- **Landlock doesn't hide a port.** The guest agent finds each of them.
- **Other tasks of the workload can connect** to a port on that list, because they have the same list for connecting.
- **Ports that Docker publishes aren't subject to the list for listening,** because Docker opens them itself. A task that connects to such a port still needs it in its own list. That's the case for the development ports, but not for others.

## Published ports

A **published port** makes one port of one workload available, and says for whom. The server stores it, and the supervisor gets a copy with the data about its workload. Every connection from outside belongs to one.

| Kind | For | Made by |
| --- | --- | --- |
| `forward` | A port on a person's own computer | `afakt workload port forward`, for as long as it runs |
| `preview` | A web page in the browser | A person, or an agent |
| `editor` | The [editor](#editor) of the workload | `afakt workload editor` |
| `service`, later | [Another workload](#other-workloads) | Not settled yet |
| `mcp`, later | A server for the Model Context Protocol (MCP) in the workload. See [MCP servers](#mcp-servers) | Not settled yet |

| Field | Contents |
| --- | --- |
| ID, `workload`, `port`, `protocol`, `kind` | What it's for |
| Host name | Its [address](#address), for a `preview` or an `editor` |
| `generation` | The generation of the port that it belongs to at the moment |
| `state` | See [States](#states) |
| `created_by_user` or `created_by_launch` | One of the two |
| `viewers`, `viewer_groups` | The owner of the workload, and everybody with a valid share. The server calculates them again when a share begins or ends |
| `upstream`, `host` | [Options](#protocols) for the connection to the program |

- **It starts with one viewer,** the owner of the workload.
- **An agent may publish a port of its own workload** (proposed). Only the owner can see it then. The link goes to the owner and not to the agent. Sharing needs a person.
- **Rules decide who may publish, open, and share.** See [Decisions and records](#decisions-and-records).
- **The API** is `POST /api/v1/workloads/ID/published-ports` (proposed). For previews, the commands are `afakt workload preview create`, `list`, and `delete`.

### States

| State | Meaning |
| --- | --- |
| `live` | Connections work |
| `waiting` | No program listens on the port right now |
| `disabled` | afakt closed it, and a person has to confirm it |

| When | From | To |
| --- | --- | --- |
| The program stops listening | `live` | `waiting` |
| The same program listens again | `waiting` | `live`, with the new generation |
| Another program listens on the port | `live`, `waiting` | `disabled` |
| Somebody confirms the other program | `disabled` | Deleted. A new published port with a new address takes its place |
| The workload goes into quarantine | Any | `disabled` |
| Somebody confirms it after an operator lifted the quarantine | `disabled` | `live`, or `waiting` |
| The workload is `exited` (proposed) | `live` | `waiting`. After a `start`, the first two rows apply again |
| Somebody unpublishes it, the workload terminates, or the `port forward` command ends | Any | Deleted |

A deleted preview answers `410`, forever.

**A port is only there while its program runs.** When an agent starts a development server and its launch ends, the server ends too, because the virtual machine stops. To look at the page afterwards, somebody has to start the workload and the server again. While the agent waits for the next message, an open preview keeps the launch running (proposed). [Workload lifecycle](lifecycle.md#launches) has that rule.

### A new program on the port

**A restart of the program keeps the published port.** Development servers restart often, and each time the socket is a new one. If the new socket belongs to a program with the same path in the same container, the published port follows it without a question.

**Otherwise, afakt disables it** (proposed). Somebody might not want to show the new program. A person who confirms it gets a new published port with a new address. Both cases leave an audit record.

The path isn't always enough. A lot of development servers run as `node`, so afakt can follow to the wrong one. Nobody has tested how often that happens.

## Path of a connection

| Step | What happens | Who |
| --- | --- | --- |
| 1 | Check that this person may open the published port | Server |
| 2 | Send `openPort` over the supervisor connection, with an ID for the tunnel, the published port, and the generation | Server |
| 3 | Ask the supervisor for its [check](#check-on-the-host) (proposed) | Proxy |
| 4 | Send `openPort` to the guest | Proxy |
| 5 | Connect to the program within 1 second, and answer | Guest agent |
| 6 | Open the tunnel, `POST /v1/ports/TUNNEL`, on the guest connection, within 1 second | Guest agent |
| 7 | Open the same on the supervisor connection, and copy the messages between the two without a change | Proxy |

**The guest opens the tunnel, although the host wants the connection.** In HTTP/2, only the client can open a stream, and the guest is the client on the guest connection. The proxy is the client on the supervisor connection, which the supervisor opens and encrypts. [VM control API](vm-control-api.md#from-the-guest-to-the-server) has the details. Both work the same way: the other side asks on the control stream, and the client opens the tunnel.

**The worker isn't on this path.** It can restart while a person uses a preview.

- **A tunnel has a format of its own,** `afakt.tunnel.bytes.v1`. Channel 0 goes to the program, and channel 1 comes from it. [VM control API](vm-control-api.md#tunnels) describes the format.
- **A message on channel 255 ends one direction,** while the other can go on. A client that has sent everything can still wait for the answer. In an early test without this signal, the connection stayed open after the client had finished, and took a place from the next one.
- **`openPort` counts as one of the 16 calls to the guest** until the answer, so for a second at most.
- **The guest can only answer.** It can't start a connection to a person. A tunnel with an ID that the proxy never sent gets `404`, and counts as a violation of the protocol. The third violation in 10 minutes leads to [quarantine](containment.md). A tunnel that's only late gets `404` too, but it only appears in the log.
- **A guest that answers slowly, or not at all,** uses up its own places for connections, and no one else's.

### Check on the host

**The server decides, and step 3 only guards against mistakes.** The supervisor doesn't run a rule, and no rule can loosen its check:

- The request came over the supervisor connection.
- Its copy of the data has the published port, and the port is `live`.
- The generation fits, and is from this boot.
- The [limits](#limits) allow one more connection.

The supervisor gets its copy with the signed revisions that [Network policies](network-policies.md) describes. **If it hasn't had news for 5 minutes, it refuses new connections and closes open ones.** Without news, it can't know that somebody unpublished a port. When the supervisor connection is down, the server can't ask for a connection anyway. The rule is for a connection that only works in part.

### Connection in the guest

- **The guest agent connects from the program's own network namespace.** For the workload's containers, that's its own. For a container that Docker started, it enters that container's network namespace with `setns` first, on a thread that it locks for that time. A port that Docker publishes is in the workload's own namespace again.
- **It connects to `localhost`** if the program listens there or on all addresses. It uses IPv4 or IPv6, whichever the program has. Some development servers only listen on `::1`. For a program on another address, it uses that one.
- **The capture of outgoing traffic doesn't touch these connections.** They never leave through the interface that [Network egress](network-egress.md) captures. The BPF programs leave out the guest agent's cgroup too, so a connection can't come back to it.
- **If the program doesn't answer,** the error is `connection_refused` or `timeout`. After a restart of the program, it's `stale_listener`, and the server asks again with the new generation.

### Protocols

| Protocol | Support |
| --- | --- |
| TCP | Yes |
| HTTP/1.1, WebSocket | Yes. This is the default for previews |
| HTTP/2 without encryption, such as for gRPC | An option of the published port: `upstream: h2c`. The server speaks HTTP/2 from the first byte, because nothing negotiates the version |
| HTTPS in the workload | An option: `upstream: https`. The server doesn't check the certificate, because it comes from the guest anyway |
| UDP | Later, for forwards and other workloads. Each packet is one message in the tunnel. A preview never uses it |
| HTTP/3 | Not to the program. A deployment can offer it to browsers, and it ends at the gateway in front of the server |

## Port forwards

`afakt workload port forward WORKLOAD 3000` makes port 3000 of the workload available as port 3000 on this computer. `8080:3000` picks another local port, and the command takes more than one port at once.

- **Each connection is a WebSocket** to the server, `GET /api/v1/workloads/ID/ports/PORT/forward`, with `afakt.tcp.v1` as its protocol.
- **The command creates a published port of the kind `forward`,** unless there's one, and deletes it when it ends. Only the owner can use it. That way, a forward passes the same checks and leaves the same records as a preview.
- **The command listens on `127.0.0.1` only,** and prints that address in place of `localhost`. Browsers send cookies for `localhost` to each of its ports. A program in a workload could otherwise get the cookie of afakt's dashboard, or overwrite it.
- **It's the simplest way for one person to see a page.** The browser doesn't need a sign-in for it.
- **Once the API has authentication,** the route takes a token, like every other one.
- **For UDP** (later), there's `--udp`, with the protocol `afakt.udp.v1`. Each binary message is one packet.

**With `--local`, there's no server and no published port.** `afakt` opens a stream for each connection through the control socket. Whoever can use the workload's folder can use its ports. The supervisor passes the bytes to the proxy, and steps 4 to 6 are the same.

## Previews

A preview shows a web page from a workload in the browser. That page is code that nobody has checked. The browser must keep it away from the dashboard, and from other previews.

A part of `afakt server`, the **preview proxy**, answers for all previews, on a port of its own. The setting for it is going to be `server.preview_address` (planned). On the internet, a gateway in front can handle HTTPS for `*.preview.example.com` and pass everything on. It doesn't replace the checks, which stay in the server.

The preview proxy is Go's [`ReverseProxy`](https://pkg.go.dev/net/http/httputil#ReverseProxy). Instead of a TCP connection, it opens a tunnel to the port.

### Address

**Each published port has a host name of its own,** which afakt never uses again (proposed):

| Server | Address |
| --- | --- |
| On the internet | `https://PORT-ID.preview.example.com` |
| On the same computer | `http://PORT-ID.preview.localhost:SERVERPORT` |

- **`ID` is 80 random bits in 16 characters.** It makes the name unique. It isn't a secret, because the server checks each request anyway.
- **The port is in front so that people can read it.**
- **`PORT-ID` is one label,** without a dot. A certificate for `*.preview.example.com` covers one level only.

**A name such as `PORT--WORKLOAD` would be easier to read, but not safe.** A browser keeps data for each host name, such as storage, cookies, and a cache. It also keeps service workers, which are programs that can answer later requests. If the next program on port 5173 got the same name, the old one's service worker could read its traffic. In a test, a service worker still answered after the server had withdrawn the page behind it. A new name had no such problem.

**If a browser doesn't open `*.preview.localhost`,** local previews use `127.0.0.1` with a port for each. Their stored data stays separate, but they share their cookies. The dashboard is on `localhost`, so its cookie isn't among them.

### Opening a preview

The address alone doesn't open anything. For each request, the server needs to know who's asking. But a preview must not get the dashboard's cookie. For that reason, the dashboard passes on a code that works once:

1. The person opens the preview in the dashboard, which calls `POST /api/v1/published-ports/ID/handoffs`.
2. The server checks the dashboard's session and the rules, writes an audit record, and returns a code. It's valid for 30 seconds, and only for this preview's host and this session of the dashboard. The server only stores its hash.
3. In the body of a form, the dashboard sends the code to `/_afakt/enter` on the preview's host. The form opens a new tab, with `noopener noreferrer`. The code never appears in an address, in the browser's history, in a `Referer` header, or in a log. The dashboard's content security policy has to name the previews' hosts under `form-action` for that.
4. The server exchanges it for a cookie that's valid for this host only, and answers `303` to `/`. The cookie is `__Host-afakt-pv`, with `Secure`, `HttpOnly`, `SameSite=Lax`, and `Path=/`. With `Strict`, the browser wouldn't send it on the redirect that follows a form from another site.
5. From then on, the server checks each request: the cookie, and whether this person may open the published port. That includes images, scripts, and WebSockets. It remembers the answer for up to 30 seconds.

**Someone who opens the address directly,** from a bookmark or a chat, goes to the dashboard first, at `/previews/enter?to=HOST/PATH`. The `to` grants nothing. After signing in, they come back with a code. A person who's signed in already doesn't notice the detour.

### Preview sessions

- **The cookie only has a random ID.** The session is in the server's database, so it survives a restart of the server.
- **It belongs to one person, one published port, and one session of the dashboard.**
- **It lasts up to 12 hours.** It ends earlier if the person signs out of the dashboard or loses access, or if the published port or the share ends.
- **The server closes open streams at once** in these cases. It doesn't wait until the 30 seconds are over. In tests, that took a few milliseconds.
- **A script can send an afakt token** in the `Authorization` header. The server removes it before the request goes to the workload.
- **Previews need a server with authentication.** While that's turned off, the server doesn't open the port for previews (proposed).

### Separation in the browser

| Between | What separates them |
| --- | --- |
| Preview and dashboard | Different hosts. The dashboard's cookie starts with `__Host-`, so a preview can't read, set, or replace it. The API refuses requests from a preview's page |
| Preview and afakt's cookie for it | `HttpOnly`, and the `__Host-` name. The server removes the cookie on the way to the program |
| Stored data and service workers of two previews | Different hosts, which are never used again |
| Requests from one preview to another | The server refuses them, as described below. `SameSite` doesn't help, because all previews are under one domain |
| Cookies of two previews | Nothing. A page can set a cookie for `preview.example.com` and every host under it. It can't change afakt's own cookie, but it can confuse another program |

**The API doesn't rely on the cookie alone** (proposed). It refuses a request with a preview in `Origin`, one with `Sec-Fetch-Site: same-site`, and one whose `Host` isn't a name from its configuration. It does that without authentication too. A page in a preview could otherwise call the API through the browser of the person who looks at it.

**A deployment can give previews a domain of their own.** The browser then treats them as another site than the dashboard. If that domain is also on the [Public Suffix List](https://publicsuffix.org/), each preview is a site of its own, and the last gap in the table closes.

### Requests that the server allows

**Browsers say where a request comes from,** in [`Sec-Fetch-Site`](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Sec-Fetch-Site) and related headers. The server allows:

- requests from the preview's own page, and those that a person starts by typing an address (`same-origin` and `none`), with any method,
- links from other sites, if they open a whole page (`navigate` and `document`) with `GET` or `HEAD`,
- requests from another preview of the same workload, by their `Origin`, so that a page can call its own API on a second port,
- `POST` to `/_afakt/enter` and `/_afakt/share`, which the server answers itself.

All others get `403`, before anything reaches the guest. Without the second rule's limits, one preview could send a form to another one with the person's session. A page that tries to show the preview in a frame gets `403` too. For the editor, the third kind isn't allowed either.

### Changes to requests

| Part of a request | What the server does |
| --- | --- |
| `Host` | Sends `localhost:PORT`, because development servers such as Vite and Next.js refuse other names by default. `host: preserve` turns that off |
| `X-Forwarded-Host`, `X-Forwarded-Proto`, `X-Forwarded-For`, `Forwarded` | Adds them, with the real values |
| `Origin` | Changes it to `http://localhost:PORT`, if it's the preview's own. Any other stays |
| Cookies and `Authorization` of the program | Passes them on. Without them, no program with a sign-in would work |
| Cookies and tokens of afakt, `Proxy-Authorization`, `x-afakt-*` | Removes them |

| Part of an answer | What the server does |
| --- | --- |
| `Set-Cookie` | Drops it if it has a `Domain`, or a name that afakt uses |
| `Location` with `localhost:PORT` | Changes it to the preview's address |
| The body | Passes it on at once. The server doesn't store or compress it |

Paths under `/_afakt/` belong to the server. The program never sees a request for them.

### Browser features

| Feature | Behavior |
| --- | --- |
| WebSocket | Works. The server opens it with HTTP/1.1 at the program, also if the browser uses [HTTP/2](https://www.rfc-editor.org/rfc/rfc8441) for it |
| Live reload | Works without a change to the program, because the page connects to its own host. A project that sets a fixed host or port for it, such as `server.hmr.clientPort` in Vite, has to remove that. When the program stops, the server closes the WebSocket, and the page loads again once the program is back |
| Server-sent events, streams, long polls | Work, because nothing on the path waits for more data. An open answer has no time limit, only the one for idle connections |
| Large uploads | The server passes them on as they arrive. If the program reads slowly, the browser sends slowly |
| Parallel requests | On the same computer, the server speaks HTTP/1.1, and a browser opens 6 connections to a host at most. Each preview has its own 6 |
| Service workers | Work. When a published port ends, the server answers `410` with [`Clear-Site-Data`](https://developer.mozilla.org/en-US/docs/Web/HTTP/Reference/Headers/Clear-Site-Data)`: "cache", "storage"`. A service worker can still show pages that it has stored, but it can't reach the program |
| Messages between windows, with `postMessage` | Previews open in a tab with `noopener`, and the dashboard sends `Cross-Origin-Opener-Policy: same-origin`. Neither listens to the other |
| Frames | Don't work, as described above. If the dashboard shows previews in a frame one day, it has to check the origin of each message and never act on one |

### Pages from afakt

When there's nothing to show from the program, the server answers with a page of its own. It never contains anything from the workload.

| Page | When | Behavior |
| --- | --- | --- |
| Not listening | The state is `waiting` | Tries again every 2 seconds. If the workload is `exited`, the page says so and doesn't try again |
| Reconnecting | The supervisor connection is down | Tries again |
| Disabled | Another program has the port | Asks the owner to confirm it |
| Quarantined | The workload is in quarantine | `503`, and doesn't try again |
| Ended | The published port or the workload is gone | `410`, forever |

## Editor

`afakt workload editor WORKLOAD` opens an editor for the files of the workload in the browser. It's [code-server](https://github.com/coder/code-server), a version of Visual Studio Code (VS Code) that runs on a server. This whole section is proposed.

| Command | Route | Permission |
| --- | --- | --- |
| `afakt workload editor WORKLOAD` starts it, or uses the one that runs, and opens the browser. `--no-open` only prints the address | `POST /api/v1/workloads/ID/editor` | `workloads.editor.start` |
| `afakt workload editor WORKLOAD --stop` | `POST /api/v1/workloads/ID/editor/stop` | `workloads.editor.stop` |
| Opening it in the browser | `POST /api/v1/published-ports/ID/handoffs` | The rule `open`, with `via` set to `editor` |

**An editor can change files and run commands,** so starting one has a permission of its own. By default, only the owner has it.

### Container of the editor

The editor runs in a container of its own, with the name `editor`. afakt adds it on request, with the calls `container.create` and `container.start` to the guest agent, and ends it with `container.stop` (proposed). On this container, `container.stop` also ends the terminals that the editor opened in the workload's container (proposed).

| | Own container | In a container of the workload |
| --- | --- | --- |
| Images of the workload | Any | Only those with `glibc` and Node.js. Alpine and minimal images don't work |
| Its files, its end, its updates | Separate from the workload | Mixed with the agent's files. The editor counts as one of the 16 tasks |
| Language servers, such as for Go | Run in the editor's container, without the tools of the workload | Have the workload's tools |

- **Image.** afakt builds it on its own [Ubuntu base image](container-images.md#base-images), with a fixed version of code-server, 4.151.0 at first. The build checks the package's SHA-256. The host attaches the image as a disk. code-server's own image isn't usable, because it contains a `setuid` program and listens on all addresses.
- **User.** The run user, 1000, so that saved files have the same owner as the agent's.
- **Files.** `/workspace` and `/output` are writable, and `/input` and `/context` are read-only. Its home folder is `/home/editor` on the scratch disk. It stays when the editor stops, until the workload terminates. The root filesystem is read-only. The container has no access to the logs of tasks or Docker's socket.
- **Network.** The workload's own, so downloads of extensions follow the [network policies](network-policies.md).
- **Socket.** code-server doesn't open a port. It listens on a Unix socket, `/.afakt/editor/code-server.sock`, with mode 0600. Only this container mounts the folder, which is `/run/afakt/editor/ID/` in the guest. Its [`/.afakt`](container-filesystem.md#paths) is read-only like any other, and has an empty folder `editor` as the place for this mount. In step 5 of the [path](#path-of-a-connection), the guest agent connects to this socket. `openPort` only knows port numbers so far, and needs a way to say that.
- **Options.** `--auth none`, `--disable-proxy`, `--disable-telemetry`, and `--disable-update-check`. Without `--disable-proxy`, code-server's path `/proxy/PORT` would lead to every port in the workload, past the published ports. In a test, it returned `403` with the option. afakt's image also leaves out the Copilot runtime that code-server starts by itself.
- **Workspace trust stays on.** VS Code asks before it runs settings from a folder, and agents can write to `.vscode/`.

**`--auth none` is safe here.** Nothing else in the workload can reach the socket, and each request from a browser has passed afakt's checks. A password would be in a file in the guest, where every program of the workload could read it.

**License.** code-server has the MIT license. Microsoft doesn't allow its marketplace and some of its extensions with it, so the editor uses [Open VSX](https://open-vsx.org/). The image's list of software has its license notices.

### Terminals

A terminal in the editor should open in the workload's container, where the tools are. VS Code can use any program as its terminal, and doesn't need an extension for that. The editor's machine settings have `/.afakt/bin/afakt-term` in `terminal.integrated.profiles.linux`, and select it with `defaultProfile.linux` and `automationProfile.linux`. The last one is for tasks and debugging. In a test, these settings won over those of the person and of the folder.

1. `afakt-term` connects to `/.afakt/term.sock`, where the guest agent listens for this editor. It sends the size of the terminal and the working folder.
2. The guest agent asks the host with `openTerminal`, which has `editor_id`, `dir`, and `tty_size`. The `editor_id` is the ID that the guest agent made for this start of the editor's container (proposed). The proxy passes that to the server.
3. The server treats it as an ordinary [`exec`](command-execution.md). The editor has to be running. The person who started it still needs `workloads.editor.start`, and `workloads.exec-busy` during a launch. The audit record has `via: editor`.
4. The server sends the `exec`, and the guest agent connects its terminal to `afakt-term`.
5. When the terminal closes, the guest agent sends `HUP`, and `KILL` after 5 seconds. `container.stop` on the editor's container does that for all of its terminals (proposed). Closed tabs would otherwise use up the 16 tasks.

If the server refuses, `afakt-term` prints the reason, such as `workload-busy`, and exits with 125.

- **`openTerminal` would be the only request from the guest that starts something on the host.** The guest picks the moment. The right comes from the permission to start the editor, and only the socket of a running editor can ask. The record can't prove that a person typed the command, which is why it says `via: editor`.
- **It isn't a boundary.** In tests, New Terminal, shortcuts, shell tasks, and debugging used `afakt-term`. A person can still pick another terminal profile, such as `bash`, and get a shell in the editor's container. Tasks of the type `process`, extensions that name their own shell, Git hooks, and language servers run there too.
- **VS Code blocks each terminal until the person trusts the folder.**

### Address of the editor

- **Its host name comes from the workload:** `workload` and the ID, such as `workload01kd2y8m3zf5s9q7v4x6n0t1ab`. Only this workload's editor ever uses it, because IDs of workloads aren't used again. A restarted editor keeps its address.
- **The command opens a page of the dashboard,** `/previews/enter?to=HOST/`, and not the editor's address. The dashboard makes the code and sends it on, so no address has a credential in it.
- **Its domain has a setting of its own,** `editor_domain`, such as `editor.localhost` or `editor.example.com`. A cookie that a preview sets for `preview.example.com` never reaches it that way. Only a domain that isn't under the same parent as the others separates it fully.
- **The checks are those of a preview:** the code, the cookie, and the rule for each request. The only difference is that a preview of the same workload can't send requests to the editor. An agent could otherwise control it with a page.
- **Fixed rules:** nobody can share an editor, a launch can't unpublish it, and opening it needs `workloads.editor.start`.

### End of the editor

- **After 30 minutes without an open stream,** afakt stops the container (a setting). The server counts the streams, and doesn't ask code-server. The next `afakt workload editor` starts it again at the same address.
- **When the last main container has ended,** the editor ends with the virtual machine. Without a command in the workload, an open editor counts as use, so afakt doesn't [stop](lifecycle.md#suspend-and-resume) the workload because of the time (proposed).
- **When the workload terminates,** the server first deletes the published port and closes its sessions. The container goes next, before the others. A quarantine disables the port like any other.
- **A launch doesn't stop it.** The editor isn't a launch, so the workload isn't `busy` because of it. During a launch, its traffic counts as the launch's, like that of every program in the workload.

## Sharing

| For | How people prove their identity | Longest time | Default |
| --- | --- | --- | --- |
| `signed-in`: people with an account | They sign in | 7 days | On |
| `external`: people with an email address | A link to that address, which works once. It makes them a guest user for this share only | 7 days | Off. Later |
| `public`: anyone with the link | Not at all | 24 hours | Off. Later. A rule has to allow each share |

A deployment can lower these times.

- **For the first two, anyone may know the link,** because it only has the preview's address. A person who opens it has to sign in first.
- **For a public share, the link has to contain a token.** It's in the part after `#`, as in `/_afakt/share#t=TOKEN`. Browsers don't send that part to servers, and leave it out of `Referer`. A page of afakt reads it and exchanges it for a cookie. The token is still in the browser's history, and in the chat where somebody pasted it. The short time limits the damage.

### End of a share

**Each share ends at some point,** and its owner can end it earlier. The server then does the following:

1. It takes the people out of `viewers` and `viewer_groups`.
2. It ends their preview sessions and closes their open streams at once.
3. It writes an audit record. It doesn't wait for that before the first two steps.

All shares of a published port end when somebody unpublishes it or the workload terminates. While the port is `disabled`, its shares don't work. If a person loses their account, or their place in a group, their sessions end within 30 seconds. If somebody takes away the access directly, they end at once.

### People outside the network

**To share with people outside the server's network,** a deployment needs a public address, or a tunnel service that the server connects to. On a private network, people can use the server's own address.

- **The service's tunnel only transports bytes. It never decides who gets in.** It ends at the server's port for previews, so afakt still checks each request.
- **The tunnel service can read the traffic,** because the encryption from the browser ends there.
- **The service has one tunnel for the deployment,** for `*.preview.example.com`. One for each preview would make every share wait for the service.
- **The service has to offer a certificate for the right level.** One for `*.example.com` doesn't cover `NAME.preview.example.com`.

Cloudflare Tunnel is the first candidate. WebSockets worked through it in a test on one computer, but the test in public didn't get that far. Tailscale Funnel didn't start inside the server on macOS.

## Agents and other programs in the workload

**A program in the same workload doesn't need any of this.** It connects to `localhost`. An agent that tests its page with a browser in the workload does the same. A browser in a container that Docker started uses the address of Docker's bridge, or a name that `docker run --add-host NAME:host-gateway` sets. Tests that start their own containers get random ports from Docker. They appear in the list of ports, but nobody publishes them without a request.

**An agent can't use the preview's address.** The server is on the built-in deny list, and the agent has no session. It never gets one.

Over MCP, afakt offers an agent three tools:

| Tool | What it does |
| --- | --- |
| `ports_list` | Shows the ports and published ports of its own workload. It can't change anything |
| `ports_publish` | Publishes a port of its own workload, for the owner only. The link appears in the dashboard and in the events of the launch |
| `ports_share` | Refused by default. A profile can turn it into a question to a person, who then shares the port under their own name |

The calls count as the launch's. The server finds out which launch it is, and the guest doesn't send a credential. The tools need `mcp.afakt.internal`, which stays closed until the API has authentication. See [Internal names](network-egress.md#internal-names).

### Other workloads

**Another workload can't connect,** as [Workload identity](identity.md) says. Later, tests in one workload could use an API server in another one (proposed):

1. Workload B connects to `NAME.port.afakt.internal`. That's an internal name, so it gets a virtual IP address and never a real one.
2. B's supervisor checks its rule `connect`, and the stream goes over B's supervisor connection.
3. The server checks the rule `open`, with B's launch as the one who asks, and `via` set to `service`.
4. The server connects the stream to a tunnel on A's supervisor connection. From there, it's a connection like any other.

Both sides have a say that way: B's rules can forbid the connection, and A's published port has to allow B. Each leaves an audit record.

### MCP servers

| Who uses which server | Path |
| --- | --- |
| An agent uses afakt's tools | `mcp.afakt.internal` |
| A person's program outside uses a server that an agent builds | `afakt workload port forward`, or the preview's address with an afakt token. Such a program can't do the sign-in of a preview |
| An agent in one workload uses a server in another one (later) | The server's MCP gateway, with a published port of the kind `mcp`. The gateway knows the launch, and checks each call of a tool. A direct connection couldn't do that |

## Decisions and records

[Network policies](network-policies.md) has the rules, their types, and the defaults. The server checks them at these points:

| Rule | Who can ask | When |
| --- | --- | --- |
| `publish`, `unpublish` | A person, or a launch for its own workload | When the request arrives at the API |
| `open` | A person. Later, also another workload | When the server makes a code, when a session starts, and for each new connection. The answer is valid for 30 seconds in a session |
| `share` | A person. A launch can only ask one | When the request arrives at the API |

**Some checks are in the code,** and come before the rules:

- Nothing opens while the workload is in quarantine or terminated, or the published port is `disabled`.
- There's no public share unless the deployment allows them.
- Each share has an end.
- A preview's host name never belongs to another one.

**When something changes,** such as a rule, a share, or a person's access, the server checks `open` again for each open stream. It closes those that aren't allowed anymore, on its own side first. The proxy closes the guest's side when the new revision arrives at the supervisor. The order matters, because a guest could keep its side open.

### Audit

| Record | Written | Without it |
| --- | --- | --- |
| A port gets published, or a person confirms it | Before the change | It fails |
| A published port follows a restart, gets disabled, or gets deleted | Before the change | It happens anyway |
| A share starts | Before the change | It fails |
| A share ends | At the time | It ends anyway |
| A preview session starts | Before the server sets the cookie | It fails |
| A preview session ends | At the time | It ends anyway |
| A connection opens | Before the first byte | It fails |
| A connection closes | At its end | It closes anyway |
| A refusal | After the decision | It's refused anyway |

**A missing record can stop a grant, and never a refusal or an end.** A full disk must not keep a preview open that somebody has closed.

**The record of a connection** has the person or launch, the published port, the generation, `via`, the decision with its policy IDs, and the versions of rules and data. At the end, it gets the bytes in both directions, the duration, and the reason. The supervisor also records what happened in the guest: connected, refused, timed out, or stale.

There's one record for each connection. Single HTTP requests only show up in telemetry, because a page can make thousands of them with the same rights.

## Limits

These numbers are a proposal:

| What | Limit | Over it |
| --- | --- | --- |
| Connections into a workload | 32 at a time. 8 of them are only for the owner | `429` with `Retry-After`. Open connections go on |
| New connections | 64 per second, with bursts of 128 | The same |
| Time to connect to the program | 1 second | `timeout` |
| Idle connection | 5 minutes without a byte in either direction. WebSockets that send pings don't count as idle | It closes |
| Unused connections that the server keeps for a preview | 4, for 30 seconds | They close |
| Upload in one request | 1 GiB. A setting | `413` |
| Bandwidth | A limit for each workload that nothing else shares. No number yet | It gets slower |

**They have their own part of the guest connection's streams.** A browser opens up to 6 connections for a page, one more for live reload, and the server keeps some unused ones. If they shared the streams of commands, a few tabs could block a signal. [VM control API](vm-control-api.md#streams) has the numbers for the whole guest connection: 144 streams, and a window of 9 MiB for the connection.

**On the supervisor connection, the windows for flow control grow with the distance.** With the 64 KiB of the guest connection, an upload to a host 20 milliseconds away would stop at about 3 MiB/s. Go's HTTP/2 client adjusts them up to a maximum, and the bandwidth limit covers the total.

## When something fails

| Failure | Connections | What a person sees |
| --- | --- | --- |
| The program restarts | Close | The [page](#pages-from-afakt) for `waiting`, and then the program again |
| Another program takes the port | Close | The published port is `disabled` |
| The worker restarts | Go on | Nothing |
| The server restarts | Close | The browser connects again. Published ports, shares, and sessions are in the database, so cookies stay valid |
| The supervisor connection breaks | Close. New ones fail at once | A page that tries again |
| The guest connection breaks | Close | The same page. When the guest agent is back, the proxy starts a new watch. A published port stays `live` if its program is still there. Otherwise, it's `waiting` or `disabled` |
| The supervisor or the proxy crashes | Close | The workload is `lost`, and the preview returns `410` |
| The workload terminates | Close | `410`, forever. A new workload has new published ports |
| Too many connections | Go on | `429` for new ones |

### Quarantine

**The server doesn't wait for the host.** It has the record of the quarantine and opens all connections, so it can close them by itself:

1. It writes the quarantine to the workload's record.
2. It disables all published ports of the workload. From here on, nothing opens anymore, even before the supervisor knows.
3. It closes all open streams. A WebSocket gets the close code 1001 or 1011, and a port forward ends as if the program had closed it.
4. It ends all preview sessions and disables all shares. The shares stay in the database, but nobody can use them.
5. It writes the audit records. No step waits for one.

Viewers get the page with `503`. A page with live reload that tries to connect again gets the same answer, and stops. [Containment](containment.md#quarantine) has the steps on the host.

**Nothing opens again by itself.** If the workload ends, the next one has new published ports with new addresses. If an operator [lifts the quarantine](containment.md#lift-a-quarantine), the owner has to confirm each published port, and share it again.

### Egress block

**An [egress block](containment.md#egress-block) only disables `external` and `public` shares** (proposed). People outside shouldn't look at a workload that may be out of control. The owner's previews and port forwards go on, so that they can find out what's wrong. When the block ends, the shares work again, because nobody revoked them.

## Tests that have to pass

- **Ports:** a program that only listens on `::1`, one that only listens on `127.0.0.1` in a container that Docker started, a port that Docker publishes, and random ports from a test's own containers.
- **Changes:** a restart of a development server, another program on the same port, and two programs with the same path. `openPort` with an old generation gets `stale_listener`.
- **Load:** a real browser with development servers, and 48 connections at once. Meanwhile, commands and signals stay fast.
- **Closing:** unpublish, the end of a share, and a quarantine, each with an open WebSocket, an open event stream, and a port forward. Measure the time until the browser and the program notice. Do it also while a connection is opening, and with a second person whose access stays.
- **A broken supervisor connection:** after 5 minutes without a revision, the supervisor refuses connections.
- **One direction ends:** a client that has finished sending still gets its answer, and the place is free afterwards.
- **Browser:** a cookie from one preview for the shared domain, a service worker after the end of its preview, and the code in a form with a `Lax` cookie.
- **Requests between sites:** a form from one preview to another, a preview in a frame, a call from a preview to the API, and a call from a preview to the editor. All get `403`.
- **Headers:** no cookie or token of afakt reaches the program, and those of the program do.
- **Local names:** `*.preview.localhost` and `Secure` cookies without HTTPS, in Chrome, Firefox, and Safari on each system.
- **The guest:** a tunnel with an ID that nobody sent, and a guest that never answers.
- **The editor:** no TCP port, `403` for `/proxy/PORT`, and `openTerminal` without a running editor gets refused.

## In the first iteration

**A workload has no network, and its ports aren't available outside.** [No network](../../security/guarantees/no-network.md) covers this direction too. The guest has [calls for ports](https://github.com/tbhb-dev/afakt/blob/0015d668a4081a6858dc1e673bd536e07dc4093a/internal/guest/rpc/ports.go), which compare `/proc/net/tcp` every 100 milliseconds and only connect over IPv4. No command opens a port with them yet. The server's port for previews [answers `404`](https://github.com/tbhb-dev/afakt/blob/0015d668a4081a6858dc1e673bd536e07dc4093a/internal/bootstrap/server/run.go#L136-L141).

The parts come in this order:

1. The list of ports, and `port forward`. With `--local`, both work without a server. There's no BPF program yet.
2. Previews, `ports_publish`, and sharing with signed-in people, after the server's API has authentication. The editor needs previews.
3. `external` and `public` shares, UDP, other workloads, and MCP servers in workloads.

## Open questions

- **Do previews work before the API has authentication?** Recommendation: no. A person can use `port forward` until then. The code in a preview could otherwise call an API that lets everybody in.
- **What happens when another program takes a published port?** Recommendation: disable the published port, as this page describes. The other option is a new address after each restart.
- **May an agent publish a port without asking?** Recommendation: yes, for the owner only.
- **Does the editor get a container of its own?** Recommendation: yes. The alternative is to run it as a task in the workload's container. Terminals, tasks, and language servers would then have the workload's tools, and `openTerminal` wouldn't be necessary. Starting the editor would count as permission for everything that it runs, without a record for each command. It would also need access to `/dev/pts`, which other tasks don't have.
- **May the editor ask the host for a terminal?** Recommendation: yes, if it has its own container, as the only exception to the rule that a guest can't start anything on the host. The server decides and writes the record before the terminal starts. The other choice is no: the editor runs in the workload's container, and no request from a guest starts anything. A check of terminals doesn't limit what the editor's tasks and extensions run, so the exception gains little. Starting the editor would then need the same permission as `exec`, and `workloads.exec-busy` during a launch. The call and the kind `editor` stay out of the schemas until this is settled.
- **How do language servers in the editor get the workload's tools?** Recommendation: not at first. Tasks and debugging go through `afakt-term`. Nobody has tested debugging between two containers yet.
- **Can previews of different people share a domain?** They could set cookies for each other. Recommendation: accept that while afakt runs for one person. Before more people use a server, give previews a domain on the Public Suffix List. Renaming the programs' cookies in the proxy would break pages that read them.
- **Do all browsers open `*.preview.localhost`?** On a Mac, Chromium, Firefox, and Safari did in a test, and sent a `Secure` cookie without HTTPS. Recommendation: use it, and test the `__Host-` cookie, Linux, and Windows before relying on it.
- **Are 32 connections enough?** In tests with an earlier form of the two connections, a page used 6 at most, and commands stayed fast with all 32 in use. An idle connection took about 200 KiB of memory. Recommendation: repeat that with the final ones, live reload, and a large upload before fixing the numbers.
- **What happens with a request without `Sec-Fetch` headers?** Recommendation: refuse it, unless it has an afakt token. Current browsers send the headers, and scripts have a token.
- **Which tunnel service comes first?** Recommendation: start with Cloudflare Tunnel, after a test in public with WebSockets, paths, and the end of a share.
- **Do `external` and `public` shares come at all?** Recommendation: yes, but later, and turned off by default.
- **Can the dashboard show a preview in a frame?** Recommendation: a new tab at first. A frame needs exceptions on both sides, and tests against pages that trick a person into a click.
- **Does UDP come?** Recommendation: later, for port forwards and other workloads. No browser needs it.
- **Can one workload use a port of another one?** Recommendation: not now. It would need a rule on both sides, and the traffic would go through the server.
