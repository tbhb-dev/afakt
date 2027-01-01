---
type: Architecture
title: VM control API
description: The connection between the host and the guest, its calls, streams, and limits, and what happens when it breaks.
x-afakt-id: 01mag7azsmemf9na0m4q3jzm1v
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
sidebar: {order: 11}
x-afakt-paths:
  - api/guest/v1/
  - internal/guest/agent/
  - internal/guest/hostconn/
  - internal/guest/patch/
  - internal/adapter/inbound/guestconn/
  - internal/adapter/supervisor/attach.go
  - internal/adapter/supervisor/commands.go
  - internal/adapter/supervisor/failures.go
  - internal/adapter/supervisor/guest.go
  - internal/adapter/supervisor/port.go
  - internal/adapter/supervisor/save.go
  - internal/support/guestconn/
  - internal/support/wire/
  - internal/support/wirecheck/
  - internal/httpapi/guest/
  - internal/modules/workloads/internal/adapters/supervisor/port.go
  - internal/modules/workloads/internal/adapters/supervisor/session.go
  - internal/modules/workloads/internal/guest/agent/
  - internal/modules/workloads/internal/guest/patch/
x-afakt-relations:
  describes:
    - ../../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-no-time-limit.yaml
    - ../../../../../../requirements/supervisor/bounded-data-memory.yaml
    - ../../../../../../requirements/supervisor/clock-after-sleep.yaml
    - ../../../../../../requirements/supervisor/connection-comes-back.yaml
    - ../../../../../../requirements/supervisor/cut-input.yaml
    - ../../../../../../requirements/supervisor/exec-disconnect.yaml
    - ../../../../../../requirements/worker/files-of-this-launch.yaml
    - ../../../../../../requirements/workload/lost-exit-status.yaml
    - ../../../../../../constraints/http2-client-starts.yaml
    - ../../security/controls/guest-message-limits.md
    - ../../security/controls/one-connection-per-boot.md
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# VM control API

One connection joins the host and its guest. Over it, the host sends requests to mount disks and create containers. It can also tell the guest to run a command or shut down. In return, the guest sends answers and output as well as news, such as the end of a container. All network traffic of the workload goes over this connection. This page defines the contract.

On the host, the [workload proxy](supervision.md) speaks it, and inside the virtual machine, the guest agent does. A second kind of guest or host has to follow every part of the contract as written.

The contract for that connection follows these principles:

- **A guest can be hostile.** Whatever it sends, the host may at worst close the connection. For that reason, everything from the guest has a size limit, a time limit, and a schema.
- **Dialing is the guest's job.** It never listens. The host opens nothing in the guest, so nothing in the guest waits for an attacker.
- **A break in the connection can happen at any time,** and work in the guest goes on. Each side can find out what happened and continue.

[Workload model](model.md) defines the terms. The *guest-proxy connection* is what this page describes. A *call* is one request with its answer, and a *tunnel* is a stream of its own for bytes.

A local workload on `main` has no proxy yet. There, the connection ends at the supervisor, as the [guest-supervisor connection](../../../terms/guest-supervisor-connection.md).

![The guest agent opens one HTTP/2 connection to the workload proxy, the guest-proxy connection. It has one hello, one control stream with calls, answers, and notifications, one stream for each connection to a task, one for each port connection, one for each archive or file, and one for each connection to the network.](./vm-control-api.d2)

## Connection

| Layer | Choice | Reason |
| --- | --- | --- |
| Socket | [vsock](https://man7.org/linux/man-pages/man7/vsock.7.html), to context ID 2 and port 29173. On Windows, a [Hyper-V socket](https://learn.microsoft.com/en-us/windows-server/virtualization/hyper-v/make-integration-service) | It works without a network device |
| Encryption | Transport Layer Security (TLS) 1.3 with the [protocol name](https://www.rfc-editor.org/rfc/rfc7301) `h2`, without session tickets | The guest's check of its host depends on it, and it hides the traffic from other processes on the host |
| Streams | [HTTP/2](https://www.rfc-editor.org/rfc/rfc9113). The guest is the client | Go's standard library supports concurrent streams with flow control on one connection |
| Calls | [JSON-RPC 2.0](https://www.jsonrpc.org/specification) on one long `POST` | Requests in both directions, with a small and well-known format |
| Bytes | One long `POST` for each tunnel | A slow reader only stops its own stream |

**Every long stream is a plain `POST`** with concurrent request and response bodies. Go's `net/http` can do that on both ends. It refuses the `:protocol` header that WebSocket over HTTP/2 needs, so afakt uses plain HTTP/2 through the standard library, without WebSocket. The [proxy's connection to the server](#from-the-guest-to-the-server) works the same way.

### Setup

| Step | What happens | Time limit |
| --- | --- | --- |
| 1 | The guest agent dials every 100 ms until the host answers | 30 s from the boot, see [Supervision](supervision.md) |
| 2 | TLS. The host shows the certificate of its workload, and the guest [checks it](../../../rfcs/0023-spiffe-identities/authority.md#the-guests-check) | 4 s |
| 3 | HTTP/2 starts after the handshake. The guest sends `POST /v1/hello` | 2 s from the end of the handshake to the end of the body |
| 4 | The host answers `200`. The guest opens `POST /v1/control`, the control stream. Once the host has accepted it, the guest stops its [watchdog](supervision.md#unresponsive-guest), a timer of 30 s | |
| 5 | The host sends `syncClock` as its first call, then all others | 1 s default. At startup the call sets `timeout_ms` to 5,000 and the host waits 6 s, within the 20 s boot budget |

- **The key exchange stays at Go's default,** which includes the hybrid [X25519MLKEM768](https://pkg.go.dev/crypto/tls#X25519MLKEM768). It also holds against a later attack with a quantum computer. A test checks that each guest-proxy connection has it, and that the host refuses a guest without it.
- **Each new socket gets a goroutine of its own** on the host, through step 2. A guest that connects and then says nothing doesn't delay the next connection. The host answers one handshake at a time, and the first one that completes is the only one of the boot.
- **The guest accepts one identity,** that of its workload, from the server's authority, whose certificates are in its boot files. It doesn't show a certificate or need a secret for this connection. The host knows the virtual machine from its socket, and [doesn't learn which program in the guest has connected](../../../rfcs/0023-spiffe-identities/security.md#the-guests-connection). It takes one sign-in from that machine for each boot.
- **Without the right certificate, the guest's HTTP/2 server never starts.** A handshake that breaks off closes this socket. One that stalls delays the next one until its time limit.
- **`Authorization` headers have no effect** on the guest-proxy connection.
- **A guest has one session.** When a new connection has completed its hello, the host closes every other one from the same guest with `GOAWAY`, before the new one does anything. This stops once a control stream has opened: that session is then the only one that the host serves, and it closes every other connection.
- **Streams may open only after the hello.**
- **The control stream is one `POST`.** A second one, or another HTTP method on that path, ends the session.

**The present `afakt` programs differ,** until the new ones [replace them](../../../rfcs/0018-module-layout/index.md). Each end shows a certificate, as [workload identity](identity.md#from-the-guest-to-the-host) describes.

### Hello

`POST /v1/hello` has a JSON body in both directions.

From the guest:

| Field | Type | Meaning |
| --- | --- | --- |
| `guest_build` | String, up to 128 | The build of the guest agent. It has to be the host's own build (proposed). See [Versions](#versions) |
| `boot_id` | 22 characters, base64url | The kernel's `/proc/sys/kernel/random/boot_id` as 16 bytes. It stays the same until the next boot, even when the guest agent restarts |
| `agent_starts` | Integer from 1 | How often the guest agent has started in this boot (proposed). When it goes up, the guest no longer remembers earlier calls |
| `session_seq` | Integer from 1 | The number of the session in this boot. It goes up with each new connection. The guest agent keeps it in a file, so that it goes on after a restart of the guest agent (proposed) |

From the host:

| Field | Type | Meaning |
| --- | --- | --- |
| `max_calls` | 1 to 16 | Limit on concurrent calls from the host |
| `workload_id` | String, up to 128 | Only for the guest's logs, never for permissions |

| Status | Meaning |
| --- | --- |
| `200` | The session is open |
| `400` | The body doesn't fit the schema |
| `409` | This connection had its hello already |
| `426` | The builds don't match. The body has the host's build. The guest writes both to its console and powers off |

The host checks the whole hello before it uses any part of it. An unknown path gets `404`.

## Control stream

Each message on the control stream is a length of 4 bytes, big-endian, followed by one JSON object in UTF-8. The limit is 64 KiB, and a length of 0 is an error. The object is a request, an answer, or a notification of JSON-RPC 2.0:

```json
{"jsonrpc": "2.0", "id": "c_01JFQ3K6Y8T2M4N6P8R0S2V4W6", "method": "exec",
 "params": {"_meta": {"timeout_ms": 10000}, "id": "workload_exec_01jfq3k6y8t2m4n6p8r0s2v4w6",
            "command": {"args": ["make", "test"]},
            "tunnel": {"id": "t_01JFQ3K7A1B2C3D4E5F6G7H8J9", "input_id": "t_01JFQ3K7K2M3N4P5Q6R7S8T9V0", "offset": 0}}}
{"jsonrpc": "2.0", "id": "c_01JFQ3K6Y8T2M4N6P8R0S2V4W6",
 "result": {"exec_id": "workload_exec_01jfq3k6y8t2m4n6p8r0s2v4w6", "started": true}}
{"jsonrpc": "2.0", "method": "taskExited",
 "params": {"task_id": "workload_exec_01jfq3k6y8t2m4n6p8r0s2v4w6", "code": 0}}
```

- **IDs are strings:** `c_` and a [ULID](https://github.com/ulid/spec), unique in the workload. The contract reserves `g_` for requests from the guest. There aren't any. The guest doesn't answer a request with a numeric, `null`, or otherwise wrong `id` (proposed), because an error needs a valid one. The host's call waits until its time runs out.
- **`jsonrpc` is always `"2.0"`.** A method's name has up to 64 characters. It has letters only, with at most one dot, and may start with `$/`. Each part starts with a lowercase letter.
- **`params` is always there and always an object,** even an empty one. Batches aren't valid.
- **An answer has either `result` or `error`.**
- **Answers come in any order.** Notifications about one task come in the order of the events.
- **Names in the JSON** use `snake_case`.
- **Each connection has one control stream.** When it ends, for whatever reason, the session is over. The guest closes the connection and dials again. A second way to recover would only be more code.

`_meta` can be in the `params` of each request:

| Field | Type | Meaning |
| --- | --- | --- |
| `timeout_ms` | 0 to 3,600,000 | The time for this call, from its arrival. 0 or a missing value means the default of the method, if it has one |
| `traceparent`, `tracestate` | Up to 55 and 512 characters | The trace that the call belongs to, as in [W3C Trace Context](https://www.w3.org/TR/trace-context/) |

### Cancel and time limits

- **`$/cancelRequest {"id": "c_…"}`** cancels an `exec`, a [`workspace.checkout`](#workspacecheckout), or a [`workspaceDiff`](#workspacediff) that the host sent. The host sends it when the caller has left and no answer has arrived. For an `exec`, the guest returns `-32800` with the reason `canceled` if it cancels the start, or returns the result if it has finished starting the command.
- **It doesn't detach anyone.** Open tunnels go on.
- **The guest never cancels anything,** because the host doesn't run calls for it. A `$/cancelRequest` from the guest ends the session.
- **The guest ends a call after `timeout_ms` or the method's default,** and answers `-32005`. A Git process gets `TERM` then, and `KILL` after 5 seconds.
- **The host waits 1 second longer** for methods with a default time limit. A guest that never answers can't keep those callers waiting.
- **`container.create`, `container.start`, `exec`, `attach`, and `signal` have no default** on either end. A guest that's paused for a long time can still finish them. The host stops waiting when the caller cancels, or when the session is over.
- **A value above the ceiling** of the method fails with `-32602`.

Of the calls that [exist so far](#in-the-first-iteration), the guest only cancels `exec`, `workspace.checkout`, and `workspaceDiff`:

| Call | What a cancel does |
| --- | --- |
| `exec` | The command doesn't start, or the guest kills its process group. This also holds if the guest's answer hasn't reached the host. If the command's first process has already ended when the cancel arrives, the guest skips the signal and any programs the command left in the background keep running |
| `workspace.checkout` | The checkout ends, and the guest refuses `container.start` from then on. It answers after it has stopped the checkout's processes |
| `workspaceDiff` | Git ends, and the guest deletes its temporary folder. Only then does it answer, with `canceled` |
| `signal` | The signal still arrives |
| `shutdown` | The save goes on, because a cancel mustn't cut it short |
| Any other | The call runs on, up to its time limit if it has one, and the host drops one late answer while the call's ID stays in the abandoned set |

If the guest stops reading, the call [occupies its slot](#sizes-and-rates) until the host writes the notice or the session ends.

### Errors

```json
{"jsonrpc": "2.0", "id": "c_01JFQ3K6Y8T2M4N6P8R0S2V4W6",
 "error": {"code": -32003, "message": "The workspace isn't ready.", "data": {"reason": "workspace_not_ready"}}}
```

In an error, the host acts on `code` and `data.reason`, and never on `message`, which has up to 2,048 characters for people. `reason` is always there, in `snake_case`, with up to 64 characters. The server and `afakt` show the same names with hyphens, such as `container-paused` for `container_paused`.

| Code | Meaning | Code | Meaning |
| --- | --- | --- | --- |
| `-32700` | Not valid JSON | `-32001` | Not found |
| `-32600` | Not a valid request | `-32002` | Exists already |
| `-32601` | Unknown method | `-32003` | The state doesn't allow it |
| `-32602` | Wrong parameters | `-32004` | At the limit |
| `-32603` | Internal error | `-32005` | Out of time |
| `-32800` | Canceled | `-32006` | Not available right now |

`-32800` comes from the [Language Server Protocol](https://microsoft.github.io/language-server-protocol/). Only reasons that belong to a method appear in its table.

One reason applies to any method: `too_many_calls` (`-32004`). The guest returns this error without running the call if the host has more than `max_calls` open.

**The host makes some errors itself,** when it has no usable answer from the guest:

| Reason | Code | When |
| --- | --- | --- |
| `transfer_mismatch` | `-32603` | The size or the digest of a transfer is wrong |
| `guest_rebooted` | `-32006` | The guest came back with another boot ID |
| `quarantined` | `-32006` | The workload is in quarantine |
| `unavailable` | `-32006` | The session broke, and the call can't go out again |
| `no_repository` | `-32003` | Someone calls `git.run`, and the server's record says that the [workspace has no repository](../workspaces/contents.md#the-kind-of-a-workspace). The call never goes to the guest |

## Methods

Calls go from the host to the guest, which sends the answers. After a break, the host may repeat a call according to the *Repeat* column. *By ID* means a repeat is only safe while the guest agent remembers the first call. Time limits appear as the default followed by the ceiling. *None* is a method without a default.

| Method | What it does | Repeat | Time |
| --- | --- | --- | --- |
| `health` | Checks guest agent health | Yes | 1 s, 5 s |
| `syncClock` | Sets the clock | Yes | 1 s, 5 s |
| `workspace.hydrate` | Mounts the disks and fills the workspace | Yes | 10 min, 1 h |
| `workspace.checkout` | Checks a commit of a Git bundle out in an empty workspace | Yes | 5 min, 1 h |
| `workspaceStatus` | Checks for file changes since the start | Yes | 10 min, 1 h |
| `workspaceDiff` | Sends the changes as a patch | Yes | 10 min, 1 h |
| `workspace.archive` | Sends the files of a workspace without a repository (proposed) | Yes | 10 min, 1 h |
| `workspace.export` | Sends a new workspace image. Builders only | Yes | 10 min, 1 h |
| `extractChanges` | Sends [the output](input-output.md) as an archive | Yes | 10 min, 1 h |
| `container.create` | Creates a container, and starts nothing | Yes | None, 1 h |
| `container.start` | Starts its first process | Yes | None, 60 s |
| `container.stop` | Ends its processes | Yes | Grace period and 10 s, 2 min |
| `container.remove` | Deletes it | Yes | 60 s, 10 min |
| `container.status` | Lists the containers and their states | Yes | 1 s, 5 s |
| `container.update` | Changes its limits | Yes | 1 s, 5 s |
| `container.pause`, `container.unpause` | Freezes and thaws it | Yes | 1 s, 5 s |
| `exec` | Starts a command | Yes | None, 60 s |
| `debug` | Starts a debug container | Yes | 10 s, 60 s |
| `attach` | Opens another tunnel to a task | Yes | None, 5 s |
| `confirmOutput` | Says how much output the host has stored | Yes | 1 s, 5 s |
| `signal` | Sends a signal to a task | Yes, it arrives again | None, 5 s |
| `top` | Lists the processes of a container | Yes | 1 s, 5 s |
| `openPort` | Connects to a port in the guest | No | 1 s, 5 s |
| `watchPorts`, `unwatchPorts` | Reports open ports | Yes | 1 s, 5 s |
| `fs.stat`, `fs.list`, `fs.glob`, `fs.grep`, `fs.read` | Read files | Yes | See [Files](#files-and-repository-operations) |
| `fs.write`, `fs.replace`, `fs.move`, `fs.delete`, `fs.mkdir`, `fs.link` | Change files | By ID | See [Files](#files-and-repository-operations) |
| `fs.watch`, `fs.unwatch` | Report changed files | Yes | See [Files](#files-and-repository-operations) |
| `git.run` | Runs one Git operation | Reading: yes. Else by ID | 10 min, 1 h |
| `shutdown` | Ends everything and saves the disks | Yes | Grace period and 10 s |

The `container.*`, `fs.*`, and `git.*` groups, `top`, `confirmOutput`, `input.write`, `freeze`, and `thaw` are proposals. [Workspace](#workspace) describes the last three. The table leaves these three out, because their repeat rules and time limits aren't designed yet.

The guest sends **notifications,** which have no answer:

| Notification | Contents | When |
| --- | --- | --- |
| `workspace.hydrated` | The result of the hydration | Once for each `workspace.hydrate` |
| `container.exited` | How a container's first process ended | Once for each `container.start` |
| `taskExited` | How a task ended | Once for each command and debug container |
| `portChanged` | A port opened or closed | While a watch runs, up to 64 a second |
| `fs.changed` | A file changed | While a watch runs, up to 64 a second |

**The host has no method for the guest to call.** A request from the guest ends the session, because only a broken or hostile guest sends one ([C4](../../security/controls/one-kind-of-guest-request.md)). Where the guest needs something, it uses the network like any other program, and the [network rules](network-egress.md) apply. Only an editor in a container of its own would need one, and [Network ingress](network-ingress.md#open-questions) has that question.

**Nothing that the guest says allows an action on the host.** The guest can answer calls or leave them open. It can also make up its output. It can't start a command, open a port for somebody, or get a file from the host.

The names in the parameter tables below are complete, and an unknown one is an error. A request without one of these fails with `-32602`:

| Method | Required |
| --- | --- |
| `syncClock` | `now` |
| `workspace.hydrate` | `mode`, `devices`, `disks_version` |
| `workspace.checkout` | `id`, `format`, `commit`, `size`, `tunnel` |
| `extractChanges`, `workspace.archive`, `workspace.export` | `tunnel`, `limit` |
| `workspaceDiff` | `tunnel`, `from` |
| `exec` | `id`, `command` |
| `debug` | `id`, `image`, `digest` |
| `attach` | `task_id`, `tunnel` |
| `confirmOutput` | `task_id`, `offset` |
| `signal` | `signal` |
| `openPort` | `tunnel`, `port` |
| `unwatchPorts` | `watch_id` |
| `fs.stat` | `paths` |
| `fs.list`, `fs.glob`, `fs.grep` | `tunnel`, `limit`, and `path`, `patterns`, or `pattern` |
| `fs.read` | `paths`, `tunnel` |
| `fs.write` | `path`, `tunnel` |
| `fs.replace` | `path`, `old`, `new` |
| `fs.move` | `from`, `to` |
| `fs.delete` | `paths` |
| `fs.mkdir` | `path` |
| `fs.link` | `path`, `target` |
| `fs.watch` | `watch_id`, `path` |
| `fs.unwatch` | `watch_id` |

[Containers](#containers) and [Files and repository operations](#files-and-repository-operations) have the rules for `container.*` and `git.run`.

**`shutdown`** answers with `saved`, the names of the disks that the guest saved. On `main`, these are `workspace`, `home`, and `scratch`. Names for the other lasting disks aren't designed yet.

**In answers,** `shutdown` always has `saved`, `health` always has `uptime_ms`, `workspaceStatus` always has `changed`, `workspaceDiff` always has each of its fields, and `taskExited` always has `task_id` and `code`. Other fields in these messages are optional.

### Order

Some calls need another one first:

| Once this has happened | These calls work |
| --- | --- |
| The control stream has opened | `syncClock` as the first call. Then `health`, `workspace.hydrate`, `watchPorts`, `openPort`, and `shutdown` |
| `workspace.hydrate` has answered | `input.write` (proposed) before the first container, and `extractChanges` |
| `workspace.hydrated` has arrived | `workspaceStatus`, `workspaceDiff`, `workspace.archive`, `container.create`, `fs.*`, and `git.run`. In a builder, `workspace.export` |
| `container.create` has answered | `workspace.checkout`, once in each boot, and only before `container.start` |
| `container.start` has answered | `exec`, `debug`, and `top` for this container, until its first process ends |
| `shutdown` has answered | Nothing. The host ends the virtual machine |

A call before its prerequisite fails with `workspace_not_ready` or `container_not_running`. `workspaceDiff` also fails with `container_running` until the last container has ended.

**Until there's a hydration call, `workspaceDiff` and `workspace.archive` don't wait for `workspace.hydrated`.** The supervisor calls one of them after the last main container exits, on today's mounted workspace. If the workload spec has a `repository`, that's `workspaceDiff`, and otherwise `workspace.archive`. No other call has this exception. [The first part of workspaces](../workspaces/contents.md#the-patch-in-the-first-part) needs it, because nothing calls `workspace.hydrate` there.

### Who may call

Before passing on a request, the proxy checks where it comes from. Callers look the same to the guest.

| Methods | Caller |
| --- | --- |
| `syncClock`, `workspace.hydrate`, `workspace.checkout`, `container.*`, `confirmOutput`, `watchPorts`, `unwatchPorts` | The proxy itself |
| `health` | The proxy, and the worker |
| `workspace.export` | The worker, in a builder only |
| `workspaceStatus` | The worker |
| `workspace.archive` | The supervisor, at the end of an instance without a repository (proposed) |
| `workspaceDiff`, `extractChanges` | The supervisor, at the end of an instance (proposed). The worker, for the workload's `diff` |
| `exec`, `attach`, `signal` | The worker for its own steps. Others need `workloads.exec`, `workloads.execs.attach`, or `workloads.execs.signal` |
| `debug` | Whoever has `workloads.debug`, after the audit record |
| `openPort` | The server, for a port forward or a preview that it has allowed. The worker isn't involved, so it can restart meanwhile |
| `top` | Whoever may see the workload |
| `fs.*` that read | Whoever has `workspaces.files.read`. The worker too, to get files from `/mnt/workload/output` |
| `fs.*` that write | Whoever has `workspaces.files.write`. While a launcher [uses the workload alone](launchers.md#exclusive-use), also `workspaces.write-busy` |
| `git.run` | Whoever has `workspaces.git.read`, `workspaces.git.write`, or `workspaces.git.fetch`. The worker, for `format-patch`, and for `update-ref` after a push |
| `shutdown` | The supervisor, at the end of an instance |

The dotted names that start with `workloads` and `workspaces` are permissions on the server. [Command execution](command-execution.md) has the routes.

Before a launch, the worker gives the proxy the command of the launch, for `container.create`.

**An `exec` can't request root or turn Landlock off** (proposed), since its schema has no fields for these choices. afakt's own steps don't need either choice, because the guest agent takes them from outside the containers.

### Clock and health

- **`health`** takes `{}`, and returns `uptime_ms`, `containerd_ready`, and `addons_ready`, a list with the names of the add-ons whose check passes. It tests the guest agent from end to end. A missed answer leaves the session open. The supervisor waits five seconds between checks when the guest answers and backs off after silence.
- **`syncClock`** takes `now`, a time in the format of [RFC 3339](https://www.rfc-editor.org/rfc/rfc3339) with nanoseconds, and returns `{}`. The host samples the time before it sends the request. The call comes first in every session and can also run after a health answer when the elapsed wall and monotonic times differ by at least one second since the last sync. A failure is `settimeofday_failed` (`-32603`).

### Workspace

[The workspace volume](../workspaces/volume.md) says how a workspace gets its files, and it calls for other operations than `workspace.checkout` and `workspaceDiff`, which aren't designed yet. Workspace images, and so `workspace.export`, builders, and the mode and disks that they need, wait for the design of prebuilt workspaces.

**`workspace.hydrate`** runs once in each boot, before the first container. It mounts every disk of the instance by its role. It fills the workspace on the [first instance only](../workspaces/volume.md#the-first-instance-only): empty, from Git, or from the bundle of a folder. [Workspace contents](../workspaces/contents.md#hydration) says what hydration means, and how the workspace picks the mode. On a Mac, `afakt workload create --repo` doesn't use `workspace.hydrate`: it sends a Git bundle over `exec` and unpacks it in `/workspace`.

| Field | Type | Meaning |
| --- | --- | --- |
| `mode` | `fresh`, `empty`, `restart` | See below |
| `devices` | A list | The disks: `role`, `identity`, and `bytes` |
| `disks_version` | Integer from 0 | The value of the workload's [`disksVersion`](instances.md#counters) |
| `start_commit` | 40 to 64 hex digits | The commit to check out. For `fresh` |
| `start_ref` | String, up to 1,024 | The ref to fetch it from |
| `fetch_refs` | Up to 64 strings of 1,024 | More refs that the launch needs |
| `setup_timeout_ms` | Integer from 1 | The time for the repository's setup script |

A device's `role` is `scratch`, `workspace`, `home`, `volume`, `output`, or `input`. Its `identity`, up to 128 characters, is the serial number, the number on the controller, or the place on the USB controller. `bytes` is the exact size. [VM disks](vm-disks.md) has the checks.

| Mode | Instance | Steps |
| --- | --- | --- |
| `fresh` | The first, with a repository | Mount. Fetch `start_ref` and any `fetch_refs`. Check out. The fetch is an ordinary request of the guest. If an [entry of `credentials`](../../../rfcs/0009-credential-brokering/rules.md#git-volumes) covers it, the proxy adds the token |
| `empty` | The first, without a repository | Mount. Nothing else |
| `restart` (proposed) | A later one | Mount, and compare `disks_version` with the one on the disks. Keep the lasting disks without formatting them. Skip the fetch and the setup script |

No mode takes the bundle of a folder yet.

1. The guest checks the devices, mounts them, fetches, and checks out.
2. **Then it answers,** with `mounted` (the roles) and `disks_version`.
3. After the answer, it runs the setup script, if one is due, and checks that no file under Git's control changed.
4. It writes `hydrated.json`, with the `disks_version`, and the commits if there's a repository, and sends `workspace.hydrated`.

Without a repository, the guest only checks and mounts the disks in steps 1 to 3.

**The setup script waits for [prebuilt workspaces](../workspaces/volume.md#prebuilt-workspaces-later),** and so do step 3 and all fields with `setup` in their name. Until then, a spec can do such work in an init container, whose [logs](command-execution.md) have the output. The answer comes before the script because its result doesn't change whether the workspace has its files.

- **Git runs as the run user,** with hooks and `core.fsmonitor` off.
- **A repeat on the same disks** returns the stored answer and sends the stored report again, from `hydrated.json`.
- **The host has a time limit for the report too:** `setup_timeout_ms` and 5 minutes. Without a report by then, the call has failed.

**`workspace.hydrated`** has:

| Field | Meaning |
| --- | --- |
| `request_id` | The ID of the `workspace.hydrate` call |
| `head` | The commit. Missing without a repository |
| `fetched` | Whether it fetched |
| `setup` | `status` (`none`, `ok`, `failed`, `timed-out`), `exit_code`, `duration_ms`, and `output_tail` with the last 4 KiB |
| `tracked_clean` | Whether the files under Git's control are unchanged. Missing without a repository |
| `timings_ms` | Up to 16 steps with their time, such as `devices`, `mount`, `fetch`, `checkout`, `setup`, and `check` |
| `error` | `reason` (`disk_full`, `setup_start_failed`, `internal`) and `message`, up to 2,048 characters |

- **Only `request_id` is always there.** After a success, all fields but `error` are, except for those that need a repository. If a guest sends one of those without a repository, the host drops it. With an `error`, the others say how far the guest got.
- **After a `restart`,** `fetched` is `false`, and the status of `setup` is `none`.
- **A setup script that fails isn't an error here.** The launch goes on, and the report says so.
- **After any real error, in the answer or in the report, the host destroys the machine.** That's also what happens when the time runs out. In `fresh` and `empty`, it never uses the disks again, and another try gets empty ones. After a failed `restart`, the disks stay with the workload, which [tries again](instances.md#starting-and-stopping).
- **The host accepts one report for each call,** and drops any other.

| Error of `workspace.hydrate` | Code |
| --- | --- |
| `device_mismatch`, `disks_version_mismatch`, `fetch_failed` (also when the session breaks during the fetch), `unsupported_repository` (submodules, or Git's Large File Storage) | `-32003` |
| `bad_devices`: the roles don't fit the mode | `-32602` |
| `mount_failed` | `-32603` |

**The other calls of this group:**

| Method | Parameters | Result | Errors |
| --- | --- | --- | --- |
| `workspaceStatus` | `{}` | `changed`, `ignored_new_files`, `nested_repositories` (up to 256) | `bad_head`, `workspace_not_ready` (`-32003`) |
| `workspaceDiff` | `tunnel`, `from` (up to 1,024 characters), `stat`, `name_only` | `bytes`, `sha256`, and the last two above | `bad_from` (`-32602`), `bad_head`, `workspace_not_ready`, `container_running` (`-32003`) |
| `extractChanges` | `tunnel`, `limit` up to the output's `maxSizeBytes` | `bytes`, `sha256`, `left_out` | `limit_out_of_range` (`-32602`), `archive_too_large` (`-32004`), `archive_failed` (`-32603`) |
| `workspace.archive` | `tunnel`, `limit` up to 256 MiB | `bytes`, `sha256`, `repositories` (up to 256), `ignored_files`, `left_out` | `limit_out_of_range` (`-32602`), `archive_too_large` (`-32004`), `workspace_not_ready` (`-32003`), `archive_failed` (`-32603`) |
| `workspace.export` | `tunnel`, `limit` | `bytes`, `sha256` | `no_export_image` (`-32003`), `image_too_large` (`-32004`) |

**`workspaceStatus` and `workspaceDiff` never use the agent's Git folder.** [The patch](../workspaces/contents.md#the-patch) has the steps, what `from` may name, and the limit.

**The input comes after `workspace.hydrate` and before the first container.** The host sends each archive through a stream, with `input.write` (proposed). The guest unpacks it onto the [input disk](input-output.md#input) by the rules there.

**`extractChanges`** only has the output: `results.json` and `failure`, and then an uncompressed tar file of the rest. [Input and output](input-output.md#when-afakt-collects-it) has the order. Changes in `/workspace` leave through `workspaceDiff`, or without a repository through `workspace.archive`. The method has no parameter for a Git ref, and the guest refuses one. `left_out` is the number of entries that [each archive leaves out](../workspaces/contents.md#entries-that-stay-out), such as the `.git` of a clone.

**`workspace.archive`** sends the files in `/workspace` as a tar file with `zstd`, without any `.git`. [The archive of the files](../workspaces/contents.md#the-archive-of-the-files) has what's in it, and the fields of the report. The host counts the bytes, stops at its own limit, and never unpacks them.

**At the end of an instance,** the supervisor calls `extractChanges`, and `workspaceDiff` or `workspace.archive`, after the last container has ended, and `shutdown` after that (proposed). It picks by whether the workspace started from a repository, and never by the disk. It stores both results without reading them, and the numbers from the answers beside them. After a `stop`, these calls have only [what's left of the stop](lifecycle.md#exit). No call packs a disk, because the worker does that once the virtual machine is gone. A [suspension](instances.md#idle-conversations) and a [snapshot](snapshots.md#taking-one) also need `freeze` and `thaw` (proposed), which freeze the file systems in the guest and thaw them. The guest thaws itself after a limit and when it loses its connection, and reports whether the [freeze](snapshots.md#the-freeze) lasted the whole time. The parameters, time limits, and errors of both calls aren't designed yet.

**`workspace.export`** turns the clone of a builder into a workspace image. [The build](../workspaces/contents.md#the-build) has the steps. `limit` is the largest image that the repository may have. A guest that isn't a builder returns `no_export_image`.

#### `workspaceDiff`

`workspaceDiff` sends one patch from a commit to the files in `/workspace`. The workload proxy calls it for the supervisor at the end of an instance that started from a commit. So far, it differs from the table in these points:

| Part | Now |
| --- | --- |
| `from` | Only the full ID of a commit, which the host picks because the guest hasn't recorded one yet. It's 40 or 64 hex digits long. Expect `bad_from` if the workspace's own objects don't have it, or if anything in the way to those objects is a link |
| `HEAD` | The patch has each file of the commit that `HEAD` names, also one that an ignore rule matches. Expect `bad_head`, and no patch, if the guest can't read the commit that `HEAD` names: `.git` or a ref file is a link, `.git` is a file, the refs aren't in files, as with `reftable`, a ref is broken, or the commit isn't in the workspace's objects |
| `stat`, `name_only` | Not in the schema. They come with the command that needs them |
| `nested_repositories` | Up to 256 folders, and at most 48 KiB of names, because the answer has to fit into one message. Any others are missing |

**It works once the main process has run and ended,** and nothing can start in this instance after that. As root makes the patch, a program that still ran could swap a file for a link. Root would then read a file from outside the workspace into the patch. Before the start, the error is `workspace_not_ready`. While the container runs, and also when nobody knows how it ended, it's `container_running`.

**The host's own limits** are 8 MiB and 1 minute, whatever its caller asks for. It gives the guest a second less, so that the guest can say that its time is over. While the bytes arrive, the host counts and hashes them, and the call succeeds only if both numbers match the status of the tunnel and the answer. After any error, what the host has written is no patch, and it writes nothing more.

#### `workspace.checkout`

`workspace.checkout` takes a [Git bundle](https://git-scm.com/docs/git-bundle) from the host and checks one of its commits out in an empty workspace, before the main command starts. No host sends it yet, because it first has to be in a published VM image.

It isn't `workspace.hydrate`. That one mounts the disks and fills the workspace from a workspace image and a forge. This one needs a created container and reads only the bundle. It doesn't connect to a forge or sign in anywhere, and the call has no folder of the host in it.

| Field | Type | Meaning |
| --- | --- | --- |
| `id` | Task ID | Names the checkout's task and its streams |
| `format` | `sha1` or `sha256` | The format of the repository's object IDs |
| `commit` | 40 hex digits for `sha1`, 64 for `sha256` | The whole ID of the bundle's commit |
| `size` | 1 to 536,870,912 | The size of the bundle in bytes, at most 512 MiB |
| `tunnel` | As for `exec` | The bundle arrives on the input stream. The output stream has what the checkout prints |

The host sends the bundle's bytes on the input stream, and then the end of the input. **The answer comes only at the end of the checkout,** with `commit`, the commit that the guest has checked. Both sides check the limits of each field, and an unknown field is an error.

**The guest works in this order:**

1. It refuses a workspace that has anything in it.
2. It starts a short-lived container from the image of the created one, with the same workspace. Its process runs as a command of `exec` does there, with the run user, the Landlock rules for commands, the memory limit, and no capabilities. The bundle and the image are untrusted and get the same rights as that command, never more.
3. There, it runs the steps of `repository.sh`, which `afakt workload create --repo` runs too. A test keeps the guest's copy and the host's equal.
4. It gives the script `size` bytes. Fewer bytes, more bytes, or an input stream that ends without the end of the input ends the checkout.
5. In a second such container, it checks that `HEAD` is `commit` and that the files match it, with no other files. This Git runs without hooks, `core.fsmonitor`, or the image's system and user configuration. A file matches if Git finds it unchanged, with or without the attributes of the commit.

The kernel ends every process that a script leaves behind, because each container has its own process IDs. The guest answers after containerd has deleted both containers. The log of the main process gets none of the checkout's output.

**A failed or canceled checkout blocks the workload, and nothing unblocks it.** `container.start` then answers `checkout_blocked`, and while a checkout runs, `checkout_running`. The host destroys the virtual machine and begins again with empty disks. There's no second try in the same workspace. After `container.start`, the guest refuses a checkout, also when the main process has ended.

**A repeat** with the same values, apart from `_meta`, gets the first answer, or waits for it. The guest doesn't read the bundle again. Other values get `checkout_exists`.

| Error of `workspace.checkout` | Code | When |
| --- | --- | --- |
| `invalid_params` | `-32602` | A field breaks a rule |
| `bundle_too_short`, `bundle_too_long` | `-32602` | The input doesn't have `size` bytes and then its end |
| `bundle_unusable` | `-32602` | Git can't unpack the bundle |
| `wrong_commit` | `-32602` | `commit` isn't in the bundle, or `HEAD` is another one |
| `no_shell`, `no_git` | `-32003` | The image has no `/bin/sh`, or no `git` |
| `workspace_not_empty` | `-32003` | The workspace has files already |
| `no_such_container` | `-32001` | There's no container yet |
| `checkout_exists` | `-32002` | This boot has a checkout with other values |
| `container_started` | `-32003` | `container.start` came first |
| `checkout_failed` | `-32603` | The files don't match the commit, or anything else |
| `deadline_exceeded`, `canceled` | `-32005`, `-32800` | The time was over, or the host canceled |
| `shutting_down` | `-32006` | A `shutdown` ended it, and the save goes on |

After a checkout has started, the `message` of its error is the end of what it printed, at most 2,048 bytes, with control characters escaped.

### Containers

The host works out everything that depends on policy or on the image's configuration, and sends the result instead of leaving a choice to the guest. [Container processes](container-init.md) says how it applies them.

**`container.create`:**

| Field | Type | Meaning |
| --- | --- | --- |
| `name` | DNS label, up to 63 | Unique in the workload |
| `image` | 1 to 255 characters | For logs and status |
| `disk` | Up to 14 characters | The name of the attached disk that holds the image |
| `digest` | `sha256:` and 64 hex digits | The image. Its disk has to be there already |
| `hold` | Boolean | Runs without a command. `catatonit` is process 1 and holds the container open |
| `args` | 1 to 4,096 strings of 65,536 | The whole command, already merged with the image's `Entrypoint` and `Cmd` |
| `working_dir` | Absolute path | For the main process |
| `image_env`, `env` | Up to 256 each, `NAME=value`, 32,768 characters | The variables of the image, and those of the spec. `env` wins. If a list has a name twice, the last value counts |
| `user` | Up to 128, `USER` or `USER:GROUP` | Names or numbers, and only digits mean a number. The guest looks names up in the image |
| `tty`, `stdin` | Boolean | A terminal, and open input, for the main process. Without `stdin`, it reads from `/dev/null` |
| `shm_bytes` | From 1 MiB | The size of `/dev/shm`. The limit for all numbers of bytes is 2^53 - 1 |
| `mounts` | Up to 64 | See below |
| `resources` | `cpu_millis` from 10 to 1,024,000, `memory_bytes` from 4 MiB | Limits. A missing one means the size of the virtual machine |
| `security` | Object | See below |
| `addons` | Up to 16 names | The [add-ons](add-ons.md) that this container may use |
| `names` | Up to 64 DNS names in lower case, up to 253 characters each, without a final dot | Names that get an address before the container starts, such as those of internal services. The guest makes up an address for each public name when a program looks it up. Other names under `afakt.internal` don't exist. The host still decides about each connection |
| `ca_certificate` | Privacy-Enhanced Mail (PEM) format, up to 8,192 characters | Only the certificate of the workload's own authority. The container has it as `/.afakt/ca/afakt.pem`. The host checks it before sending, and the guest checks it again |

**The schema so far** has only what the guest applies: no `image`, `shm_bytes`, `mounts`, `resources`, or `addons`, and in `security` only `main.landlock` and `exec.landlock`, each `none`, `launch`, or `wide`. The port list is always `common`. The other fields join with the code that applies them.

Requests must include each field except `args`, `working_dir`, `image_env`, `env`, `resources`, `addons`, `names`, and `ca_certificate`. The host keeps the restart policy, probes, the order of containers, and the spec's `ports` to itself, because the guest decides nothing about them.

**After a boot, the first call may change a container from the last boot** (proposed). It keeps its writable layer and gets the new settings. This gives each launch its own command.

**The whole message has to fit into 64 KiB.** When somebody creates the workload, the server refuses a spec whose message wouldn't fit.

A **mount** has a `type`, a `path`, and `read_only`. Each uses `nosuid` and `nodev`:

| Type | More fields | Rule |
| --- | --- | --- |
| `workspace`, `output` | | At most once |
| `input` | | At most once, and `read_only` is true |
| `home` | `seed`: first copy this image's home folder to a new home disk | At most once. The host creates the default container first, with `seed` |
| `scratch` | `name` | |
| `volume` (proposed) | `name` | A volume with a disk of its own |
| `image` | `name`, `digest` | With `read_only` false, changes go to scratch |

`path` is absolute, `~`, or `~/PATH`. The guest replaces `~` with the run user's home in the image. The fixed mounts aren't in the list: `/tmp`, `/var/tmp`, `/run`, `/dev`, `/proc`, `/sys`, `/.afakt`, and files in `/etc`. In the [editor's container](network-ingress.md#container-of-the-editor), the guest agent adds the editor's two sockets to `/.afakt` itself, because it knows the container by its reserved name (proposed).

**`security`** has the settings, and never the name of a preset. The columns show the settings for each [preset](security-presets.md). *The 14* are the default capabilities of containerd:

| Field | `strict` | `standard` | `privileged` |
| --- | --- | --- | --- |
| `read_only_root` | `true` | `false` | `false` |
| `seccomp` | `default` | `default` | `unconfined` |
| `unmask` | `false` | `false` | `true` |
| `devices` | `default` | `default` | `vm` |
| `write_paths`, up to 64 | From the spec | From the spec | From the spec |
| `main.capabilities` | None | The 14 | All 41 |
| `main.landlock` | `launch` | `none` | `none` |
| `main.no_new_privileges` | `true` | `false` | `false` |
| `exec.capabilities` | None | None | None |
| `exec.landlock` | `launch` | `wide` | `wide-system` |
| `exec.no_new_privileges` | `true` | `true` | `true` |

`main` is for the main process, and `exec` for commands.

- **The settings of `main` can be stricter than the preset** (proposed), if the launcher sets them. The agents layer does so for each launch, in every preset: no capabilities, the `landlock` value `launch`, `no_new_privileges`, and the port list from the agent's profile in `main.ports`. The workloads layer applies these settings without knowing what they're for.
- **The capabilities are also the bounding set** of the process, so its children can never get more.
- **`catatonit` has no field,** because it always runs as the run user, without capabilities and with `no_new_privileges` (proposed).
- **`write_paths` and `main.ports` are optional.** Without `write_paths`, there are no more folders to write to. With `hold`, `main` is missing. The request must include each remaining field.
- **Hooks of development containers have no fields yet** (proposed). They need the settings of `main` with another user, and a way for `exec` to say so. Both wait until afakt reads `devcontainer.json`.

The values mean:

| Value | Meaning |
| --- | --- |
| `landlock`: `none` | No rules |
| `landlock`: `launch` | The narrow list of paths |
| `landlock`: `wide` | Every folder at the top level but `/.afakt`, `/dev`, `/proc`, and `/sys` |
| `landlock`: `wide-system` | The same, with `/proc` and `/sys` |
| `seccomp`: `default`, `unconfined` | the containerd filter, or none |
| `unmask`: `false`, `true` | The masked and read-only paths from containerd in `/proc` and `/sys` stay, or everything is visible |
| `devices`: `default`, `vm` | The basic devices from containerd, or every device of the virtual machine with its disks |
| Capabilities | Names without `CAP_`, such as `NET_RAW`, each at most once. A process only has them if it starts as root |

[Security presets](security-presets.md) has the reasons.

**Rules that a schema can't state.** Both sides check them in Go:

1. With `hold`, there's no `args`, `working_dir`, or `security.main`, and `tty` and `stdin` are false. Without it, all three are there.
2. Each mount has a distinct path. A path has no `.`, `..`, double slash, slash at its end, or NUL.
3. No mount is at or under `/.afakt`, `/dev`, `/proc`, or `/sys`. No entry of `write_paths` is `/`, or at or under `/.afakt`, `/proc`, or `/sys`.
4. With a `landlock` other than `none`, `no_new_privileges` is true. `main.ports` needs the `landlock` value `launch`.
5. A mount has a `name` for `scratch` and `image`, a `digest` for `image`, and a `seed` for `home`. No other type has these fields.
6. No argument and no variable has a NUL.

**The result** has `applied`, the `security` that the guest recorded. The host compares it with what it sent. That finds mistakes in afakt, and proves nothing about a hostile guest.

| Error of `container.create` | Code | When |
| --- | --- | --- |
| `invalid_params` | `-32602` | A field breaks a rule |
| `unknown_user` | `-32602` | The image has no such user or group |
| `container_exists` | `-32002` | The name belongs to a different request from this boot. The same request gets its first answer again |
| `image_not_attached` | `-32003` | No disk has the digest of the image, or of an `image` mount |
| `workspace_not_ready` | `-32003` | The workspace isn't ready |
| `addon_unknown` | `-32003` | The VM image doesn't have it |
| `home_seed_too_large` | `-32003` | The image's home folder needs more than half the home disk |
| `scratch_full` | `-32004` | No space for a writable layer or a volume |
| `containerd_not_ready` | `-32006` | No containerd after 15 s |
| `network_names`, `network_dns`, `network_resolver`, `network_capture`, `network_setup` | `-32603` | This part of the guest's network didn't start, or an unknown one with `network_setup`. A later call gets the same error, and there's no container |
| `addon_not_ready`, `create_failed` | `-32603` | The add-on's check failed, or anything else |

**The other calls** take the container's `name`. Their error codes are proposals:

| Method | More parameters | Result | Errors |
| --- | --- | --- | --- |
| `container.start` | `task_id`, `tty_size`, `tunnel`. None of them with `hold` | `started` | `no_such_container` (`-32001`), `landlock_unavailable`, `start_failed` (`-32603`) |
| `container.stop` | `grace_ms` up to 60,000 | `{}`, after all processes have ended | `no_such_container` (`-32001`) |
| `container.remove` | | `{}` | `container_running` (`-32003`) |
| `container.status` | `name` is optional | `containers`: name, state (`created`, `running`, `paused`, `exited`), `request_id` of the last start, and its end | `no_such_container` (`-32001`) |
| `container.update` | `resources` | `{}` | `no_such_container` (`-32001`), `update_failed` (`-32603`) |
| `container.pause`, `container.unpause` | | `{}` | `no_such_container` (`-32001`), `container_not_running` (`-32003`) |

In the [status](model.md#status), the host shows `created` as `waiting` and `exited` as `terminated`. A paused container stays `running`.

On the [editor's container](network-ingress.md#container-of-the-editor), `container.stop` also ends the terminals that it opened in the workload's container (proposed).

A missing program isn't an error of `container.start`. The launcher has started by then, and the container ends with 127. [Container processes](container-init.md#the-launcher) has these codes.

Kata Containers has [similar calls](https://github.com/kata-containers/kata-containers/blob/81a26f712e4bb09a2a9107a5fd6611a5d400a004/src/libs/protocols/protos/agent.proto) between its host and its guest agent, with one large difference: there, the host dials.

**`container.exited`** says how a container's first process ended:

| Field | Meaning |
| --- | --- |
| `name`, `request_id` | The container, and the `container.start` that this ends. A restart has another ID |
| `reason` | `exited`, `oom_killed`, or `lost` |
| `code` | 0 to 255. After a signal, 128 plus its number. Missing for `lost` |
| `started_at_ms`, `finished_at_ms` | Unix time in milliseconds, by the guest's clock. The first is missing if the guest doesn't know it |

- **`name`, `request_id`, `reason`, and `finished_at_ms` are always there.**
- **A container with `hold` sends it too** when it ends, although it has no command.
- **`finished_at_ms` is when the container ended,** or when the guest noticed.
- **The host only accepts it for a start that hasn't ended yet.**
- **There's no field for a signal,** because containerd only reports the code. A program that returns 137 itself looks as if `KILL` had ended it.
- **Rules and bills don't depend on this notification,** because its contents come from the guest.
- **After a break, the host calls `container.status`,** in case a notification got lost.

### Tasks

A *task* is a process with a log. This includes main processes, commands, and debug containers. Since a launch is the main process of its container, `container.start` starts it. [Command execution](command-execution.md) describes what people see of it. Task IDs come from the host and match `[A-Za-z0-9][A-Za-z0-9._-]{0,63}`.

| Method | Parameters | Result |
| --- | --- | --- |
| `exec` | `container`, `id`, `command`, `ports`, `tty`, `tty_size`, `tunnel` | `exec_id`, `started` |
| `debug` | `container`, `id`, `image`, `digest`, `command`, `tty`, `tty_size`, `tunnel` | `exec_id`, `started` |
| `attach` | `task_id`, `tty_size` (optional, for starting a main process with a terminal), `tunnel` | `next_offset`, `exited` |
| `confirmOutput` | `task_id`, `offset` | `{}` |
| `signal` | `container` or `task_id`, `signal` (`INT`, `TERM`, `KILL`, `HUP`, `WINCH`) | `{}` |
| `top` | `container` | `processes` (up to 1,024): `pid`, `ppid`, `user`, `started_at_ms`, `cpu_ms`, `rss_bytes`, `command` cut at 256 characters |

| Shared field | Contents |
| --- | --- |
| `container` | The name. Without it, the default container |
| `command` | `args` (1 to 4,096), `env` (up to 256, `NAME=value`), and `dir` (an absolute path). `debug` can leave it out, and starts the image's shell |
| `tty_size` | `{"width": 120, "height": 40}`, each 1 to 65,535 |
| `ports` | The [Landlock](container-hardening.md) rules for ports: `{"preset": "common"}`, `{"preset": "all-but-listeners"}`, or lists with up to 256 entries in `connect` and `bind`. No field widens the Landlock network rules yet. An entry can be `"8080"` or `"8000-8100"`. Without `ports`, `common`. The host sends the rules as somebody wrote them, and the guest agent expands them |
| `tunnel` | `id` for the output stream, `input_id` for the input stream, and `offset` (0 by default). Without this field, `exec` runs detached. The schema has no `role` yet, so each tunnel is the writer, and `exec` has no `ports` yet |

- **The guest agent starts each task through containerd.** It sends the signals and writes the log itself. [Container processes](container-init.md#commands-from-exec) has the steps in the container.
- **A `debug` container is always root.** Everything else is as with `exec`.
- **A command from `exec` works with or without a launch.** Its variables come from the image, the spec, and `command.env`, and never from another process.
- **The answer comes when the launcher has started.** The task itself has no time limit here.
- **The same ID never starts twice.** The guest keeps a SHA-256 of the request, without `_meta` and `tunnel`. The same request again gets `started: false` and a tunnel to the existing task. A different one with the same ID gets `task_exists`.
- **Without a tunnel, the output goes to the log.** `attach` can read it at any time.
- **`next_offset` is the position of the next byte of output.** With it, a client knows how much is coming before the live output.
- **`signal` names one and only one of `container` and `task_id`.** With `container`, it goes to that container's main process. It's a call and not a channel, because a task without a tunnel has to get it too.
- **A signal to a command goes to its process group,** so also to the programs that it started. `WINCH` only goes to the first process. A main process gets its signals alone, except for `INT`, which goes to its group. `KILL` for it ends everything in the container. [Container processes](container-init.md#signals) has the details.
- **`no_such_task` for a `signal`** counts as success for a caller that wanted the task to end.
- **`confirmOutput`** lets the guest delete the output before `offset` from the log of a long task.

| Error | Code | When |
| --- | --- | --- |
| `bad_exec_id`, `bad_signal`, `offset_beyond_log` | `-32602` | The value is wrong |
| `no_such_task` | `-32001` | The ID is unknown, or its log no longer exists |
| `task_exists` | `-32002` | See the preceding rules |
| `container_not_running`, `container_paused` | `-32003` | The container's first process has ended or never started, or somebody paused it |
| `image_not_attached` | `-32003` | For `debug` |
| `too_many_tasks` | `-32004` | 16 tasks are running, not counting main processes |
| `too_many_readers` | `-32004` | The task has 3 readers |
| `landlock_unavailable` | `-32603` | The kernel has a Landlock version below 6, and the settings of the task need it |
| `start_failed` | `-32603` | containerd couldn't start the launcher. A missing program isn't an error, and gives the exit code 127 |

**`taskExited`** has `task_id`, `code`, and `lost`. The guest sends it when the exit code is in the log, even without an open tunnel. The fields have the same meaning as in the [status](#frames) of a tunnel.

#### Programs with open input

A program can speak a protocol on its input and output, such as an agent's adapter for the [Agent Client Protocol](https://agentclientprotocol.com/). These rules apply to a main process or any `exec` with open input (proposed). [Sessions](../agents/execution.md#sessions-and-agent-start) has what the agents layer adds:

- **The host passes the bytes on and never reads the protocol.** The worker passes channels 0 and 1 between the program and the server.
- **Only `[255, 0]` closes its input.** To end a session, the server sends that, and the program exits. A tunnel that breaks closes nothing.
- **The last entry is always an `exit`,** whatever ended the program.
- **A position in a log counts bytes of one task in one boot,** and a new program starts at 0 again. A frame can have half a message, or more than one.
- **Its output has no limit in total.** [Command execution](command-execution.md#main-processes) has the rule that replaces the 16 MiB.

### Ports

| Method | Parameters | Result | Errors |
| --- | --- | --- | --- |
| `openPort` | `tunnel`, `port`, `family` (`ipv4` or `ipv6`), `protocol` (`tcp`), `listener_id`, `generation` | `{}` | `connection_refused`, `timeout`, `stale_listener` (all `-32003`) |
| `watchPorts` | `{}` | `watch_id`, `listeners` (up to 4,096) | `proc_read_failed` (`-32603`) |
| `unwatchPorts` | `watch_id` | `{}` | |

- **`openPort` needs only `tunnel` and `port`.** `protocol` is `tcp` at first, and `udp` later. The guest connects first, within 1 second, and answers then. `listener_id` and `generation` come from `watchPorts`, and pick the program and its network. `stale_listener` means that another program has the port now.
- **A listener** has `port`, `protocol` (`tcp` or `udp`), `family`, `bind_address`, `listener_id` (up to 128 characters), `generation`, `netns`, and an optional `owner` (proposed). [Network ingress](network-ingress.md#record-of-a-port) explains them. The owner is a hint from the guest, and can only make a rule stricter. `watch_id` has up to 64 characters.
- **After the answer, each `portChanged`** has the same fields, `watch_id`, and `listening`. If the guest had to drop some, it looks at all ports again and reports what's different (proposed).
- **A new watch ends the one before.** The end of the session does too.

**A report about a port never opens access to it.** The host controls access. [Network ingress](network-ingress.md) has the rules.

### Files and repository operations

Commands for workspace files use these calls (proposed). As the run user, and never as root, the guest agent handles them.

| Method | Parameters | Result | Time |
| --- | --- | --- | --- |
| `fs.stat` | `paths` (1 to 64) | `entries`: `type` (`file`, `dir`, `symlink`, `other`), `size`, `mode`, `mtime`, `target` of a link, or `error` | 10 s, 60 s |
| `fs.list` | `path`, `recursive`, `all`, `limit`, `tunnel` | `entries`, `truncated`, `bytes`, `sha256` | 10 min, 1 h |
| `fs.glob` | `patterns` (1 to 64), `base`, `all`, `limit`, `tunnel` | The same | 10 min, 1 h |
| `fs.grep` | `pattern`, `paths` (up to 256), `glob`, `ignore_case`, `files_only`, `all`, `limit`, `tunnel` | The same | 10 min, 1 h |
| `fs.read` | `paths` (1 to 256), `offset`, `length`, `archive`, `limit`, `tunnel` | `files`, `bytes`, `sha256`, and `left_out` for a tar file | 10 min, 1 h |
| `fs.write` | `path`, `mode`, `create_parents`, `if_absent`, `archive`, `tunnel` | `files`, `bytes`, `sha256` | 10 min, 1 h |
| `fs.replace` | `path`, `old`, `new`, `all` | `replacements` | 10 s, 60 s |
| `fs.move` | `from`, `to`, `overwrite` | `{}` | 60 s, 10 min |
| `fs.delete` | `paths` (1 to 256), `recursive` | `deleted` | 60 s, 10 min |
| `fs.mkdir`, `fs.link` | `path`, and `parents` or `target` | `{}` | 10 s, 60 s |
| `fs.watch` | `watch_id`, `path`, `recursive` | `{}` | 1 s, 5 s |
| `fs.unwatch` | `watch_id` | `{}` | 10 s, 60 s |

Which files a path can name depends on `container`:

| | Without `container` | With it |
| --- | --- | --- |
| Paths start at | `/workspace`, `/mnt/workload/output`, and `/mnt/workload/input`. Only these paths exist | The root of this container, with its mounts. It also works for a stopped one |
| A relative path starts at | `/workspace` | The container's working folder |
| Writing | Not in `/mnt/workload/input`, nor in `/workspace/.git`. A `..` can't lead out | Where the run user may write |
| The guest opens paths with [`openat2`](https://man7.org/linux/man-pages/man2/openat2.2.html) and | `RESOLVE_BENEATH`, `RESOLVE_NO_MAGICLINKS` | `RESOLVE_IN_ROOT` |

**The results come from the guest.** File names, matched lines, and the output of Git can have control characters. `afakt` replaces them before it writes such a result to a terminal (proposed). The server shows the results and never acts on them. The one exception is a commit ID, which it first compares with its own copy of the repository.

These checks guard against accidents. The boundary is the virtual machine. In the guest, the three folders are `/work/workspace`, `/work/output`, and `/work/input`. A call always has the path that the container sees.

- **Sizes:** a path has up to 4,096 characters, a pattern 1,024 for `fs.glob` and 4,096 for `fs.grep`. `limit` goes up to 100,000 entries. `old` and `new` have 24 KiB together, in UTF-8. The server refuses a request that wouldn't fit into a message, and `afakt` splits long lists of paths.
- **Lists come through a tunnel** as one JSON object for each line. For `fs.grep`, a line is `{"path": …, "line": …, "text": …}`, with `text` cut at 4 KiB. The pattern has [RE2 syntax](https://github.com/google/re2/wiki/Syntax), which can't become slow. `truncated` says that `limit` cut the list.
- **`fs.glob` and `fs.grep` follow the `.gitignore` files** of the workspace. `all` includes ignored and hidden files, as it does for `fs.list`.
- **`fs.read` sends the bytes of one file,** from `offset` and for `length`. With more than one path, or with `archive`, it sends a tar file. That lacks the entries that [each archive leaves out](../workspaces/contents.md#entries-that-stay-out), and `left_out` is their number. On a person's computer, `afakt` unpacks that by [the rules for a guest's archive](../workspaces/trust.md#unpacking-for-a-person).
- **`fs.write` and `fs.replace`** write a temporary file in the same folder, sync it, and rename it. A reader never sees half a file. Without `all`, `old` must match in one place only.
- **`fs.write` with `archive`** unpacks a tar file under `path`. The guest refuses absolute paths, `..`, devices, hard links, and symbolic links that lead out.
- **`fs.move` between `/workspace` and `/mnt/workload/output`** copies and then deletes, because a rename can't do that. `fs.link` makes a symbolic link, and stores `target` unchanged.
- **`fs.changed`** has `watch_id`, `path`, `op` (`create`, `write`, `remove`, `rename`), and `generation`. If the guest had to drop some, it sends `{"watch_id": …, "rescan": true}`. The client then lists the files again. A watch ends with the session, and with the virtual machine. The server's stream to the client then says `ended`, and the client starts a new watch after a resume.
- **The host counts the bytes** of each transfer and stops it at its own limit.

| Error | Code | Methods |
| --- | --- | --- |
| `workspace_not_ready` | `-32003` | All, and `git.run` |
| `not_found` | `-32001` | Methods that need an existing file |
| `exists` | `-32002` | `fs.write` with `if_absent`, `fs.move` without `overwrite`, `fs.mkdir`, `fs.link` |
| `no_match`, `ambiguous_match` | `-32003` | `fs.replace`: `old` doesn't occur, or more than once |
| `not_text` | `-32602` | `fs.replace` |
| `is_directory` | `-32602` | `fs.read` without `archive` |
| `archive_too_large` | `-32004` | `fs.read` |
| `read_only_path` | `-32602` | All that write |
| `bad_archive` | `-32602` | `fs.write` |
| `disk_full` | `-32004` | All that write |

**`git.run`** takes an `op` with its own typed fields. It never takes a list of arguments:

- **The operations are** `status`, `log`, `show`, `diff`, `add`, `commit`, `checkout`, `restore`, `reset`, `branch-list`, `branch-create`, `branch-delete`, `branch-rename`, `merge`, `rebase`, `cherry-pick`, `revert`, `stash`, `fetch`, `format-patch`, and `update-ref`.

- **It only works in a workspace with a repository.** Without one, each operation fails with `no_repository`, before the call goes to the guest. People see it [with a hyphen](#errors) from the server, as `no-repository`. No operation makes a repository. `git init` and `git clone` in a shell or by an agent work as in any folder. They change neither the record nor this answer.

- **The guest builds the command line.** It puts `--end-of-options` before revisions and `--` before paths, and refuses a revision that starts with `-`. The limit for a commit message in the call is 32 KiB. For a longer message, first put it into a file in `/mnt/workload/output` and name that file with `message_path`.

- **It runs as the run user** in the workspace, with these settings:

  ```text
  -c core.hooksPath=/dev/null -c core.fsmonitor=false
  -c protocol.allow=never -c protocol.https.allow=always
  GIT_TERMINAL_PROMPT=0  GIT_EDITOR=true  GIT_PAGER=cat
  ```

- **Other settings of the agent's `.git/config` still apply,** such as filters and `insteadOf`, and can run programs as the run user. The host trusts nothing in the output.

- **`status`, `log`, `show`, `diff`, `branch-list`, the list of `stash`, and `format-patch`** send their output through a tunnel. The others only have the result.

- **The result** has `exit_code`, `head_before`, `head_after`, `conflicts`, `bytes`, and `sha256`. When a merge, rebase, cherry-pick, or revert stops at conflicts, `exit_code` is 1, and `conflicts` has the paths. The operation remains in progress until the caller continues or aborts it.

- **When the time runs out,** Git gets `TERM`, and `KILL` after 5 seconds.

`fetch`, `format-patch`, and `update-ref` have rules of their own:

| Operation | Fields | Rules |
| --- | --- | --- |
| `fetch` | `refspecs`: each is `refs/heads/B:refs/remotes/origin/B`, or a full commit ID | The host supplies the address on the command line instead of having the guest read or write a remote in the Git configuration. Like every other fetch in the workload, it gets a token only from an [entry of `credentials`](../../../rfcs/0009-credential-brokering/rules.md#git-over-https), and the call itself doesn't open any access |
| `format-patch` | `base` (a commit that the server recorded), `head`, `squash` | It sends one patch for each commit between the two, and a merge commit fails with `merge_in_range`. With `squash`, it's one patch with the last commit's message. Only commits count, and never the files or the index |
| `update-ref` | | After the one-off workload made from the maker's [snapshot](snapshots.md#the-build-workflow) has pushed the branch, the worker sets `refs/remotes/origin/B` in the maker's workload to the pushed commit |

| Error of `git.run` | Code |
| --- | --- |
| `bad_op`, `bad_revision` | `-32602` |
| `not_a_repository` (somebody deleted the workspace's own `.git`), `operation_in_progress`, `merge_in_range`, `fetch_failed` | `-32003` |

### Shutdown

**`shutdown`** takes `grace_ms`, from 0 (the default) to 60,000, and returns `saved`, the names of the disks that it saved. It's also to return the `disks_version` that it wrote (proposed).

- **The answer means that the files are safe.** All processes have ended, and the guest has synced and unmounted the disks. The guest then powers off, and the host ends the machine after 1 second at the latest.
- **An error leaves the save unconfirmed,** because a disk couldn't be unmounted, a write failed, or a process was still there a second after `KILL`. The code is `-32603`, with the reason `save_failed`. The host ends the machine anyway.
- **[VM init](vm-init.md) has the order** of the steps in the guest.
- **The supervisor starts its own timer first,** of the grace period plus 10 seconds. A guest that never answers can't delay the end.
- **Quarantine never uses it.** See [Containment](containment.md).

## Tunnels

Bytes don't fit into 64 KiB messages. A slow command shouldn't hold up a `shutdown` either. A separate stream for each task, port connection, and file avoids both problems.

1. The host picks an ID, `t_` and a ULID, and sends it as `tunnel.id` in the call. A task has a second stream for its input, with the ID `tunnel.input_id` (see [Data in both directions](#data-in-both-directions)).
2. The guest opens a `POST` with this ID in the header `afakt-tunnel`.
3. The host accepts it if an open entry for this ID matches both the kind and the path.

| Kind | Path | Name of the format | Calls | When the guest opens it |
| --- | --- | --- | --- | --- |
| Task | `/v1/execs/{task_id}` | `afakt.tunnel.exec.v1` | `exec`, `debug`, `attach`, `container.start` | Within 60 s after its answer |
| Port | `/v1/ports/{tunnel_id}` | `afakt.tunnel.bytes.v1` | `openPort` | Within 1 s after its answer |
| Transfer | `/v1/transfers/{tunnel_id}` | `afakt.tunnel.transfer.v1` | All others with a `tunnel` | As soon as the call arrives, before there are any bytes. The answer comes after the tunnel |

For a task and a port, the time starts when the guest's answer arrives. A task gets 60 seconds, so that a short pause of the guest doesn't cost it. If the output stream doesn't open in time, the command loses its output. That also ends the input. Without the input stream, the command runs without input. A transfer's tunnel can come as long as its call is open.

| Status | Meaning |
| --- | --- |
| `200` | The tunnel is open |
| `404` | The host isn't waiting for this ID on this path. The ID came too late, the guest used it before, the path or the kind doesn't fit, or the host never issued it |
| Reset with `REFUSED_STREAM` | Streams of this kind exceed the limit |

These don't count as violations, and the session goes on.

- **The host only lists the IDs that the guest may still open.** For each one, it records the kind, the path, and the deadline. An ID leaves the list when its tunnel opens, its time runs out, or the host closes the tunnel, which keeps the list from growing with each command.
- **A slow guest can be late without bad intentions,** so the host only refuses that. It can't tell a late ID from one that it never issued, because that would need a list of all old ones.
- **Each of a task's two streams has a deadline of its own,** and an open output stream doesn't stop the time for the input stream.
- **A tunnel that never arrives ends nothing else.** For a task, the host sends `attach` (proposed). On main, the host doesn't start an `attach` by itself.
- **The host and the guest don't send a `PING`,** neither for a tunnel nor for the session.

### Frames

HTTP/2 can split and join the bytes of a stream anywhere. To delimit messages, each one in a tunnel starts with a 3-byte header: the channel, and the length in 2 bytes, big-endian. After it come 1 to 32,768 bytes. The reader checks the header before it allocates memory.

| Channel | Task | Port | Transfer |
| --- | --- | --- | --- |
| 0 | Input, to the guest | Bytes to the guest | Bytes to the guest |
| 1 | Standard output | Bytes from the guest | Bytes from the guest |
| 2 | Standard error | | |
| 3 | Status | | Status |
| 4 | Terminal size, to the guest | | |
| 255 | `[255, 0]` from the host closes the input | `[255, 0]` from the host and `[255, 1]` from the guest: nothing more comes from this side | `[255, 0]` from the host ends an upload |

**The host refuses every other combination.** The guest may only send channels 1, 2, and 3 for a task, 1 and 255 for a port, and 1 and 3 for a transfer. Another channel, a length of 0, or one above 32,768 ends the session. A status with invalid UTF-8 or one that doesn't fit its schema also ends the session (proposed).

**The guest checks a task's input stream too.** Another channel, a wrong length, a wrong terminal size, or anything but a size after `[255, 0]` resets that stream. The session goes on.

**With a terminal,** all output is on channel 1, and `[255, 0]` has no effect. Programs end their input with Ctrl-D there. Each message on channel 4 has one JSON object, with an optional trailing line break. Without a terminal, channel 4 has no effect. A busy task gets only the newest size that waits.

**The numbers are those of [Kubernetes](https://github.com/kubernetes/kubernetes/blob/bc998a1c03da86cbfa27d4904077a94ac827033f/staging/src/k8s.io/apimachinery/pkg/util/remotecommand/constants.go),** version 5 of its protocol for remote commands. afakt differs in these points:

| Subject | Kubernetes | afakt | Reason |
| --- | --- | --- | --- |
| Status on channel 3 | A `Status` object of its API | An object of its own | No Kubernetes types in the guest. It also has `truncated` and `lost` |
| Start | An empty message | The status `200` | Each message from the guest has to be an entry of the log |
| Channel 255 for a task | For any channel | Only for the input | The output ends with `exit` |
| Text form with base64 | Yes | No | Every client can send bytes |

A **task's status** is one of these JSON objects, and `exit` is always last:

```json
{"type": "truncated", "missed_bytes": 8388608}
{"type": "exit", "code": 137, "lost": false}
```

| Field | Meaning |
| --- | --- |
| `missed_bytes` | How much output from the asked `offset` is gone, because the log keeps the newest output. The next byte is that much further |
| `code` | The exit code. After a signal, 128 plus its number |
| `lost` | containerd has no record of how the task ended, so nobody knows the real exit code. There's no `code` then |

A **transfer's status** is `{"type": "end", "bytes": 1024, "sha256": "…"}`. The answer to the call must repeat both values. If the values differ from what the other side counted, the host treats the call as failed, with `transfer_mismatch`. The host also counts the bytes itself. Above its limit, it closes the tunnel and cancels the call. It never relies on the guest's limit.

### Tunnels of tasks

- **A position counts bytes of output,** across standard output and standard error, from 0. The first output message starts at `offset`, so both sides know the position without sending it.
- **The guest sends what's in the log first,** and then follows it live, with a look every 10 ms. A tunnel that opens late, or after the end of the task, misses nothing.
- **One tunnel is the writer.** Only it can send channels 0, 4, and 255. A new writer replaces the old one, whose input stream the guest resets. The guest first passes on the input that had already arrived there. The task gets each byte once and in order.
- **Up to 3 readers can be there too.** They get the same output. A reader that sends something loses its tunnel. The server only opens one for a client that wants older output than the writer's.
- **Closing a tunnel means detaching.** The task goes on, and the shim from containerd holds the task's input open. Only `[255, 0]` closes the input. When a task has to end because a person's connection broke, as with a foreground `run`, the host sends a `signal`. [Workload lifecycle](lifecycle.md#disconnects) has that rule.
- **After `exit`, the host closes the tunnel in the normal way.** That confirms the exit code, and the guest deletes the log 10 minutes later. After any other end, the next `attach` gets the exit code again. A log that nobody confirms stays until the end of the workload, or until [its space runs out](command-execution.md#logs-of-commands).
- **The host waits 1 second for the end of the stream** after an `exit`, then resets it. A reset confirms nothing.
- **The host never sends input twice.** After a break, nobody knows whether it arrived.

### Tunnels of ports

- **Each side ends its own direction** with channel 255. The host's message closes the writing side of the socket in the guest, and the guest's says that the program sends nothing more. The other direction goes on.
- **When both directions have ended, the guest closes the tunnel.** After a broken connection or an idle time that ran out, whoever notices it resets the stream.
- **A tunnel is one connection.** After a break, nothing continues, and the client connects again.
- **For UDP, later,** each message is one packet.

### Data in both directions

**Much data in both directions at once needs two streams.** For a task, the guest sends channels 1, 2, and 3 on the stream `tunnel.id`, and the host sends channels 0, 4, and 255 on the stream `tunnel.input_id`. Go's HTTP/2 server sends the permission to send more behind its own data on the same stream. If the guest writes and doesn't read, the stream stops after 64 KiB ([golang/go#82615](https://github.com/golang/go/issues/82615)). Only this one stream hangs. In a test with 30 such streams, 99% of the calls still had an answer within 3 ms. With a second stream for the other direction, 177 to 1,916 MiB came through in 3 seconds while the first one hung.

The end of a port's direction can't be the end of the HTTP/2 stream either. When a Go server ends its response, it also closes the request that it's still reading. Channel 255 lets a direction end without ending the stream.

### From the guest to the server

For a workload on a server, a command or a port also has to get from the host to the server, and on to a person. The [proxy-server connection](../../../terms/proxy-server-connection.md) works like the guest-proxy connection there. The supervisor opens its socket and [passes it on](../../../rfcs/0019-workload-trust-boundary/processes.md#sockets-that-the-supervisor-passes-on), and the proxy encrypts it. In the first version, it's the server's Unix socket, without TLS, and only model requests go over it. Inside it, **the proxy is the HTTP/2 client and opens every stream:**

| Subject | Guest-proxy connection | Proxy-server connection |
| --- | --- | --- |
| Who connects | The guest agent | The supervisor, for the proxy |
| HTTP/2 client | The guest agent | The proxy |
| Control stream | `POST /v1/control`, opened by the guest agent | `POST /v1/control`, opened by the proxy |
| Who calls | The proxy | The server, with calls such as `exec`, `attach`, `signal`, and `openPort` |
| Tunnels | One `POST` each, opened by the guest agent | One `POST` each, opened by the proxy |
| Hello and schemas | As on this page | The same format, with a hello of its own (proposed) |

- **The proxy copies message by message.** It reads each one from the guest's tunnel, checks the channel, the size, and the UTF-8 of a status, and writes it to the other tunnel unchanged. The server's parser only gets messages after these checks. The positions stay the same on both connections, because the order does.
- **The server has one writer tunnel for each task** and sends the output to all clients. To a client, the same messages go over a WebSocket without the 2 bytes for the length, because a WebSocket message already has an end.
- **Requests for models, signatures, and lookups of names** are ordinary HTTP requests on this connection, and not calls. The lookups go this way from the step for [the resolver in the server](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps).
- **What comes from afakt itself,** such as the values of credentials, network rules, and audit records, travels on the [supervisor-server connection](../../../terms/supervisor-server-connection.md). A guest that fills the proxy-server connection doesn't hold it up.
- **The proxy gives the content of an audit record,** and the [supervisor numbers, stores, and sends it](../../../rfcs/0019-workload-trust-boundary/processes.md#records-and-logs). The server is the one party that signs, and it signs its own chain.

[Command execution](command-execution.md#the-stream) has the part between the server and the person.

## Limits

### Streams

| Kind | Concurrent streams |
| --- | --- |
| Hello and control | 4. Two of them have no use yet |
| Tasks | 32: a writer for each of 16 tasks, and 16 readers |
| Ports | 32, of which 8 are for the workload's owner |
| Transfers | 8, of which 2 are in use at a time |
| [Network](network-egress.md) | 64 |
| Reserve | 4 |
| **Together** | **144**, as `SETTINGS_MAX_CONCURRENT_STREAMS` |

**Each stream has a window of 64 KiB, and the connection one of at least 9 MiB.** That's enough for all 144 windows. With less, even a small number of stalled uploads could fill the connection, and no control message would get through. The kinds are separate for the same reason: the stream's path determines its kind, and a full kind refuses the next stream even if others have space. The price is up to 9 MiB of memory for a workload. The guest sets the same values for its direction.

### Sizes and rates

| What | Limit | Afterwards |
| --- | --- | --- |
| Control message | 64 KiB, 32 levels deep | Session ends |
| Concurrent calls | `max_calls`, up to 16. `health` and `shutdown` don't count | The next one gets `too_many_calls` |
| Concurrent calls of `health` | 16 | The next one gets `too_many_calls` |
| Message in a tunnel | 32 KiB | Session ends |
| HTTP/2 frame | 16 KiB. The host announces that as `SETTINGS_MAX_FRAME_SIZE`, or else honest traffic goes over it | Session ends |
| Headers of a stream | 8 frames (`HEADERS` and `CONTINUATION`) and 32 KiB | Session ends |
| New connections | 10 a second, and 4 at a time that are still in [setup](#setup) (proposed) | The host closes more at once, on every system |
| Frames without data | 4,096 a second | Session ends |
| New streams | 512 a second | Session ends |
| `RST_STREAM`, `SETTINGS`, `PING` | 1,056, 16, and 32 a second | Session ends |
| Requests from the guest | None | Session ends |
| Retained abandoned call IDs | 4,096 oldest-first | Oldest evicted. An answer for an evicted, unknown, or duplicate ID ends the session |
| `portChanged`, and `fs.changed` | 64 a second each | The guest drops the rest and catches up |
| Pending `exec` cancel notices, including a write in progress | 16, one per occupied call slot | New calls that need a slot wait until a slot is free |

**Frames without data** include empty `DATA` frames and every other frame type besides `DATA`. A frame with data doesn't count, because the windows already limit it. At 509 MiB/s, an honest guest sends about 32,000 of those a second. Small ones can't count either: a program may send each header of 3 bytes in a frame of its own, and a counter that included those stopped honest traffic after 279 ms.

### Time

| What | Limit | Afterwards |
| --- | --- | --- |
| A control message, from its first byte to its last | None | |
| A frame in a tunnel, from its first byte to its last | 2 s | Tunnel closes |
| Writing a control message | None. A call leaves with its caller, or at its limit | The call fails |
| Writing a frame to a tunnel, other than a task's | 2 s | Tunnel closes |
| Writing a task's input or output | None | |
| Between two messages | None | |
| End of a task's tunnel after `exit` | 1 s | Tunnel gets reset |
| Opening each of a task's streams after the answer | 60 s | `404` |
| Opening a port's tunnel after the answer | 1 s | `404` |

[Silence doesn't end a session](supervision.md#unresponsive-guest), so no limit in this table does. If the guest doesn't read from the connection at all, it doesn't get the message that a tunnel has closed. That tunnel then keeps its place until the guest reads again or the session ends. Whoever was writing to the tunnel gets an error at once.

A tunnel that closes hurts nobody else. A program that doesn't read its input is slow, and not an attack. Cutting its input would lose bytes. The host waits for it as long as the session lives, and only that stream stands still. The wait also ends with the task, or when the host detaches. Output works the same way. A slow reader, such as `less`, makes the program wait. After the end of the task, the guest resets the input stream, even if nobody reads the output. It gives the exit status up to 250 ms to arrive first.

The limits on rates and times are proposals. They stopped every flood in a test with hostile guests. Tests with a slow but honest guest are still pending.

## Checks on the host

Each message goes through these steps in the proxy, in this order. A step only runs if the one before it passed:

1. **Size.** Read the length, and refuse more than 64 KiB before allocating.
2. **Scan.** Read the tokens once, with [`jsontext`](https://pkg.go.dev/encoding/json/jsontext). Refuse invalid UTF-8, broken JSON, a repeated name, more than 32 levels, and anything after the object.
3. **Envelope.** Check that it's an answer or a notification, and leave the contents alone.
4. **Match.** Find the open call with this ID, or the notification with this name.
5. **Schema.** Check the contents against the schema of the method.
6. **Decode** into the Go type, and refuse unknown fields.
7. **Rules in Go,** and only then act on it.

| What's wrong | Result |
| --- | --- |
| Too large, invalid UTF-8, broken JSON, or too deep | The session ends |
| A repeated name, an unknown name, or a wrong value, in any message | The session ends |
| An answer without a waiting call | The host drops one late answer for a retained abandoned ID. Any other answer ends the session |
| News about a task, start, or watch that the host doesn't know | The session ends |
| A request from the guest | The session ends |

**The host doesn't allow for older guests,** because the guest and the supervisor come from the same version of afakt. [C6](../../security/controls/guest-message-limits.md) has the limits.

- **Go's older `encoding/json` isn't enough.** Names match regardless of case, and the decoder takes the last of two equal ones. A guest could then show a checker one value and the program another.
- **`encoding/json/v2` isn't enough either.** The newer decoder refuses repeated and unknown names, but doesn't check lengths, patterns, or missing fields. Alone, it accepted 13 of 19 bad messages in a test. The decoder itself allows up to 10,000 levels.
- **Step 6 finds what step 5 can't,** such as the number `1e-999999999`, which the schema check takes for 0.
- **The worst message takes 3 ms and 4 MiB.** In an earlier design that allowed 100 dropped messages a second, a guest could use about a third of a CPU.
- **Logs have at most 256 bytes of an error from the schema check.** Its text can be long, and it repeats what the guest sent.
- **Nothing that the guest sends may cause a panic.** Steps 1 to 7 have a fuzz test.

The guest checks messages from the host as well. It skips step 5. These checks only find mistakes, because the guest treats the host as honest.

**Even a valid message merely contains claims.** A hostile guest can invent exit codes, times, and lists of changes. The host shows them, and never bases a permission on them.

### Rules for writing Go

These came from running hostile guests against a prototype:

- **The frame counter sits between TLS and HTTP/2.** It's a `net.Conn` that reads the 9-byte header of each frame. Go's own limits let 100,000 `SETTINGS` frames through. Because the wrapper isn't a TLS connection for Go, the server has to run with [`SetUnencryptedHTTP2(true)`](https://pkg.go.dev/net/http#Protocols.SetUnencryptedHTTP2). It only gets connections after their handshake. HTTP/1 is off on that server.
- **Put a lock around each deadline.** If a handler has returned, a call of [`ResponseController.SetWriteDeadline`](https://pkg.go.dev/net/http#ResponseController.SetWriteDeadline) crashes the process with Go 1.27.3. `SetReadDeadline` does the same. Every such call from another goroutine has to take a lock that it shares with the writes. Before returning, a handler sets the write deadline to now and marks the stream as closed under the lock, in that order. Later calls get an error.
- **A control message has no deadline,** neither for reading nor for writing. After a pause, the timer of a deadline can fire although the bytes are there already. The writer waits inside `net/http`, and each call leaves with its caller, or at its limit.
- **When a session ends, set all write deadlines to now.** Otherwise a blocked writer keeps the close waiting. The open calls have to fail over to the journal within 100 ms.
- **Data from the guest never gets to a `panic`,** or to a check that can cause one. A wrong hello or a failed handshake closes one connection.
- **Build with Go 1.27.5 or newer.** Older releases of 1.27 have a [memory error in the JSON decoder](https://pkg.go.dev/vuln/GO-2026-7038).

## Schemas

The source of all messages is [JSON Schema](https://json-schema.org/draft/2020-12), version 2020-12. The host needs lengths, patterns, and lists of allowed values for its checks anyway, and a schema states them in the contract itself.

| Path | Contents |
| --- | --- |
| `api/guest/v1/METHOD.json` | `params` and `result` of a method, such as `ContainerCreateParams` and `ContainerCreateResult`. A method of two words has a hyphen, as in `sync-clock.json` |
| `api/guest/v1/conventions.json` | Types that methods share |
| `api/guest/v1/envelope.json` | Request, notification, and answer |
| `api/guest/v1/error.json` | The error of an answer |
| `api/guest/v1/schema.go` | Puts the schemas into the binary |
| `api/guest/v1/types.gen.go` | The Go types, generated by `internal/apigen` with `oapi-codegen`. They aren't in Git |
| `internal/support/guestconn/` | The handshake and the frames of the guest-proxy connection, for both sides |
| `internal/adapter/inbound/guestconn/` | The host's end of the guest-proxy connection |
| `internal/adapter/supervisor/` | The supervisor's part, which keeps the only session of a guest and starts its container. It also passes on commands |
| `internal/guest/hostconn/` | The guest's end of the guest-proxy connection |
| `internal/support/wire/` | Scan and strict decoding, for both sides |
| `internal/support/wire/guestrules/` | The rules in Go, for both sides |
| `internal/support/wirecheck/` | The schema check with [`google/jsonschema-go`](https://github.com/google/jsonschema-go), for the host only |
| `internal/support/wirecheck/testdata/golden/` | Good and bad messages for each method |

The paths and the base of each `$id`, `https://schemas.afakt.dev/guest/v1/` are proposals.

- **The guest only links the standard library** for its messages. An architecture test keeps `wirecheck` out of it.
- **The library for the check links nothing else,** which matters in a process that reads hostile data. In a test it beat two other libraries, with 2.5 ms for the worst message against 10 and 269 ms.
- **Names of types are unique in the folder.** A type that only one method uses is in the method's file. One that two use is in `conventions.json`.
- **Each value has a limit.** The generator refuses a string without `maxLength` or `enum`, an integer without both bounds or `enum`, and an array without `maxItems`. An object lists its fields and refuses others, unless it's a [map of strings](#maps-of-strings) or has `maxProperties` and leaves the check of its fields to another schema. Each definition needs a `description`, and each field a `description` or a `$ref`. The rules are in `api/lint.json`.
- **Each enum constant in Go starts with its type's name,** such as `ErrorCodeInternal` and `SignalNameINT`. A later enum with the same value renames nothing.
- **The body in the envelope allows unknown fields,** because the schema of the method checks it. No other object in a guest message does.
- **The schemas are in the binary.** A `$ref` can't reach a file or the network.
- **A length counts characters, and not bytes.** The 64 KiB of the message limit the bytes.
- **Not tried yet:** the same schemas on the proxy-server connection.

**The generator only knows these keywords:**

- For structure: `$schema`, `$id`, `$comment`, `$defs`, `$ref`, `title`, `description`, `type`, `properties`, `required`, `additionalProperties`, `items`, `default`, `examples`
- For limits: `enum`, `minimum`, `maximum`, `minLength`, `maxLength`, `pattern`, `minItems`, `maxItems`, `uniqueItems`, `minProperties`, `maxProperties`, `propertyNames`
- For the names of constants in Go: `x-enum-varnames`, on an integer

`oneOf`, `if`, and `format` aren't on the list. What needs them becomes a rule in Go, with a test for each.

### Maps of strings

A map of strings is an object with free keys, such as labels. It's a `map[string]string` in Go. Guest messages have none. In other schemas, the generator takes one only with all three limits:

- `maxProperties` caps the number of entries, at 10,000 or less.
- `propertyNames` takes only a `pattern` for the keys. The pattern starts with `^`. A key's length has a limit only if the pattern sets one.
- `additionalProperties` takes only a `type` of `string` and a `maxLength` for the values.

A map has no `properties`, `required`, or `minProperties`. The published schema keeps `propertyNames`. The OpenAPI document leaves it out, because OpenAPI 3.0 doesn't have it.

### Shared types

| Type | Form |
| --- | --- |
| `RequestId` | `c_` or `g_`, and a ULID |
| `Meta` | The object `_meta` |
| `ContainerName`, `Name` | A DNS label, up to 63 characters. `Name` is for volumes and add-ons |
| `Digest` | `sha256:` and 64 hex digits |
| `Path` | Absolute, up to 4,096 characters |
| `EnvVar` | `NAME=value`, up to 32,768 characters |
| `TunnelId` | `t_` and a ULID |
| `ObjectId` | The full ID of a Git object: 40 or 64 hex digits |
| `Checksum` | The SHA-256 of a transfer: 64 hex digits |
| `ExecTunnel` | `id`, `input_id`, and `offset`. For tasks |
| `PortTunnel`, `TransferTunnel` | `id` only |
| `Command` | `args`, `env`, and `dir` |
| `TtySize` | `width` and `height`, each 1 to 65,535 |
| `PortRanges`, `GuestPorts` | Up to 256 ports or ranges, and the object `ports` around them |

## Versions

**The guest agent, the supervisor, and the proxy come from the same release.** The guest agent isn't part of the VM image. The supervisor puts its own copy into the [files that the guest boots from](vm-images.md#files-from-the-host). When somebody updates afakt, a running workload keeps all three until it ends. A [suspended one](instances.md#idle-conversations) can't go on with the supervisor of another release. The worker then deletes its saved memory, and the next instance boots from its disks.

For that reason, afakt has no code for two ends that don't match:

- **The host compares the builds in the hello** (proposed). If they differ, it returns `426`, the guest powers off, and the workload doesn't start. The person deletes it and starts again.
- **The host and guest don't negotiate.** The hello has no list of versions or optional features, and each message has one form.
- **Both sides refuse unknown fields.** A guest that ignored a new security setting would run a container with fewer limits than the host asked for.
- **A change replaces the old form everywhere at once.** Update the schema, both sides, and the test messages in one pull request.
- **`/v1/` is part of each path,** and the host serves nothing else.

The VM image does have a release of its own. [VM images](vm-images.md#contract-with-the-guest-agent) has the check for that.

## When something fails

![The guest agent dials and does TLS, in which it checks the host's certificate of the workload. After the hello with the build and boot ID, the agent gets 200 with the limit on calls. It then opens the control stream. The proxy sends a clock sync. To run a command, it sends an exec call with a task ID and a tunnel ID. After answering, the guest agent opens the tunnel and sends output entries 0 to 41. When the connection breaks, the guest agent connects again with the same boot ID. Next the proxy syncs the clock and requests an attach from entry 42 with a new tunnel ID. In reply, the guest agent sends output from entry 42 and the exit code. The proxy closes the tunnel to confirm it.](./vm-control-api-session.d2)

**Either everything of a session is there, or nothing.** The session ends when the connection breaks, the control stream ends, a newer session takes over before the control stream has opened, or the guest breaks the protocol or goes over a limit on what it sends. Silence doesn't end it. [Supervision](supervision.md#unresponsive-guest) describes what the host and the guest do then, and when the instance counts as `Lost`.

| Who | What happens when a session ends |
| --- | --- |
| Guest agent | Starts its watchdog of 30 s and dials again every 100 ms. Tasks run on with open inputs, and their output goes to the logs. It keeps answers that it couldn't send |
| Proxy | Stops waiting on the dead connection within 100 ms. It keeps each open call by its ID, and the last position of each task. The virtual machine runs on |
| Worker, server, and people | See the call as open, and not as failed, while the guest agent dials |
| Work that a call has started | Goes on to its end, such as a setup script. The guest keeps the answer |

- **The watchdog runs until the host accepts a control stream,** and connections that don't get that far have no effect on it.
- **After another boot ID,** nothing continues. Every open call fails with `guest_rebooted`, and the instance is `Lost` (proposed).

After the new hello with the same boot ID, the proxy goes in this order:

1. Send `syncClock`.
2. Wait 1 second for answers that the guest still has from the last session. The guest sends them on the new control stream.
3. Deal with each open call:

| Open call | What the proxy does |
| --- | --- |
| A task that has started | `attach`, from the position after the last byte. Each byte arrives once |
| A start of a task or container without an answer | The same call with the same ID |
| `workspace.hydrate` | The same call with the same ID. The guest returns results from memory or from `hydrated.json`, or once the work has finished. A fetch that was running fails with the session, and the call with it. If the notification went out on the dead connection, it sends it again |
| `workspaceDiff`, `extractChanges`, `workspace.archive`, `workspace.export`, and the reading `fs.*` calls | A new call with a new tunnel. A transfer always starts from the beginning |
| `workspaceStatus`, `signal`, `shutdown`, and other calls that are safe to repeat | A new call |
| `watchPorts`, `fs.watch` | A new watch. Its result replaces the list on the host. For files, the client lists them again |
| `openPort` | Nothing. The connection is gone, and the client connects again |
| A changing `fs.*` or `git.run` | The same call with the same ID. If the guest agent has restarted since, it fails with `unavailable` (proposed) |

**The guest remembers the last 64 calls** with their answers. If an ID comes again, it sends the stored answer, or waits for the work that's under way. It never starts the work twice. The guest agent loses this memory on restart, and `agent_starts` shows that.

### Mistakes and attacks

An honest guest can be slow, but it doesn't break the format. The host tells these cases apart:

| Kind | Examples | Counts as a violation |
| --- | --- | --- |
| Time ran out | No hello after the handshake | No |
| Late, repeated, or unknown | A tunnel after its time, with a reused ID, or with one that the host never issued | No, and the session stays |
| Wrong format | A message above 64 KiB or outside its schema, invalid UTF-8, an unknown channel, a length of 0 | Yes |
| Wrong order | A stream before the hello, a second control stream, `GET` on the control path, a request from the guest | Yes |
| Too much | Frames above their rate, or an answer without a pending or retained abandoned call | Yes |

Each violation ends the session, and gets an [audit record](../audit/actions.md#life-of-a-workload) with the workload and the launch. **The third one in 10 minutes puts the workload into [quarantine](containment.md).** The supervisor counts them, and starts again with each boot (proposed).

**In an [egress block](containment.md#egress-block), the session stays:**

- The host answers new streams to the network with `403`: `CONNECT`, UDP, and `/dns-query`. It resets the open ones with `CANCEL`.
- The control stream, tasks, transfers, and port tunnels go on. A port tunnel is a connection into the workload, and not out of it.

**In a [quarantine](containment.md#quarantine), the session ends:**

- The host pauses the machine first, and then closes the connection without `GOAWAY`, which would only warn the guest.
- Every open call fails with `quarantined`.
- No call from this page takes part, because each of them would depend on the guest.

## Tests that have to pass

Most of them need a hostile guest: a program that completes the handshake and then breaks one rule. It runs on each hypervisor. The third column says what a prototype has shown, using a local connection without a virtual machine.

| Test | What has to happen | Prototype |
| --- | --- | --- |
| **Setup** | | |
| One connection stops before TLS, and another breaks off in the handshake | An honest guest still gets its session at once | The refusal of a wrong certificate from the guest passed on the main branch. The times come from a prototype with a shared secret instead of certificates: 0 ms, and 3.9 s without the rule |
| A guest that doesn't offer the hybrid key exchange | The host refuses it | Not tested |
| 8 more connections with 100 unfinished hellos each | The host refuses them all, and the number of goroutines goes back to normal | Passed |
| A second hello | `409` | Passed |
| A slow first hello, a stream before the hello, and a new hello that closes older connections | The rules from [Setup](#setup) | Not tested |
| A hello with another build | `426`, and the guest powers off | Not tested |
| **Control stream** | | |
| A length, and then one byte at a time | The session stays, and each call fails at its own time limit | Not tested |
| A guest that never reads, or keeps its window at 0 | The same, and the use of memory and goroutines on the host has a limit | Not tested with a hostile guest |
| A second control stream, or `GET` and `PUT` on its path | The session ends with one violation | Passed |
| Repeated names, and names in capitals | The session ends | Not tested, and an earlier version dropped them |
| Floods of bad notifications, unknown answers, and cancels | The session ends | 52 to 197 ms |
| A repeated answer | The session ends | Passed on the main branch |
| An ID of `null` | The session ends | Not tested, and the session stayed in an earlier version |
| A request from the guest | The session ends | Passed on the main branch |
| The table of methods that a guest may call | It's empty | |
| **Frames** | | |
| Floods of resets, empty `DATA`, `SETTINGS`, and `PING`, header frames above the limit, and a frame that's too large | The session ends within 100 ms | 51 to 78 ms |
| Floods of resets, header fragments, and `SETTINGS`, with a stalled transfer and a flooded task tunnel in parallel | The guest has a new session before its watchdog ends | Not tested |
| Honest output at full speed | The session and streams continue | 509 MiB/s |
| An honest, large upload to the guest | The session and streams continue. The guest sends a high number of `WINDOW_UPDATE` frames, which count | Not tested |
| A real guest floods the network, on each hypervisor | The control stream answers within twice its normal time plus 1 ms, until the flood ends the session | Not tested with network traffic. In 63 other cases with a hostile guest on real hypervisors, the first version failed 18. The corrected one passed 60, but only without a virtual machine |
| 142 open streams, and 300 at once | The session and streams continue. The host refuses 158 of the 300 | Passed |
| **Tunnels** | | |
| An ID that the host never issued | `404`, and the session stays | Passed for tasks and transfers |
| A repeated ID, and one that comes too late | `404`, and the session stays | Passed for tasks and transfers |
| A wrong channel, a length of 0 or above the limit, and an `exit` that isn't UTF-8 | The session ends with one violation | Passed for tasks and transfers. Not tested for ports |
| A message in a tunnel, one byte at a time | Only this tunnel closes | Passed |
| A program that doesn't read its input | Only its input waits, and no other stream. The program runs on | Passed |
| A guest that doesn't end the stream after `exit` | The host resets it within 1.1 s | 1.0 s |
| Uploads whose answers nobody reads | Only those tunnels hang, and their writers return in time | Passed |
| Each direction of a port ends first | The other one goes on | Not tested |
| **After a break** | | |
| The tunnel breaks in the middle of a command, and then the whole session | `attach` continues, with no entry missing or repeated, and the input is still open | Not possible yet, because a task has only [one pair of streams](#in-the-first-iteration) |
| A call is open when the session ends | Its wait ends within 100 ms | One case waited for 2 s, and nobody knows why yet |
| Something sets a deadline after the handler has returned | An error, and no crash | Passed |
| **Transfers** | | |
| More bytes than the host allows, also for `workspace.archive` and `workspace.export` | The host cancels the call | Passed for `workspaceDiff` |
| A transfer that breaks off, stalls, or has a wrong size or digest | The call fails by its time limit | Passed for `workspaceDiff` |
| `workspace.hydrate` fails, or its time runs out | The host destroys the virtual machine | Not tested |
| `extractChanges` and `fs.read` on a folder with a clone and an absolute link | The archive has the other files, and `left_out` is 2 | Not tested |

- **During all these tests,** 99% of the calls need at most twice their normal time plus 1 ms, until the session ends. See [Open questions](#open-questions).
- **The parts that read messages and frames have fuzz tests.** Before the first release, each runs for an hour without a finding. To date, only one has run, for five minutes.
- **Test each rule in Go,** as well as each good and bad message in `golden/`.
- **No test may end the proxy's process.**

## In the first iteration

On `main`, local workloads on a Mac use this connection. [The path of a command](command-path.md) traces it. These have no proxy yet, and the supervisor reads the guest's messages itself.

At the host's end are sessions, calls on the control stream, and the two streams of a task. On its side, the guest opens a session, and returns results for the host's calls, at most 16 at once. For each connection of a program, the guest opens a network tunnel with `CONNECT`. The supervisor connects it to a public address, or to the model proxy for `llm.afakt.internal` in a workload with an LLM profile. In the hello, the guest sends only `session_seq` so far, and the host's answer is empty.

- **The guest signs in within a minute.** The supervisor waits up to one minute for that, and then closes the port of the virtual machine. The session goes on without the port. The guest may try more than once, but the first refused certificate or broken rule ends the wait. The guest gives up after a minute too. Once its session is over, it never signs in again. If the port closes before the sign-in, the virtual machine counts as ended.
- **The container starts right after the sign-in.** The host sends `syncClock` first, asking for `timeout_ms` of 5,000 ms and waiting up to 6 seconds (the guest's protocol default remains 1 second). If the guest is late, the host waits for 100 ms and repeats the call with the current time. Then come `container.create` and `container.start`, unless the main process waits for a client. The clock and the container share a limit of 20 seconds. If that budget runs out on a late clock, the error says `the computer may be busy`. After an error, the host ends the session.
- **A refused sign-in says why.** The error has the reason from the TLS handshake in quotes, because it can contain text from the guest.
- **A lost main process ends the guest's use.** The supervisor takes the exit code from `container.exited`. If the guest reports the main process as `lost`, there's no code, and the workload can't go on.
- **A task's output has its own stream.** The guest sends the output of a command, and its exit code last. If the guest couldn't store some output, for example because its disk is full, it sends what its log still has. The stream then ends without an exit code, which the host takes for an error and never for a success. A reader that pauses holds up its stream, without a time limit, and gets the whole output.
- **A task's input has a second stream.** On it, the guest takes the command's input, the signal that the input has ended, and terminal sizes.
- **Opening the streams:** a task has one pair of streams, which the guest opens when the task starts. It ignores `offset`, and nobody can connect to the task again. `container.create` accepts `tty` and `stdin` (`tty: true` requires `stdin: true`), and `container.start` accepts `tunnel` and `tty_size`. A container with `tty` or `stdin` fails `container.start` with `tunnel_required` without a `tunnel`, and `tty_size` without `tty` fails with `no_terminal`. When an older VM image answers `streams_unsupported`, the supervisor reports `the workload's image is too old for a terminal` (with reason `image_too_old` on `attach`), without exposing the raw text. Any `TERM` value comes from the host in `env`. If the guest doesn't open a stream of a command within 60 seconds of its answer, the host gives up on that stream. Without the output stream, it gives up on both. A guest that pauses for longer than that right after its answer is the one exception to the rule that commands wait: the command runs without a reader for its output. The client then gets an error, and never a success. If only the input is missing, the host cuts off a client that sends some, because the command could wait for it forever.
- **A transfer has one stream,** which the guest opens when it has checked the state of the workload. The time of the whole call ends a stalled one, and frames don't have a limit of their own there yet. If the tunnel ends without a status, the host still waits for the answer, which says why.
- **At most 64 commands can be open at once.** Each command takes two of the session's 144 streams. The main process needs two as well, and the control stream takes one. The host refuses one command more with `too_many_tasks` (`-32004`) before it sends anything. A command counts until both of its streams are free again. That can take a second after its end, and longer if the guest has stopped reading.
- **`attach` starts a main process that waits for a client.** The host sends `container.start` with a `tunnel` (and optional `tty_size` when the container has a terminal) then, once. The supervisor refuses `tty_size` with `invalid_params` if the container has no terminal. The answer is always `next_offset: 0` and `exited: false`, the state before the start, so the exit code is only in the stream. The start goes on if its client leaves, and then nobody gets the output. Any other `attach` fails with `not_attachable` (`-32003`). A `signal` to the main process waits for the start. If the guest refuses the start, the client gets the guest's error, and the workload can't go on.
- **The end of the main process arrives twice, in any order.** Its client gets the exit code from the stream. For the supervisor, only `container.exited` counts.
- **Calls:** the calls so far are `health`, `syncClock`, `container.create`, `workspace.checkout`, `container.start`, `workspaceDiff`, `exec`, `attach`, `signal`, or `shutdown`. Of these, `health`, `syncClock`, and `shutdown` have their default time limit, [`workspaceDiff`](#workspacediff) has 1 minute, and the others wait. For `syncClock`, the host honors a positive `_meta.timeout_ms` up to the 5-second ceiling and adds 1 second of slack. The other methods don't honor `_meta.timeout_ms` on the host yet. When a caller stops waiting for the answer to a sent `exec`, the host sends [a cancel notice](#cancel-and-time-limits) and keeps the call's slot until it writes the notice. Other calls run on. In the guest, a canceled `exec` keeps its place until its start is over. If containerd hangs, that lasts until the session ends.
- **Commands:** the guest starts process 1 and commands beside it when the host calls. The supervisor serves `exec`, `attach`, `signal`, and `health` on the control socket, for one request in each connection. When the client goes away, the supervisor gives up the request. Each `exec` needs a `tunnel`, and the guest compares no requests. It refuses an ID with `task_exists` as long as the process runs, its streams are open, or something that it left running holds its output. After that, the ID is free again, unless containerd refuses to delete the process.
- **The `HOME` of a command is the run user's,** also when the main process runs as another user. It comes from the image's `/etc/passwd`, and is `/` if the run user has no entry there. A `HOME` in the container's `env` replaces it, and one in the command's own `env` replaces both.
- **Signals:** after `shutdown`, the guest refuses `signal` like any other call. If the process still starts, the signal waits for that. It succeeds without an effect if the process has ended and its ID is still in use.
- **A repeated `container.start`:** if the first request still runs, the same one waits for it. The answer is then `started: false` or the first one's error. The host drops a first late answer to an abandoned start without clearing the expected exit, while a second answer ends the session.
- **Starts during a shutdown:** the guest first refuses new starts and cancels the ones in progress. It ends each process that starts after that. Only then does it end all processes and save the disk, and `saved` has only `workspace`. A start that hangs is an error, so that a save can fail in time. It's an error too if containerd couldn't end the process of a failed start, because that may still run. Each new try to stop also tries again to end it.
- **At the end, the supervisor sends `shutdown` once,** with a grace period of 500 ms. It waits for at most 10 seconds in all. An answer with `workspace` in `saved` is the only one that counts as a save, and the host then ends the session. Any other result is an error that leaves the session open, and the workspace may or may not be on its disk. The supervisor on a Mac then turns the virtual machine off anyway.
- **Regular health checks tell the log about silence.** The supervisor writes one line when the guest stops answering, and another one when it answers again. An error is an answer too. The usual wait is five seconds. After each check without an answer, the next one waits a quarter longer so a guest that comes back has fewer late answers to send.
- **A live clock correction follows an answered health check.** The guest has one second to set the time and the host waits up to two seconds. The host accepts a successful answer if the sample is less than two seconds old and the elapsed wall and monotonic times during the call differ by less than one second. An error or a stale answer leaves the correction due after the next health answer. If the guest refuses the clock for a reason other than a timeout or `too_many_calls`, the supervisor logs one line for that episode until a later correction succeeds.
- **Checks:** the host keeps up to 4,096 sent-and-abandoned call IDs (evicting the oldest first). It drops one late answer for each retained ID without clearing expected container exits, and any unknown, evicted, or duplicate answer ends the session at once. The host also takes `container.exited` from the guest, for a `container.start` of this session and its container. A message that doesn't fit its schema, or anything else from the guest, ends the session.
- **The session that opens its control stream first is the only one.** When it ends, the supervisor first gets the exit reports that had arrived, and then learns of the end. Whoever reads a command's output still gets everything that had arrived, with the exit code.

Other methods and notifications are still to come.

When a call fails, `message` has the text of the guest's own error, cut to 2,048 bytes. A call that panics gets a fixed text. The guest logs the place of the panic and the value's type. It leaves out the value itself, because that can contain a credential.

The guest's side runs inside today's `afakt-guest-init`, and moves to `afakt-guest-agent` together with [s6](vm-init.md). Until then, this program is PID 1, and a crash in it ends the virtual machine. After networking come the calls for files, Git, and workspaces.

## Open questions

- **Do main processes need streams of their own?** Their output goes over the guest-proxy connection too, and the table in [Streams](#streams) counts none for them. Since a launch is also a main process, a workload with a large number of containers could use up the streams for tasks and cause `exec` to fail. Recommendation: a row of 32 streams for main processes. Give one to each main container and sidecar. A spec with more is invalid, so the 128 containers that the [workload spec](spec/rules.md#limits) allows become fewer. The total becomes 176 streams, and the window of the connection 11 MiB (proposed).
- **Are the limits right for slow, honest guests?** Recommendation: keep the proposed ones, and measure with a busy guest and a slow reader before the first release. A large upload to the guest needs a test too, because the guest then sends a high number of `WINDOW_UPDATE` frames, which count. In an earlier measurement before the host tracked abandoned call IDs, dropped messages at a high rate slowed calls to 3.1 ms before the session ended, with 2.6 ms allowed, and a burst below 200 would have ended it sooner. It's also open whether honest, large output on other streams has to meet the number for the time of calls, because it raised that time by a small number of milliseconds.
- **What happens to news from a watch after the host has ended it?** The guest can send it before it reads `unwatchPorts` or `fs.unwatch`, and an honest guest would then lose its session. Recommendation: a watch ends for the host when the guest's answer to that call arrives. After its answer, the guest doesn't send news of the watch anymore. Until then, news still counts, within its rate. News after the answer ends the session.
- **Do all methods get a group in their names?** `workspace.hydrate` and `container.start` have one, and `workspaceStatus`, `workspaceDiff`, and `exec` don't. Recommendation: yes, before the first schema is in the code, because a later change touches both sides.
- **Which tunnels need two streams for data in both directions?** A task has two. Recommendation for ports: one at first. The pair would count as one of its 32. Decide when somebody measures a port that stops because of it.
- **What does the host compare in the hello?** Recommendation: the build, because both programs come from one release anyway. A number for the protocol would need a change by hand with each new field, and somebody would forget it.
- **How do events from an agent's harness get to the host?** They could be another status on channel 3 of the launch, or a notification. Recommendation: channel 3. The log then keeps them in order with the output, and `attach` repeats them. The schema has to be there before the server reads them.
- **How does the server learn which input reached an agent's program before a break?** This page doesn't answer that, and sending input twice could repeat a request. Recommendation: answer it together with the events, before the first agent session.
- **Which schemas and hello does the proxy-server connection use?** Its control stream and its tunnels work like the ones here, and that's settled. Recommendation: the same schemas for the calls that go through to the guest, and a hello of its own. Nobody has tried it.
