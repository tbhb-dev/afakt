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

A host and its guest share one connection. The guest dials it, and does the Transport Layer Security (TLS) handshake as the client. From then on, **the guest is the HTTP/2 server** on that connection, and the [workload proxy](supervision.md) is the client. Over it, the host has the guest create containers, run commands, and shut down. In return come answers, output, and a report of each connection that a program makes to the network. Bytes of those connections go over the same link. This page defines the contract.

Each of its requests is an ordinary HTTP request. [`api/guest/v1/index.yaml`](../../../../../../../../api/guest/v1/index.yaml), with its `paths/` and `schemas/`, describes them in OpenAPI. Because those files have the fields and their limits, this page doesn't repeat them. You find the guest's handlers in [`internal/httpapi/guest`](../../../../../../../../internal/httpapi/guest/handler.go), and the host's client is in [`internal/guestclient`](../../../../../../../../internal/guestclient/session.go). [RFC-0019](../../../rfcs/0019-workload-trust-boundary/processes.md#needs-of-the-guests-http-api) has the design around them.

Why swap the sides after the handshake? In HTTP/2, [only the client starts a request](https://www.rfc-editor.org/rfc/rfc9113), and the host is the side that asks.

The contract rests on these principles:

- **A guest can be hostile.** Whatever it sends, the host may at worst close the connection. For that reason, everything from the guest has a size limit, a time limit, and a check.
- **Dialing is the guest's job.** Its host never connects to it, and it doesn't listen for one.
- **Nothing that the guest says allows an action on the host.** Each request is the host's. A guest can fail to answer, or make up its output. Its report of a connection goes through the same rules as any other. It can't start a command, open a port for somebody, or get a file from the host.
- **A break in the connection can happen at any time.** In the design, work in the guest goes on, and each side finds out what happened and continues. That [isn't built](#a-broken-connection).

[Workload model](model.md) defines the terms. This page describes the *guest-proxy connection*. On it, the host sends each *request*, and the body of a request or of its answer can be a *stream* without a set end.

![The workload proxy on the host and the guest agent in the guest share one HTTP/2 connection, which the guest dials. The proxy starts each request on it. On the connection are the hello, requests with JSON for the clock, containers, commands, and shutdown, a stream for each direction of a task, one stream that reports the connections of programs, two streams for each of those connections, and the patch of the workspace.](./vm-control-api.d2)

## Which program speaks which

afakt has two sets of programs for now. Only the new ones, most of whose names end in `-next`, speak this API.

| | This API | The older contract |
| --- | --- | --- |
| In the guest | `afakt-guest`, which `afakt-guest-init-next` starts and waits for | `afakt-guest-init` |
| On the host | `afakt-workload-proxy-next`, which holds the connection and sends every request, on the orders of `afakt-workload-next` | `afakt-workload`, which has no proxy |
| Port on the [vsock](https://man7.org/linux/man-pages/man7/vsock.7.html) socket | 29174 | 29173 |

In the older contract, which local workloads of `afakt` use, the guest is the HTTP client. It opens `POST /v1/control` for JSON-RPC 2.0 messages in both directions, a stream for each tunnel, and a `CONNECT` stream for each connection to the network. Its schemas are the `*.json` files in `api/guest/v1`, and this page leaves the rest of it out. For what happens to one command there, read [The path of a command](command-path.md). Its guards are the controls [C5](../../security/controls/one-connection-per-boot.md) and [C6](../../security/controls/guest-message-limits.md).

The new programs use only part of the API so far:

- On the supervisor's orders, the proxy sets the clock, and creates and starts the main container. It takes the container's input from the supervisor, and sends back its output and its end.
- Signals, health checks, and the save at the end are orders too.
- `exec` and `attach` get a refusal, and no program requests a patch.
- Connections of programs go through the proxy.

## Connection

| Layer | Choice | Reason |
| --- | --- | --- |
| Socket | vsock, to context ID 2. On Windows, a [Hyper-V socket](https://learn.microsoft.com/en-us/windows-server/virtualization/hyper-v/make-integration-service) | It works without a network device |
| Encryption | Transport Layer Security (TLS) 1.3 with the [protocol name](https://www.rfc-editor.org/rfc/rfc7301) `h2`, without session tickets | The guest's check of its host depends on it, and it hides the traffic from other processes on the host |
| Streams | [HTTP/2](https://www.rfc-editor.org/rfc/rfc9113). The guest is the server | Go's standard library supports concurrent streams with flow control on one connection |
| Requests | Ordinary HTTP with JSON, in OpenAPI | The same form as afakt's other APIs |
| Bytes | The body of a request or of an answer, one for each direction | A slow reader only stops its own stream |

**Everything is plain HTTP/2 from Go's standard library,** without WebSocket. Go refuses the `:protocol` header that WebSocket over HTTP/2 needs.

### Setup

| Step | What happens | Time limit |
| --- | --- | --- |
| 1 | The guest agent dials every 100 ms until the host has said hello | 1 minute, after which the guest powers off |
| 2 | The supervisor accepts the socket, and passes it to the proxy without reading it | |
| 3 | TLS, with the guest as the client. Each end shows its certificate of this boot | 4 s on each end |
| 4 | The proxy starts HTTP/2 as the client, and sends the [hello](#clock-and-health) | 2 s for each |
| 5 | The proxy requests the [report of connections](#connections-of-programs), and tells the supervisor that the guest has signed in. On the supervisor's orders, it then sets the clock, and creates and starts the container | See [Time](#time) |

- **Each end accepts one certificate,** byte for byte. In the boot files, the guest finds the host's certificate, and its own with the key. It reads and then deletes them. After that, the key is only in memory. The host knows the virtual machine from its socket, and doesn't learn which program in the guest has connected.
- **Each end refuses a handshake without the hybrid key exchange** [X25519MLKEM768](https://pkg.go.dev/crypto/tls#X25519MLKEM768), which also holds against a later attack with a quantum computer.
- **A refused guest can't send anything to the HTTP/2 layer,** because the handshake comes first.
- **A guest has one connection for each boot.** It stops dialing once it has heard the hello. Until the proxy reports a sign-in, the supervisor [passes each new connection on to it](../../../rfcs/0019-workload-trust-boundary/processes.md#sockets-that-the-supervisor-passes-on), at most ten a second, and the proxy tries at most four at a time. A guest that connects and says nothing then doesn't delay the next one. After the sign-in, the port closes. A guest that signs in and then breaks the protocol doesn't get another try.
- **Silence doesn't end a connection.** No HTTP/2 `PING` checks whether the other end is alive. A busy or sleeping computer is silent too, and ending its session would lose work.
- **Later, only the host shows a certificate,** and the guest [checks the certificate of its workload](../../../rfcs/0023-spiffe-identities/changes-and-plan.md#steps).

## Requests

For each group of requests, this part says what it's for and who asks. It also gives the order, and what a repeat or a break does. Both ends refuse unknown fields.

![The guest agent dials and does the TLS handshake, and checks the host's certificate. The workload proxy then sends the hello and the request for the report of connections. It then tells the supervisor that the guest has signed in. On the supervisor's order, the proxy sets the clock and creates a container. On the next order, it starts the container and asks for the output of its main process, which it passes to the supervisor with the exit. When a program connects, the guest reports it, and the proxy opens two streams. At the end, the supervisor orders the save and the proxy sends the shutdown request. Once the disks are saved, the guest answers. A second part, marked as planned, shows a break. The guest dials again, the proxy says hello and sets the clock, and then asks for the output from the next position.](./vm-control-api-session.d2)

### Order

Some requests need another one first:

| Once this has happened | These work |
| --- | --- |
| The hello | Health, the report of connections, shutdown, and the clock, followed by creating a container |
| A container exists | Starting it, and waiting for its end |
| It has started | Commands, signals to it, and the requests of its main task |
| A command has started | The requests of that task |
| The main process has run and ended | The patch of the workspace |
| A shutdown has arrived | Nothing |

Out of order, a request gets `container_not_running`, `no_such_container`, `no_such_task`, `container_running`, or `workspace_not_ready`.

### Who asks

Every request to the guest comes from the proxy. It sends the hello and handles the connections of programs on its own. For anything else, the supervisor gives it an order, as a request of [an API of the proxy](../../../../../../../../api/workloadproxy/v1/index.yaml), on a socket pair that only these two processes have an end of. That way, the supervisor reads nothing from the guest, as [RFC-0019](../../../rfcs/0019-workload-trust-boundary/processes.md#who-does-what) has it.

Because all callers look the same to the guest, the host is to check who asks before the proxy sends a request. In this table, names that start with `workloads` and `workspaces` are permissions on the server.

| Requests | Caller |
| --- | --- |
| Hello, connections | The proxy itself |
| Containers | The proxy, on the supervisor's orders |
| Health | The proxy and the worker |
| Commands and their tasks | The worker for its own steps. Others need `workloads.exec`, `workloads.execs.attach`, or `workloads.execs.signal` |
| The patch of the workspace | The proxy, on the supervisor's order at the end of an instance (proposed), and the worker, for the workload's `diff` |
| Shutdown | The proxy, on the supervisor's order at the end of an instance |

### Failed requests

A failed request has a status and an [error](../../../../../../../../api/guest/v1/schemas/Error.yaml). The host acts on the status and the reason, and never on the message.

| Status | Meaning | Reasons that the guest uses |
| --- | --- | --- |
| `400` | The request is wrong | `invalid_params`, `unknown_user`, `duplicate_id`, `task_id_required`, `no_terminal`, `bad_signal`, `bad_offset`, `bad_from` |
| `404` | Not found | `no_such_container`, `no_such_task`, `no_output`, `no_such_connection`, `no_transfer` |
| `409` | Exists already | `container_exists`, `task_exists` |
| `412` | The state doesn't allow it | `container_not_running`, `container_started`, `container_running`, `workspace_not_ready` |
| `429` | At the limit | `too_many_calls` |
| `499` | Canceled | `canceled` |
| `500` | The guest failed | `internal`, `settimeofday_failed`, `save_failed`, `result_too_large`, `network_names`, `network_dns`, `network_resolver`, `network_capture`, `network_setup` |
| `503` | Not available | `shutting_down`, `session_lost` |
| `504` | Out of time | `deadline_exceeded` |

The guest cuts a message to 2,048 bytes. The host keeps 256 bytes of it, quoted and marked as the guest's words. If a handler panics, the guest logs the place and the kind of value, and never the value itself, which can have a secret.

When an order of the supervisor fails, the proxy says why. It passes on the guest's reason and message if the guest answered with an error, and otherwise makes a reason itself: `too_many_requests`, `guest_slow`, `session_ended`, or `relay_failed`.

### Cancel and time limits

`/v1/calls/{id}/cancel` cancels a command's start or a patch, which are the two requests that the host names with an ID.

- **The host sends it when it gives up** on one of them without an answer. Either its time limit ran out, or its own caller left.
- **For a command,** the command doesn't start, or the guest kills its process group. If its first process has ended already, what it left running goes on.
- **For a patch,** Git ends, and the guest deletes its temporary files before it answers.
- **It doesn't detach anyone.** Open streams of tasks go on.
- **It never cuts a save short,** which goes on to its end.
- **A repeat does nothing more.** The guest doesn't count it toward the calls.

The guest never cancels anything, because it doesn't ask the host for anything. Each request also has a [time limit](#time) on the host, and the guest has shorter ones for some, so that it can say that its time ran out.

### Clock and health

`/v1/hello` is the proxy's first request on a connection. It tells the guest that the host is there, after which the guest stops trying to reach it. With no fields to compare, a repeat does nothing more.

To set the guest's clock, the proxy sends `/v1/clock` before it creates the container, with the time at which it writes the request. A repeat is safe. To keep the [clock right after a sleep](../../../../../../requirements/supervisor/clock-after-sleep.yaml), the host is also to repeat it after a health answer when the elapsed wall and monotonic times differ by at least one second (planned). Today, the proxy sets the clock once.

`/v1/health` says whether the guest's agent works. Commands don't hold it up, because its count of calls is separate. A missed answer leaves the session open. The `containerd_ready` field is always false so far, because the guest doesn't ask containerd.

When the connection breaks, these requests end with it. In the next session, the host sends the hello and the clock again.

### Containers

`/v1/containers` creates a container and starts nothing, `/v1/containers/{name}/start` starts it, `/v1/containers/{name}/exit` waits for its first process to end, and `/v1/containers/{name}/signal` signals that process. For now, a guest has room for one container.

- **The host resolves the settings** before it sends them, including those that depend on policy or on the image's configuration, and the guest uses them as they're sent. The restart policy, probes, and the order of containers stay on the host.
- **Creating again with the same values succeeds.** Other values get `container_exists`. A repeated start with the same values waits for the first one and answers `started: false`. Others get `container_started`. After a failed start, the host can try again.
- **The wait for the end may come before the start.** Its headers arrive at once, and the body when the process has ended, after hours if need be. Asking again gets the same answer.
- **A signal that's repeated arrives again.**
- **The whole request is at most 64 KiB.** When somebody creates a workload, the server refuses a spec whose request wouldn't fit (planned).
- **The answer to creating has the limits that the guest applied.** The host compares them with what it sent (planned). That finds mistakes in afakt, and proves nothing about a hostile guest.
- **The exit is only the guest's claim,** so rules and bills don't depend on it.
- **After a break,** the host repeats creating and starting with the same values, and asks for the end again (planned).

A schema can't state all the rules. The guest [checks these in Go](../../../../../../../../internal/httpapi/guest/rules.go):

1. With `hold`, there's no `args`, `working_dir`, or `security.main`, and `tty` and `stdin` are false. Without it, all three are there.
2. `tty` needs `stdin`, and a terminal size at the start needs a task ID.
3. `working_dir` is a clean path.
4. No argument, variable, or path has a NUL.
5. `ca_certificate` is one certificate of an authority in Privacy-Enhanced Mail (PEM) format, without other text.
6. The time of the clock has the form of [RFC 3339](https://www.rfc-editor.org/rfc/rfc3339).

These checks only keep mistakes of the host out of the guest, which trusts it.

### Commands and tasks

A *task* is a process with a log: a container's first process that started with a task ID, or a command. `/v1/execs` starts a command. The rest work on a task by its ID:

| Path | Does |
| --- | --- |
| `/v1/tasks/{id}/output` | Streams the output from a position, and then the exit |
| `/v1/tasks/{id}/input` | Streams bytes to the input |
| `/v1/tasks/{id}/input/end` | Ends the input |
| `/v1/tasks/{id}/tty-size` | Sets the size of the terminal |
| `/v1/tasks/{id}/signal` | Sends a signal |
| `/v1/tasks/{id}/exit` | Waits for the end |

**Repeats:**

- **The host picks the ID.** One ID never starts two commands. The same command again gets `started: false`, and a different one with that ID gets `task_exists`. The guest answers once the command has started.
- **The host can read output again,** from any position that the log still has. A position counts the bytes of both output streams together.
- **The host never sends input twice.** After a break, nobody knows whether it arrived.
- **A new terminal size replaces the last one,** and a size that can't apply isn't an error.
- **Each repeat of a signal arrives,** and a second request for the exit gets the same answer.

**Each direction of a task has its own stream,** for the [reason that connections have two](#connections-of-programs).

**Output waits for its reader.** The guest keeps a reader from the start of a task, for the host's first request. A reader that's slow makes the program wait, because the log drops only what its readers have had. Without a reader, the log keeps the newest output, at most 16 MiB, and reports to the next one how much it dropped. Once a reader has had the whole output, the guest deletes the log. A stream that ends without the exit, such as when a full disk breaks the log, has [no exit status](../../../../../../requirements/workload/lost-exit-status.yaml).

**Ending a request detaches, and leaves the task alone.** A command runs on when [`exec` goes away](../../../../../../requirements/supervisor/exec-disconnect.yaml). The end of the input request's body doesn't end the input, and neither does a body that's cut off. Only the request that ends the input does, so that [half a file never passes for a whole one](../../../../../../requirements/supervisor/cut-input.yaml). The guest ends the input request a quarter of a second after the task ends.

**A break** stops no task in the design, and output goes to the log until a new session reads it. Today, the guest powers off.

#### Programs with open input

A program can speak a protocol on its input and output, such as an agent's adapter for the [Agent Client Protocol](https://agentclientprotocol.com/). These rules apply to a main process or a command with open input (proposed). [Sessions](../agents/execution.md#sessions-and-agent-start) has what the agents layer adds:

- **The host passes the bytes on and never reads the protocol.**
- **Only the request that ends the input closes it.** A stream that breaks closes nothing.
- **The last event of its output is the exit,** whatever ended the program.
- **A position counts bytes of one task in one boot,** and a new program starts at 0 again. An event can have half a message, or more than one.
- **Its output has no limit in total.** [Command execution](command-execution.md#main-processes) has the rule for the server.

### Connections of programs

The guest reports each connection that a program makes as an event, and the proxy opens two streams for it.

- **`/v1/connections`** is one request for the whole session, whose answer has a line for each connection, with its ID, name, and port.
- **`/v1/connections/{id}`** has both directions of one connection: what the program sends and what it receives, each in a request of its own. A third method on the path refuses the connection, or ends it.

Only the proxy uses them. It first dials the destination by its [rules](network-egress.md), and then opens the two streams, or refuses the connection. The program gets a reset, without a reason.

**It takes two streams.** In HTTP/2, the server sends the permission to send more behind its own data on the same stream. With one stream for both directions, a side that doesn't read would stop the other direction too ([golang/go#82615](https://github.com/golang/go/issues/82615)). When a Go server ends its answer, it also closes the request that it's still reading, so one direction couldn't end without the other. TCP allows both. In a trial with 30 streams that hung for this reason, 99% of the other requests still had an answer within 3 ms, and a second stream for the other direction moved 177 to 1,916 MiB in 3 seconds.

- **Each direction ends on its own,** at the end of a body. A reset means that the connection broke.
- **The program's bytes stay in the guest until the proxy has opened the streams.** A proxy that waits slows the guest down, and the host doesn't store them. The guest gives the proxy 30 seconds, and then resets the connection.
- **A report is only a claim.** The name has to be a host name or an IP address without a zone, or the session ends.
- **The guest reports each connection once.** Ending or refusing one that's gone does nothing.
- **A connection belongs to one session.** After a break, nothing continues, and the program connects again.
- **During a block of the network,** the proxy refuses each report and resets the open connections (planned). Commands go on.

The API has no requests yet for name lookups, which the guest's own name server answers, for UDP, or for the [SSH agent](../../../rfcs/0019-workload-trust-boundary/processes.md#needs-of-the-guests-http-api). A report has no field for the protocol, which [RFC-0019](../../../rfcs/0019-workload-trust-boundary/processes.md#needs-of-the-guests-http-api) asks for. Today, it's always TCP.

### Changes in the workspace

`/v1/workspace/diff` streams one patch from a commit to the files in `/workspace`. It has committed and uncommitted changes alike. `/v1/transfers/{id}` then gives its size and digest, or why it failed. The supervisor is to order it from the proxy at the end of an instance, and the worker is to ask for it too. No host program requests it yet.

- **It works only once the main process has run and ended,** and nothing can start in the instance after that. Root makes the patch, so a program that still ran could swap a file for a link, and root would read a file from outside the workspace into it. Before the process has started, the answer is `workspace_not_ready`. While it runs, and also when nobody knows how it ended, it's `container_running`.
- **The host picks `from`,** the full ID of a commit. The answer is `bad_from` if the workspace's own objects don't have it, or if anything in the way is a link. Git runs with a folder of its own, so nothing of the agent's runs.
- **The patch is whole only if** the request ends well, and the size and SHA-256 of what arrived match the transfer's status. After any error, the host discards what it has.
- **A status is for one request.** The guest keeps at most 16 that nobody has read.
- **The host stores the bytes and never unpacks them.** It counts them, and stops at its own limit of 8 MiB, whatever the guest says.
- **A patch that's too large only fails its request** in [RFC-0019](../../../rfcs/0019-workload-trust-boundary/attack-surface.md). Today, one above 8 MiB also ends the session.
- **A repeat is a new patch with a new ID,** from the start. After a break, the host asks again in that way.

### Shutdown

`/v1/shutdown` is the last request of a boot, and the proxy sends it on the supervisor's order. The guest ends the containers and saves the disks, and then powers off.

- **The answer means that the files are safe.** All processes that could write have ended, and the guest has synced and unmounted the disks. It names them in `saved`, which has only `workspace` so far. [VM init](vm-init.md#shutdown) has the order.
- **An error leaves the save unconfirmed,** and the host ends the machine anyway.
- **It's the last request.** Once it has arrived, the guest refuses every other one with `shutting_down`, also a second shutdown.
- **A break doesn't stop the save,** and a cancel doesn't either.
- **The guest waits 1 second after the answer,** so that the answer leaves, and then powers off. The host waits longer before it forces the machine to stop.
- **The host has a time limit of its own,** so a guest that never answers can't delay the end.
- **[Quarantine](containment.md) never uses it.**

The answer is also to have the `disks_version` that the guest wrote (proposed).

## Planned requests

The API has none of these yet. Each part says what it's for, with the rules for any form of its requests. [Command execution](command-execution.md) has the routes on the server.

### Workspace

- **Hydration** happens once in each boot, before the first container. The guest mounts the disks and, on the [first instance only](../workspaces/volume.md#the-first-instance-only), fills the workspace: empty, from Git, or from a folder's bundle. [Workspace contents](../workspaces/contents.md#hydration) and [VM disks](vm-disks.md) have the steps and the checks. A repeat on the same disks gets the stored result. After a failure, or when the time runs out, the host destroys the machine, and doesn't use the disks of a first instance again.
- **Git runs as the run user,** with hooks and `core.fsmonitor` off.
- **The status of the workspace,** and the patch, never use the agent's Git folder.
- **Inputs** go onto the [input disk](input-output.md#input) after hydration and before the first container. The **output**, and the archive of a workspace without a repository, come out at the end of an instance, as archives that the host counts and never unpacks. [Input and output](input-output.md) and [Workspace contents](../workspaces/contents.md#the-archive-of-the-files) have what's in them. A launch that uses the workspace of an earlier one gets [its own supplied files](../../../../../../requirements/worker/files-of-this-launch.yaml) instead of the earlier ones before its process starts.
- **A workspace image** from a builder goes out the same way ([the build](../workspaces/contents.md#the-build)), and only from a builder.
- **The patch and the archive don't wait for hydration** until there's a hydration request. [The first part of workspaces](../workspaces/contents.md#the-patch-in-the-first-part) needs that.
- **[Suspending](instances.md#idle-conversations) and [snapshots](snapshots.md#taking-one)** need a freeze and a thaw of the file systems in the guest. The guest thaws by itself after a limit, and when it loses its connection, and says whether the [freeze](snapshots.md#the-freeze) lasted the whole time.

### Checkout of a commit

The older contract can check one commit of a [Git bundle](https://git-scm.com/docs/git-bundle) out in an empty workspace before the main command starts. No host sends that call, and the API leaves it out until one does.

- **The bundle and the image are untrusted.** The checkout runs in a short-lived container, with the rights of a command and never more.
- **A second container checks the result,** with hooks, `core.fsmonitor`, and the image's Git configuration off.
- **A failed or canceled checkout blocks the workload,** and nothing unblocks it. The host destroys the machine and starts again with empty disks.
- **The guest accepts it only before the container starts,** and once in each boot.

In the older contract, a refusal has one of these reasons: `invalid_params`, `bundle_too_short`, `bundle_too_long`, `bundle_unusable`, `wrong_commit`, `no_shell`, `no_git`, `workspace_not_empty`, `no_such_container`, `checkout_exists`, `checkout_running`, `checkout_blocked`, `container_started`, `checkout_failed`, `deadline_exceeded`, `canceled`, or `shutting_down`. Once a checkout has started, the message is the end of what it printed.

### More about containers

Later requests are to stop, remove, list, update, pause, and resume containers, and to start a debug container. Containers are also to get mounts, limits on resources, and [add-ons](add-ons.md). A reboot keeps them. For that reason, the first request after a boot may change a container from the last one (proposed). [Container processes](container-init.md) says how the guest applies these settings. [Security presets](security-presets.md) has their values.

For mounts, each path is distinct and clean, and none is at or under `/.afakt`, `/dev`, `/proc`, or `/sys`. No folder that a container may write to is `/`, or at or under `/.afakt`, `/proc`, or `/sys`.

### Files and repository operations

Commands for workspace files need requests to read, search, change, and watch files, and to run single Git operations (proposed):

- **The guest agent works as the run user,** never as root.
- **It opens paths with [`openat2`](https://man7.org/linux/man-pages/man2/openat2.2.html),** so that no path leads out of the folders that the request may name. In the workspace, nothing writes to `.git` or to the input folder.
- **A change never leaves half a file.** The guest writes a temporary file, and renames it once it's on the disk.
- **An archive that somebody uploads** can't have absolute paths, `..`, devices, hard links, or links that lead out.
- **A Git operation is one of a fixed list,** with typed fields, and never a list of arguments. The guest builds the command line, with `--end-of-options` before revisions and `--` before paths. Git runs with hooks and `core.fsmonitor` off, and only with HTTPS. Other settings in the agent's `.git/config` still apply. For that reason, the host doesn't trust the output.
- **The results are the guest's claims.** File names and output can have control characters, which `afakt` replaces before it writes to a terminal.
- **Watches report changes,** at most a fixed number a second. If the guest drops some, it says that the client has to list the files again.
- **A repeat of a change is safe only while the guest remembers the first one,** and a new session with a restarted guest agent can't know that.

### Ports from outside

A [published port](network-ingress.md) needs a request that connects to a port in the guest, and one that reports which ports listen. The proxy starts both, and opens each stream, because it's the client. The rules that hold:

- **A report about a port never opens access to it.** The host controls access.
- **Each direction ends on its own,** as for [connections of programs](#connections-of-programs).
- **Ports get their own count of streams,** so that open browser tabs can't block a signal.
- **A broken connection isn't continued.** The client connects again.

## From the guest to the server

A workload on a server needs one more hop. A command or a port has to get from the host to the server, and on to a person. On the [proxy-server connection](../../../terms/proxy-server-connection.md), **the proxy is the HTTP/2 client and opens every stream.** The supervisor opens the socket and [passes it on](../../../rfcs/0019-workload-trust-boundary/processes.md#sockets-that-the-supervisor-passes-on), and the proxy encrypts it. In the first version, it's the server's Unix socket, without TLS, and only model requests go over it. For commands and ports there, the earlier plan has the proxy open a control stream for JSON-RPC 2.0, on which the server calls. Nobody has built it, and it's [open](#open-questions) whether it stays. The rules that hold:

- **The proxy checks each piece from the guest** before the server's parser gets it.
- **The server is the one writer of each task,** and sends its output to all clients.
- **Requests for models, signatures, and lookups of names** are ordinary HTTP requests on this connection. The lookups go this way from the step for [the resolver in the server](../../../rfcs/0019-workload-trust-boundary/steps.md#the-steps).
- **What comes from afakt itself,** such as the values of credentials, network rules, and audit records, travels on the [supervisor-server connection](../../../terms/supervisor-server-connection.md). A guest that fills the proxy-server connection doesn't hold it up. The supervisor-server connection has no control stream: [RFC-0023](../../../rfcs/0023-spiffe-identities/tokens-and-routes.md#workload-api) has the supervisor send ordinary requests, one of which lasts as long as the instance and brings the server's orders.
- **The proxy gives the content of an audit record,** and the [supervisor numbers, stores, and sends it](../../../rfcs/0019-workload-trust-boundary/processes.md#records-and-logs). The server is the one party that signs, and it signs its own chain.

[Command execution](command-execution.md#the-stream) has the part between the server and the person.

## A broken connection

**Today, a broken connection ends the workload.** The guest agent returns, and the guest powers off without saving its disks. On the host, the proxy reports the end and waits. Once the supervisor has found the cause, it destroys the virtual machine and ends the proxy, so there's no second connection. In the older contract, the [fault page](../../faults/guest-connection-breaks.md) has what that looks like.

**The design gives the workload [30 seconds](../../../../../../requirements/supervisor/connection-comes-back.yaml),** without the time that the computer sleeps. [RFC-0019](../../../rfcs/0019-workload-trust-boundary/processes.md#a-broken-guest-proxy-connection) has the step that builds it:

1. The virtual machine keeps running, and the supervisor accepts connections again. If the proxy ended, a new one starts.
2. Containers and commands run on. Their output goes to the logs.
3. The guest dials again, and stops its [watchdog](supervision.md#unresponsive-guest) only once the host has accepted it.
4. The guest shows that it's still the same boot. The API has no field for that yet. After another boot, nothing continues, and the instance is `Lost`.
5. The proxy sets the clock first. Then it repeats the requests that are safe to repeat, with the same IDs, and asks for output from its next position.
6. Connections of programs and patches start again from the beginning.

Meanwhile, callers see their requests as open, and not as failed.

## Mistakes and attacks

An honest guest can be slow, but it doesn't break the format. The host tells these cases apart:

| Kind | Examples | What happens |
| --- | --- | --- |
| Slow | No answer in time, or half a line of output | Only this request fails. The session stays |
| Refused | An error from the guest | The request fails |
| Lost output | A stream that ends without the exit | Nobody knows the exit code |
| Broken protocol | An unknown, repeated, missing, or `null` field, a value out of range or not of its form, an answer above its limit, data after the exit, a body where none belongs, a patch above 8 MiB, or a connection with a wrong name | The session ends |

In the design, each violation also gets an [audit record](../audit/actions.md#life-of-a-workload) with the workload and the launch, and **the third one in 10 minutes puts the workload into [quarantine](containment.md)** (proposed). [RFC-0019](../../../rfcs/0019-workload-trust-boundary/denial-of-service.md#slow-down-or-end) says when a limit slows the guest down, refuses, or ends the workload. Ending the connection is only for limits that no honest program gets to.

- **In an [egress block](containment.md#egress-block),** the session stays. The proxy refuses the connections of programs and their name lookups. Commands go on, and so does a connection into the workload.
- **In a [quarantine](containment.md#quarantine),** the host pauses the machine, and then ends the proxy, which ends the traffic and the session. Each open request fails.

## Limits

Each stream has a window of 64 KiB on both ends, and each connection has room for the windows of its streams, about 17 MiB. Streams that stand still then can't hold up a request. The price is up to 17 MiB of memory for a workload.

### Streams

| Kind | At once |
| --- | --- |
| Requests and streams of tasks, on the host | 144 |
| Connections of programs | 64, each with a stream in each direction, counted apart |
| Calls that the guest serves, apart from streams | 16, and 16 more for health |
| Streams that the guest accepts | 272 |

Each direction of the connections of programs has a count of its own, so that network traffic can't use up the room for requests.

[RFC-0019](../../../rfcs/0019-workload-trust-boundary/denial-of-service.md#fixed-numbers) has the host make at most 16 calls at a time. Today, only the guest enforces that number. Its [attack surface](../../../rfcs/0019-workload-trust-boundary/attack-surface.md) proposes at most 32 streams beside those of connections, and the host's client takes up to 144.

### Sizes and rates

| What | Limit |
| --- | --- |
| The JSON of a request, and of an answer or an error | 64 KiB |
| The headers of a request or an answer | 32 KiB |
| An HTTP/2 frame that the host accepts | 16 KiB |
| A line of a stream, such as an event of output | 64 KiB |
| A piece of output in an event | 32 KiB |
| A patch | 8 MiB |
| The name that a program connects to | 253 characters |
| Connections of programs | 64 at once and 64 new ones in a second in the guest. The proxy also allows 64 at once, and 64 new ones in a second to the model |
| The output of a task that the guest keeps | 16 MiB |

### Time

| On the host | Limit |
| --- | --- |
| The hello, health, and the clock | 2 s |
| A signal, a size, the end of input, a cancel, a transfer's status, and ending a connection | 6 s |
| Starting a container or a command, and the headers of a stream or of a wait | 1 minute |
| Creating a container | 1 hour, so that the request waits for a paused guest |
| Shutdown | 71 s: the save of 10 s, and the longest grace period of 60 s |
| A whole patch | 1 minute, with at most 30 s without a byte |
| One answer or line, once its first byte has arrived | 10 s |
| The end of a stream of output, after its exit | 1 s |

| In the guest | Limit |
| --- | --- |
| The hello, health, and the clock | 1 s |
| A patch | 10 minutes |
| Saving, on top of the grace period | 10 s |
| Setting a terminal's size | 2 s |
| A connection that's waiting for the proxy | 30 s |
| A program that ended its sending side, between two writes to it | 30 s |

**A command can print nothing for hours.** Neither the gap between two lines of output nor the time before the answer of a wait has a limit. A stream of input and a connection with bytes on the way don't have one either. That's how [`exec` has no time limit](../../../../../../requirements/command-line-tool/workload-commands/exec-command/exec-no-time-limit.yaml).

### The frame counter

**Go's own limits guard only an HTTP/2 server,** so with the guest as the server, the host's client needs a [counter of its own](../../../rfcs/0019-workload-trust-boundary/denial-of-service.md#the-frame-counter). Because the host starts each request, its own frames pay for those of the guest. At most 256 unpaid frames a second may arrive. A trial ended each flood of frames within 42 ms. **The new client has no such counter yet,** which the RFC allows for the first version.

## Checks on the host

The generated client doesn't check lengths, ranges, lists of values, or missing fields. That's the job of the host's [transport](../../../../../../../../internal/guestclient/transport.go), where no caller can leave a check out:

1. **Size.** It reads at most the limit before it looks at anything.
2. **Form.** One JSON object, in valid UTF-8, without a repeated name.
3. **Fields.** Each required field is there, none is `null`, and none is unknown.
4. **Rules.** Ranges, forms, and lists of values hold, as in `api/guest/v1`.
5. **Streams.** Only whole, checked lines get to the caller.

- **Go's older `encoding/json` isn't enough,** because names match regardless of case, and the last of two equal ones wins. A guest could show a checker one value and the program another. `encoding/json/v2` alone isn't enough either, because it doesn't check lengths, ranges, or missing fields.
- **The caller doesn't see the guest's headers.**
- **Nothing that the guest sends may cause a panic.**
- **Even a valid answer is only a claim.** A hostile guest can invent exit codes, times, and names. The host shows them, and never bases a permission on them.

The guest checks requests from the host too. These checks only find mistakes, because the guest treats the host as honest.

### Rules for writing Go

These came from running hostile guests against a prototype, and they hold in both ends:

- **Count frames between TLS and HTTP/2,** with a `net.Conn` that reads the header of each frame. Because the wrapper isn't a TLS connection for Go, HTTP/2 then has to run without TLS in Go's terms.
- **Put a lock around each deadline.** After a handler has returned, a call of [`ResponseController.SetWriteDeadline`](https://pkg.go.dev/net/http#ResponseController.SetWriteDeadline) or `SetReadDeadline` crashes the process with Go 1.27.3. Every such call from another goroutine takes a lock that it shares with the writes, and the handler marks the stream as closed under it before it returns.
- **Close the raw connection, not TLS,** because closing TLS waits for a peer that doesn't read.
- **Neither side's reader waits for its own writes.**
- **Data from the guest never gets to a `panic`,** or to a check that can cause one. A failed handshake closes one connection.
- **Build with Go 1.27.5 or newer.** Older releases of 1.27 have a [memory error in the JSON decoder](https://pkg.go.dev/vuln/GO-2026-7038).

## Schemas and versions

The source of the API is the OpenAPI document in `api/guest/v1`. `cmd/apigen` bundles its files, and checks each schema against [`api/lint.json`](../../../../../../../../api/lint.json). By its rules, a string needs a largest length or a list of values. Integers need bounds or a list, and arrays need a largest size. Each object lists its fields. `oapi-codegen` then makes the client's types in `internal/guestclient` and the server's bindings in `internal/httpapi/guest`, which aren't in Git.

**The guest agent, the supervisor, and the proxy come from the same release.** The new guest agent is part of the VM image, and [each build of afakt boots one image](vm-images.md). For that reason, afakt has no code for two ends that don't match:

- **The host and the guest don't negotiate.** There's no list of versions or optional features, and each request has one form.
- **Both ends refuse unknown fields.** A guest that ignored a new security setting would run a container with fewer limits than the host asked for.
- **A change replaces the old form everywhere at once,** in the OpenAPI files, both ends, and the tests, in one pull request.
- **`/v1/` is part of each path.**

A [suspended instance](instances.md#idle-conversations) can't go on with the supervisor of another release. The worker then deletes its saved memory, and the next instance boots from its disks.

## Tests that have to pass

Most need a hostile guest: a program that completes the handshake and then breaks one rule. It runs on each hypervisor. The third column lists the tests, which run without a virtual machine.

| Test | What has to happen | In the code |
| --- | --- | --- |
| **Setup** | | |
| A connection that stops before TLS, and a certificate of another boot | The host refuses them, and an honest guest still gets a session | `TestNoHandshake`, `TestOnlyTheCertificatesOfThisBoot`, `TestAStrayConnectionDoesNotCostTheBoot` |
| A peer without the hybrid key exchange | Each end refuses it | Not tested |
| A hello without an answer | The host gives the session up | `TestNoHello` |
| **Answers and streams** | | |
| A wrong, unknown, repeated, or `null` field, and an answer above its limit | The session ends | `TestGuestThatBreaksTheProtocol` |
| A line of output that's too long or wrong, or data after the exit | The session ends | `TestGuestThatBreaksTheProtocol` |
| Headers above their limit | The call fails | `TestHeadersTooLong` |
| An answer or a line that trickles, stalls, or never comes, and a stream left open after the exit | The call fails at its limit, and the session stays | `TestGuestThatIsSlow` |
| A quiet command for hours | Its calls wait | `TestSilenceThatIsHonest` |
| More requests at once than the limit | The host refuses them | `TestTooManyStreams` |
| A guest that never reads, or keeps its window at 0 | The calls fail at their limits, and the host's memory and goroutines have a limit | Not tested |
| A report with a wrong name | The session ends | `TestAHostileReportEndsTheSession` |
| 100,000 reports of connections at once | The host accepts 64 and refuses the rest | Not tested with a hostile guest |
| **Frames** | | |
| Floods of resets, empty `DATA`, `SETTINGS`, and `PING`, header frames above the limit, and a frame that's too large | The session ends within 100 ms | Not built |
| Honest output at full speed, and a large honest upload, during which the guest sends a large number of `WINDOW_UPDATE` frames | The session and streams continue | Not built |
| A real guest floods the network | Requests answer within twice their normal time plus 1 ms, until the flood ends the session | Not tested |
| **Streams** | | |
| A program that doesn't read its input | Only its input waits | Not tested |
| Each direction of a connection ends first | The other one goes on | `TestEachDirectionEndsOnItsOwn` |
| A connection that breaks, and a program that goes away | The proxy hears a reset, and no stream stays | `TestABrokenConnectionIsReset`, `TestAProgramThatGoesAwayEndsAQuietInput` |
| **After a break** | | |
| The connection breaks during a command | Output continues with nothing missing or repeated, and the command can still get input | Not built |
| A request is open when the session ends | Its wait ends within 100 ms | Not tested |
| Something sets a deadline after the handler has returned | An error, and no crash | Not tested |
| **Patches** | | |
| A patch that's too large, breaks off, stalls, or has a wrong size or digest | The call fails | `TestPatchOverTheCallersLimit`, `TestPatchThatBreaksOff`, `TestPatchThatDoesNotMatchItsStatus`, `TestGuestThatIsSlow` |

- **During all these tests,** 99% of the requests need at most twice their normal time plus 1 ms, until the session ends.
- **The parts that read the guest's answers and lines have fuzz tests** that each run for an hour without a finding before the first release. None exist yet.
- **Test each rule in Go.**
- **No test may end the proxy's process.**

The [test of RFC-0019](../../../rfcs/0019-workload-trust-boundary/denial-of-service.md#test) runs each attack beside a second workload.

## Open questions

- **Do main processes need streams of their own?** Their streams count toward the 144 of the requests and tasks. A workload with a hundred containers or more could use them up, and cause commands to fail. Recommendation: a count of their own.
- **Are the limits right for slow, honest guests?** Recommendation: keep them, and measure with a busy guest and a slow reader before the first release.
- **Does the host check the guest's build?** The hello has no field. Recommendation: no, as long as each build boots its own image.
- **How does the guest show that it's the same boot?** The step for a second session has to add a way.
- **Does the proxy-server connection keep its control stream?** That plan is older than the guest's HTTP API. Because the proxy is the client there, a command or a port from the server needs some such channel.
- **How do events from an agent's harness get to the host?** Recommendation: as another kind of event in the output of the launch, so that the log keeps them in order with the output. The schema has to be there before the server reads them.
- **How does the server learn which input reached an agent's program before a break?** Sending input twice could repeat a request. Recommendation: answer it together with the events, before the first agent session.
