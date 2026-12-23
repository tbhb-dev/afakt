---
type: Architecture
title: VM control API
description: The connection between the host and the guest, its calls, streams, and limits, and what happens when it breaks.
x-afakt-id: 01mag7azsmemf9na0m4q3jzm1v
x-afakt-architecture-status: wip
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-23T02:31:11Z"
  x-afakt-contributors:
    - role: generated
      harness: claude-code
      model: anthropic:claude-opus-5-6
      effort: medium
      at: "2026-12-23T02:31:11Z"
tags: [afakt, workloads, architecture]
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# VM control API

The host and a guest have one connection between them. The host uses it to say what the guest should do: mount a disk, create a container, run a command, shut down. The guest sends back answers, output, and news, such as the end of a container. All network traffic of the workload goes over the same connection.

This page is the contract for both sides. On the host, the [workload proxy](supervision.md) speaks it, and in the guest, the guest agent does. A second kind of guest or host has to follow it exactly.

Three ideas shape it:

- **The guest can be hostile.** Whatever it sends, the host may at worst close the connection. For that reason, everything from the guest has a size limit, a time limit, and a schema.
- **The guest dials, and never listens.** The host opens nothing in the guest, so nothing in the guest waits for an attacker.
- **The connection can break at any time,** and work in the guest goes on. Each side can find out what happened and continue.

[Workload model](model.md) defines the terms. The *hop* is this connection, a *call* is one request with its answer, and a *tunnel* is a stream of its own for bytes.

![The guest agent opens one HTTP/2 connection to the workload proxy, the hop. It has one hello, one control stream with calls, answers, and notifications, one stream for each connection to a task, one for each port connection, one for each archive or file, and one for each connection to the network.](./vm-control-api.d2)

## Connection

| Layer | Choice | Reason |
| --- | --- | --- |
| Socket | [vsock](https://man7.org/linux/man-pages/man7/vsock.7.html), to context ID 2 and port 29173. On Windows, a [Hyper-V socket](https://learn.microsoft.com/en-us/windows-server/virtualization/hyper-v/make-integration-service) | It works without a network device |
| Encryption | TLS 1.3 with [ALPN](https://www.rfc-editor.org/rfc/rfc7301) `h2`, without session tickets | The proof depends on it, and it hides the traffic from other processes on the host |
| Streams | [HTTP/2](https://www.rfc-editor.org/rfc/rfc9113). The guest is the client | Many streams with flow control on one connection, from Go's standard library |
| Calls | [JSON-RPC 2.0](https://www.jsonrpc.org/specification) on one long `POST` | Requests in both directions, with a small and well-known format |
| Bytes | One long `POST` for each tunnel | A slow reader only stops its own stream |

**Every long stream is a plain `POST`** whose request and response bodies are open at the same time. Go's `net/http` can do that on both ends. It refuses the `:protocol` header that WebSocket over HTTP/2 needs, so afakt uses neither WebSocket nor another library here. The supervisor's link to the server works the same way.

### Setup

| Step | What happens | Time limit |
| --- | --- | --- |
| 1 | The guest agent dials every 100 ms until the host answers | 30 s from the boot, see [Supervision](supervision.md) |
| 2 | TLS, then the proof. The guest sends `HMAC-SHA256(token, exporter)`, and the host answers with the byte `0x01` or closes. [Workload identity](identity.md) has the details | 4 s together |
| 3 | HTTP/2 starts. The guest sends `POST /v1/hello` | 2 s from the proof, and 2 s for the body |
| 4 | The host answers `200`. The guest opens `POST /v1/control`, the control stream | |
| 5 | The host sends `syncClock` as its first call, then all others | 1 s |

- **The key exchange stays at Go's default,** which includes the hybrid [X25519MLKEM768](https://pkg.go.dev/crypto/tls#X25519MLKEM768). It also holds against a later attack with a quantum computer. A test checks that each hop has it.
- **Each new socket gets a goroutine of its own** on the host, through step 2. A guest that connects and then says nothing doesn't delay the next connection.
- **A guest has one session.** When a new connection has completed its hello, the host closes every other one from the same guest with `GOAWAY`.
- **No stream may come before the hello,** and no second hello after it.

### Hello

`POST /v1/hello` has a JSON body in both directions.

From the guest:

| Field | Type | Meaning |
| --- | --- | --- |
| `versions` | 1 to 4 strings, `v` and a number | The major versions that the guest speaks |
| `guest_build` | String, up to 128 | The build of the guest agent |
| `boot_id` | 22 characters, base64url | The kernel's `/proc/sys/kernel/random/boot_id` as 16 bytes. It stays the same until the next boot, even when the guest agent restarts |
| `agent_starts` | Integer from 1 | How often the guest agent has started in this boot (proposed). When it goes up, the memory of earlier calls is gone |
| `session_seq` | Integer from 1 | The number of the session since the guest agent's start |
| `capabilities` | Up to 64 strings of 64 | See [Versions](#versions) |

From the host:

| Field | Type | Meaning |
| --- | --- | --- |
| `version` | String | The version for this session |
| `capabilities` | Up to 64 strings of 64 | Those that both sides have |
| `max_calls` | 1 to 16 | How many calls the host sends at the same time |
| `workload_id` | String, up to 128 | For the guest's logs only. No right depends on it |

`426` means that the host doesn't speak any of the versions. The body has the ones that it accepts. The guest logs that and shuts down.

## Control stream

Each message on the control stream is a length of 4 bytes, big-endian, followed by one JSON object in UTF-8. The limit is 64 KiB. The object is a request, an answer, or a notification of JSON-RPC 2.0:

```json
{"jsonrpc": "2.0", "id": "c_01JFQ3K6Y8T2M4N6P8R0S2V4W6", "method": "exec",
 "params": {"_meta": {"timeout_ms": 10000}, "id": "workload_exec_01jfq3k6y8t2m4n6p8r0s2v4w6",
            "command": {"args": ["make", "test"]},
            "tunnel": {"id": "t_01JFQ3K7A1B2C3D4E5F6G7H8J9", "offset": 0, "role": "writer"}}}
{"jsonrpc": "2.0", "id": "c_01JFQ3K6Y8T2M4N6P8R0S2V4W6",
 "result": {"exec_id": "workload_exec_01jfq3k6y8t2m4n6p8r0s2v4w6", "started": true}}
{"jsonrpc": "2.0", "method": "taskExited",
 "params": {"task_id": "workload_exec_01jfq3k6y8t2m4n6p8r0s2v4w6", "code": 0}}
```

- **IDs are strings:** `c_` and a [ULID](https://github.com/ulid/spec). `g_` is reserved for requests from the guest, and there aren't any.
- **`params` is always an object,** even an empty one. There are no batches.
- **`_meta`** can be in the `params` of each request. It has `timeout_ms`, and `traceparent` and `tracestate` from [W3C Trace Context](https://www.w3.org/TR/trace-context/).
- **Names in the JSON** use `snake_case`. Only `Width` and `Height` of a terminal don't, because containerd's type has them like that.
- **Each connection has one control stream.** When it ends, for whatever reason, the session is over. The guest closes the connection and dials again. A second way to recover would only be more code.

### Cancel and time limits

- **`$/cancelRequest {"id": "c_…"}`** cancels a call. The guest stops the work and answers with `-32800`, or with the result if it was already done. **It never ends a task.** Only `signal` does.
- **The guest ends a call after `timeout_ms`,** and answers `-32005`. A Git process gets `TERM` then, and `KILL` after 5 seconds.
- **The host waits 1 second longer** and then sends `$/cancelRequest`. A guest that never answers can't keep a caller waiting.
- **A value above the ceiling** of the method fails with `-32602`.

### Errors

```json
{"jsonrpc": "2.0", "id": "c_01JFQ3K6Y8T2M4N6P8R0S2V4W6",
 "error": {"code": -32003, "message": "The workspace isn't ready.", "data": {"reason": "workspace_not_hydrated"}}}
```

The host acts on `code` and `data.reason`, and never on `message`, which has up to 2,048 characters for people. `reason` is always there, in `snake_case`, with up to 64 characters.

| Code | Meaning | Code | Meaning |
| --- | --- | --- | --- |
| `-32700` | Not valid JSON | `-32001` | Not found |
| `-32600` | Not a valid request | `-32002` | Exists already |
| `-32601` | Unknown method, or its capability is missing | `-32003` | The state doesn't allow it |
| `-32602` | Wrong parameters | `-32004` | A limit is reached |
| `-32603` | Internal error | `-32005` | Out of time |
| `-32800` | Canceled | `-32006` | Not available right now |

## Methods

The host calls, and the guest answers. *Repeat* says whether the host may send the same call again after a break. *By ID* means that it's only safe while the guest agent remembers the first one. The last column has the default time limit and the highest one.

| Method | What it does | Repeat | Time |
| --- | --- | --- | --- |
| `health` | Asks whether the guest agent works | Yes | 1 s, 5 s |
| `syncClock` | Sets the clock | Yes | 1 s, 5 s |
| `workspace.hydrate` | Mounts the disks and fills the workspace | Yes | 10 min, 1 h |
| `workspaceStatus` | Asks whether files changed since the start | Yes | 10 min, 1 h |
| `workspaceDiff` | Sends the changes as a patch | Yes | 10 min, 1 h |
| `workspace.park` | Unmounts the disks for a park | Yes | 10 min, 1 h |
| `workspace.export` | Sends a new workspace image. Builders only | Yes | 10 min, 1 h |
| `writeRunFiles` | Replaces `/input` and `/context` | Yes | 30 s, 5 min |
| `extractChanges` | Sends `/output` as an archive | Yes | 10 min, 1 h |
| `container.create` | Creates a container, and starts nothing | Yes | 10 min, 1 h |
| `container.start` | Starts its main process | Yes | 10 s, 60 s |
| `container.stop` | Ends its processes | Yes | Grace period and 10 s, 2 min |
| `container.remove` | Deletes it | Yes | 60 s, 10 min |
| `container.status` | Lists the containers and their states | Yes | 1 s, 5 s |
| `container.update` | Changes its limits | Yes | 1 s, 5 s |
| `container.pause`, `container.resume` | Freezes and thaws it | Yes | 1 s, 5 s |
| `runContainer` | Starts the program of a launch | Yes | 10 s, 60 s |
| `exec` | Starts a command | Yes | 10 s, 60 s |
| `debug` | Starts a debug container | Yes | 10 s, 60 s |
| `attach` | Opens another tunnel to a task | Yes | 1 s, 5 s |
| `confirmOutput` | Says how much output the host has stored | Yes | 1 s, 5 s |
| `signal` | Sends a signal to a task | Yes, it arrives again | 1 s, 5 s |
| `top` | Lists the processes of a container | Yes | 1 s, 5 s |
| `openPort` | Connects to a port in the guest | No | 1 s, 5 s |
| `watchPorts`, `unwatchPorts` | Reports open ports | Yes | 1 s, 5 s |
| `fs.stat`, `fs.list`, `fs.glob`, `fs.grep`, `fs.read` | Read files | Yes | See [Files](#files-and-git) |
| `fs.write`, `fs.replace`, `fs.move`, `fs.delete`, `fs.mkdir`, `fs.link` | Change files | By ID | See [Files](#files-and-git) |
| `fs.watch`, `fs.unwatch` | Report changed files | Yes | 1 s, 5 s |
| `git.run` | Runs one Git operation | Reading: yes. Else by ID | 10 min, 1 h |
| `rotateHopKey` | Gives the guest a new token | Yes | 1 s, 5 s |
| `shutdown` | Ends everything and saves the disks | Yes | Grace period and 10 s |

The `container.*`, `fs.*`, and `git.*` groups, `top`, and `confirmOutput` are proposed.

The guest sends **notifications,** which have no answer:

| Notification | Contents | When |
| --- | --- | --- |
| `workspace.hydrated` | The result of filling the workspace | Once for each `workspace.hydrate` |
| `container.exited` | How a main process ended | Once for each `container.start` |
| `taskExited` | How a task ended | Once for each launch, command, and debug container |
| `portChanged` | A port opened or closed | While a watch runs, up to 64 a second |
| `fs.changed` | A file changed | While a watch runs, up to 64 a second |

**The host has no method for the guest to call.** It answers each request from the guest with `-32601`. Where the guest needs something, it uses the network like any other program, and the [network rules](network-egress.md) apply. The names in the parameter tables below are complete, and an unknown one is an error.

### Who may call

The proxy checks where a request comes from before it passes it on. The guest can't tell callers apart.

| Methods | Caller |
| --- | --- |
| `health`, `syncClock`, `workspace.hydrate`, `container.*`, `confirmOutput`, `watchPorts`, `rotateHopKey` | The proxy itself |
| `writeRunFiles`, `runContainer`, `workspaceStatus`, `workspaceDiff`, `extractChanges`, `workspace.park`, `workspace.export` | The worker. For a local workload, the `afakt` command |
| `exec`, `attach`, `signal` | The worker, or somebody whom the server or the control socket has let in |
| `debug`, `fs.*`, `git.run`, `openPort`, `top` | The same, each with a permission of its own |
| `shutdown` | The supervisor, for a release |

`root` and `unconfined` in an `exec` are for afakt's own steps. The proxy refuses them in requests from people, because the guest can't.

### Clock and health

- **`health`** takes `{}`, and returns `uptime_ms`, `containerd_ready`, and `docker_ready`. It tests the guest agent from end to end. Whether the connection lives is a question for the HTTP/2 `PING`.
- **`syncClock`** takes `now`, a time in the format of [RFC 3339](https://www.rfc-editor.org/rfc/rfc3339) with nanoseconds, and returns `{}`. It comes first in every session, because the guest's clock stands still while the machine is paused. A failure is `settimeofday_failed`.

### Workspace

**`workspace.hydrate`** runs once, before the first container. [Workload lifecycle](lifecycle.md) says what filling a workspace means.

| Field | Type | Meaning |
| --- | --- | --- |
| `mode` | `fresh`, `empty`, `resume`, `build` | See below |
| `devices` | 1 to 4 | The disks: `role`, `identity`, and `bytes` |
| `generation` | Integer from 0 | The [disk generation](lifecycle.md) |
| `image` | `digest` and `commit` | The workspace image. For `fresh` and `resume` |
| `start_commit` | 40 to 64 hex digits | The commit to check out. For `fresh` and `build` |
| `start_ref` | String, up to 1,024 | The ref to fetch it from |
| `fetch_refs` | Up to 64 strings of 1,024 | More refs that the launch needs |
| `bootstrap_timeout_ms` | Integer from 1 | The time for the project's bootstrap |

A device's `role` is `image`, `workspace`, `home`, `scratch`, or `build`. Its `identity` is the serial number, the number on the controller, or the place on the USB controller. [Virtual machine disks](vm-disks.md) has the checks.

| Mode | Disks | Steps |
| --- | --- | --- |
| `fresh` | `image`, `workspace`, `home`, `scratch` | Mount. Fetch if the image isn't at the start commit, or if there are other refs. Check out. If the image was older, run the bootstrap |
| `empty` | `workspace`, `home`, `scratch` | Mount. Nothing else |
| `resume` | `workspace`, `home`, `scratch`, and `image` if the workspace has one | Mount, and compare the generation with the one on the disk |
| `build` | `build` | Clone the start commit into `/work/build/tree`, and run the bootstrap with `AFAKT_BOOTSTRAP_PHASE=build` |

1. The guest checks the devices, mounts them, fetches, and checks out.
2. **Then it answers,** with `mounted` (the roles) and `generation`.
3. After the answer, it runs the bootstrap and checks that no file under Git's control changed.
4. It writes `hydrated.json` and sends `workspace.hydrated`.

**The answer comes before the bootstrap for a reason.** While the call is open, the host lets the guest read the one repository with afakt's credential. The bootstrap is code from the repository. When it starts, that way is already closed.

Git runs as the run user, with hooks and `core.fsmonitor` off.

**`workspace.hydrated`** has:

| Field | Meaning |
| --- | --- |
| `request_id` | The ID of the `workspace.hydrate` call |
| `head`, `image_commit` | The commits. Missing for an empty workspace |
| `fetched` | Whether it fetched |
| `bootstrap` | `status` (`none`, `ok`, `failed`, `timed-out`), `exit_code`, `duration_ms`, and `output_tail` with the last 4 KiB |
| `tracked_clean` | Whether the files under Git's control are unchanged |
| `timings_ms` | Up to 16 steps with their time |
| `error` | `reason` (`disk_full`, `bootstrap_start_failed`, `internal`) and `message` |

A failed bootstrap isn't an error here. The launch goes on, and the report says so. After any real error, the host destroys the machine and never uses its disks again.

| Error of `workspace.hydrate` | Code |
| --- | --- |
| `device_mismatch`, `generation_mismatch`, `fetch_failed`, `unsupported_repository` (submodules or Git LFS) | `-32003` |
| `bad_devices`: the roles don't fit the mode | `-32602` |
| `mount_failed` | `-32603` |

**The other calls of this group:**

| Method | Parameters | Result | Errors |
| --- | --- | --- | --- |
| `workspaceStatus` | `{}` | `changed`, `ignored_new_files`, `nested_repositories` (up to 256) | `workspace_not_hydrated` |
| `workspaceDiff` | `tunnel`, `from`, `stat`, `name_only` | `bytes`, `sha256`, and the last two above | `bad_from`, `workspace_not_hydrated` |
| `writeRunFiles` | `tunnel`, `record_tree` | `bytes`, `sha256`, `tree` | `bad_archive`, `scratch_full`, `write_failed` |
| `extractChanges` | `tunnel`, `limit` up to 64 MiB | `bytes`, `sha256` | `limit_out_of_range`, `archive_too_large`, `archive_failed` |
| `workspace.park` | `{}` | `generation`, `unmounted` | `workspace_not_hydrated`, `container_stop_failed` |
| `workspace.export` | `tunnel`, `limit` | `bytes`, `sha256` | `no_export_image`, `image_too_large` |

- **`workspaceStatus` and `workspaceDiff` never use the agent's Git folder.** They make a temporary one that borrows the objects, and compare against the start commit. For that, they run `git read-tree`, `git add -A`, and `git diff --cached`. The agent's Git settings have no effect.
- **`from`** has to be a commit that the guest recorded when it filled the workspace, or a tree from `writeRunFiles`. The guest never looks up a name in the agent's refs.
- **`writeRunFiles`** takes a tar archive with only `input/` and `context/`. The guest refuses absolute paths, `..`, links, and devices. It unpacks into new folders and swaps them, so nobody sees half a launch. The log of the bootstrap in `/context` stays. With `record_tree`, it also records the state of the workspace and returns it as `tree`, for a later comparison of single launches.
- **`workspace.park`** stops the containers, runs `fstrim`, writes the next generation, and unmounts. Each unmount has 30 seconds. If one fails, `unmounted` is `false`, and the park fails.
- **`workspace.export`** cleans the clone, makes an ext4 file system from it, compresses it with Zstandard, and sends it. The host hashes what it receives. That's the digest that counts, and not the guest's.

### Containers

The host works out everything that depends on policy or on the image's configuration, and sends the result. The guest makes no such choice. [Container init](container-init.md) says how it applies them.

**`container.create`:**

| Field | Type | Meaning |
| --- | --- | --- |
| `name` | DNS label, up to 63 | Unique in the workload |
| `image` | 1 to 255 characters | For logs and status |
| `digest` | `sha256:` and 64 hex digits | The image. Its disk has to be there already |
| `hold` | Boolean | No main process. The container waits for tasks |
| `args` | 1 to 4,096 strings of 65,536 | The whole command, already merged with the image's `Entrypoint` and `Cmd` |
| `working_dir` | Absolute path | For the main process |
| `image_env`, `env` | Up to 256 each, `NAME=value`, 32,768 characters | The variables of the image and of the spec. `env` wins |
| `user` | Up to 128, `USER` or `USER:GROUP` | Names or numbers. The guest looks names up in the image |
| `tty`, `stdin` | Boolean | A terminal, and open input, for the main process |
| `shm_bytes` | From 1 MiB | The size of `/dev/shm` |
| `mounts` | Up to 64 | See below |
| `resources` | `cpu_millis` from 10 to 1,024,000, `memory_bytes` from 4 MiB | Limits. A missing one means the size of the virtual machine |
| `security` | Object | See below |
| `addons` | Up to 16 names | The [add-ons](add-ons.md) that this container may use |

All fields are required except `args`, `working_dir`, `image_env`, `env`, `resources`, and `addons`.

A **mount** has a `type`, a `path`, and `read_only`. All of them are `nosuid` and `nodev`:

| Type | More fields | Rule |
| --- | --- | --- |
| `workspace`, `output` | | At most once |
| `input`, `context` | | At most once, and `read_only` is true |
| `home` | `seed`: fill a new home disk from this image first | At most once. The host creates the default container first, with `seed` |
| `scratch` | `name` | |
| `image` | `name`, `digest` | With `read_only` false, changes go to scratch |

`path` is absolute, `~`, or `~/PATH`. The fixed mounts aren't in the list: `/tmp`, `/var/tmp`, `/run`, `/dev`, `/proc`, `/sys`, `/.afakt`, and files in `/etc`.

**`security`** has the settings, and never the name of a preset. The three columns are what the [presets](security-presets.md) turn into. *The 14* are the default capabilities of containerd:

| Field | `strict` | `standard` | `privileged` |
| --- | --- | --- | --- |
| `read_only_root` | `true` | `false` | `false` |
| `init_capabilities` | The 14 | The 14 | All 41 |
| `bounding_capabilities` | None | The 14 | All 41 |
| `no_new_privileges` | `true` | `false` | `false` |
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

**Rules that a schema can't state.** Both sides check them in Go:

1. With `hold`, there's no `args`, `working_dir`, or `security.main`, and `tty` and `stdin` are false. Without it, all three are there.
2. No two mounts have the same path. No path has `.`, `..`, a double slash, a slash at its end, or a NUL.
3. No mount is at or under `/.afakt`, `/dev`, `/proc`, or `/sys`. No entry of `write_paths` is `/`, or at or under `/.afakt`, `/proc`, or `/sys`.
4. With a `landlock` other than `none`, `no_new_privileges` is true. If it's true for the container, it's true for each task.
5. The capabilities of a task are all in `bounding_capabilities`.

**The result** has `applied`, the `security` that the guest recorded. The host compares it with what it sent. That finds mistakes in afakt, and proves nothing about a hostile guest.

| Error of `container.create` | Code | When |
| --- | --- | --- |
| `invalid_params` | `-32602` | A field breaks a rule |
| `unknown_user` | `-32602` | The image has no such user or group |
| `container_exists` | `-32002` | The name belongs to a different request. The same request gets its first answer again |
| `image_not_attached` | `-32003` | No disk has the digest |
| `workspace_not_hydrated` | `-32003` | The workspace isn't ready |
| `unknown_addon` | `-32003` | The guest image doesn't have it |
| `home_seed_too_large` | `-32003` | The image's home folder needs more than half the home disk |
| `scratch_full` | `-32004` | No space for a writable layer or a volume. From `writeRunFiles`: no space on the system disk, where `/input` and `/context` are |
| `containerd_not_ready` | `-32006` | No containerd after 15 s |
| `addon_not_ready`, `create_failed` | `-32603` | The add-on's check failed, or anything else |

**The other calls** take the container's `name`:

| Method | More parameters | Result | Errors |
| --- | --- | --- | --- |
| `container.start` | `task_id`, `tty_size`, `tunnel`. None of them with `hold` | `container_build`, `started` | `no_such_container`, `container_init_mismatch`, `start_failed` |
| `container.stop` | `grace_ms` up to 60,000 | `{}`, after all processes have ended | `no_such_container` |
| `container.remove` | | `{}` | `container_running` |
| `container.status` | `name` is optional | `containers`: name, state (`created`, `running`, `paused`, `exited`), `request_id` of the last start, and its end | `no_such_container` |
| `container.update` | `resources` | `{}` | `no_such_container`, `update_failed` |
| `container.pause`, `container.resume` | | `{}` | `no_such_container`, `container_not_running` |

Kata Containers has [similar calls](https://github.com/kata-containers/kata-containers/blob/81a26f712e4bb09a2a9107a5fd6611a5d400a004/src/libs/protocols/protos/agent.proto) between its host and its guest agent, with one large difference: there, the host dials.

**`container.exited`** says how a main process ended:

| Field | Meaning |
| --- | --- |
| `name`, `request_id` | The container, and the `container.start` that this ends. A restart has another ID |
| `reason` | `exited`, `signaled`, `oom_killed`, or `lost` |
| `code` | 0 to 255. After a signal, 128 plus its number. Missing for `lost` |
| `signal` | 1 to 64, only for `signaled` and `oom_killed` |
| `started_at_ms`, `finished_at_ms` | Unix time, by the guest's clock |

After a break, the host asks for `container.status`, in case a notification got lost.

### Tasks

A *task* is a process with a log: a main process, a launch, a command, or a debug container. [Command execution](command-execution.md) describes what people see of it. Task IDs come from the host and match `[A-Za-z0-9][A-Za-z0-9._-]{0,63}`.

| Method | Parameters | Result |
| --- | --- | --- |
| `runContainer` | `container`, `task_id`, `command`, `root`, `ports`, `tty`, `tty_size`, `tunnel` | `task_id`, `started` |
| `exec` | `container`, `id`, `command`, `root`, `unconfined`, `ports`, `tty`, `tty_size`, `tunnel` | `exec_id`, `started` |
| `debug` | `container`, `id`, `image`, `digest`, `command`, `tty`, `tty_size`, `tunnel` | `exec_id`, `started` |
| `attach` | `task_id`, `tunnel` | `next_offset`, `exited` |
| `confirmOutput` | `task_id`, `offset` | `{}` |
| `signal` | `task_id`, `signal` (`INT`, `TERM`, `KILL`, `HUP`, `WINCH`) | `{}` |
| `top` | `container` | `processes` (up to 1,024): `pid`, `ppid`, `user`, `cpu_ms`, `rss_bytes`, `command` cut at 256 characters |

| Shared field | Contents |
| --- | --- |
| `container` | The name. Without it, the default container |
| `command` | `args` (1 to 4,096), `env` (up to 256), and `dir` |
| `tty_size` | `{"Width": 120, "Height": 40}`, each 1 to 65,535 |
| `ports` | The [Landlock](container-hardening.md) rules for ports: `{"preset": "common"}`, `{"preset": "all-but-listeners"}`, or lists in `connect` and `bind` with up to 256 entries such as `"8080"` or `"8000-8100"` (proposed) |
| `tunnel` | `id`, `offset` (0 by default), and `role` (`writer` by default, or `reader`). An `exec` without it is detached |

- **The answer comes when the process has started.** The task itself has no time limit here.
- **The same ID never starts twice.** The guest keeps a SHA-256 of the request, without `_meta` and `tunnel`. The same request again gets `started: false` and a tunnel to the existing task. A different one with the same ID gets `task_exists`.
- **Without a tunnel, the output goes to the log.** `attach` can read it at any time.
- **`confirmOutput`** lets the guest delete the entries before `offset` from the log of a long task.

| Error | Code | When |
| --- | --- | --- |
| `bad_exec_id`, `bad_signal`, `offset_beyond_log` | `-32602` | The value is wrong |
| `no_such_task` | `-32001` | The ID is unknown, or its log is deleted |
| `task_exists` | `-32002` | See above |
| `container_not_running`, `container_paused` | `-32003` | |
| `image_not_attached` | `-32003` | For `debug` |
| `too_many_tasks` | `-32004` | 16 tasks are running, not counting main processes |
| `too_many_readers` | `-32004` | The task has 3 readers |
| `landlock_unavailable`, `start_failed` | `-32603` | |

**`taskExited`** has `task_id`, `code`, `signal`, and `lost`. The guest sends it when the exit code is in the log, whether or not a tunnel is open.

### Ports

- **`openPort`** takes `tunnel`, `port`, `family` (`ipv4` or `ipv6`), `protocol` (`tcp`), `listener_id`, and `generation`. The guest connects first and answers then. If that fails, the reason is `connection_refused`, `timeout`, or `stale_listener`. The last one means that another program has the port now.
- **`watchPorts`** returns a `watch_id` and up to 4,096 `listeners`: `port`, `family`, `listener_id`, and `generation`. After that, each `portChanged` has the same fields and `listening`. A new watch ends the one before. `unwatchPorts` takes the `watch_id`.

**A report about a port never opens access to it.** The host decides that. [Network ingress](network-ingress.md) has the rules.

### Files and Git

These calls serve the commands for the files of a workspace (proposed). The guest agent runs them as the run user, never as root.

| Method | Parameters | Result | Time |
| --- | --- | --- | --- |
| `fs.stat` | `paths` (1 to 64) | `entries`: `type`, `size`, `mode`, `mtime`, `target`, or `error` | 10 s, 60 s |
| `fs.list` | `path`, `recursive`, `all`, `limit`, `tunnel` | `entries`, `truncated`, `bytes`, `sha256` | 10 min, 1 h |
| `fs.glob` | `patterns` (1 to 64), `base`, `all`, `limit`, `tunnel` | The same | 10 min, 1 h |
| `fs.grep` | `pattern`, `paths` (up to 256), `glob`, `ignore_case`, `files_only`, `all`, `limit`, `tunnel` | The same | 10 min, 1 h |
| `fs.read` | `paths` (1 to 256), `offset`, `length`, `archive`, `tunnel` | `files`, `bytes`, `sha256` | 10 min, 1 h |
| `fs.write` | `path`, `mode`, `create_parents`, `if_absent`, `archive`, `tunnel` | `files`, `bytes`, `sha256` | 10 min, 1 h |
| `fs.replace` | `path`, `old`, `new`, `all` | `replacements` | 10 s, 60 s |
| `fs.move` | `from`, `to`, `overwrite` | `{}` | 60 s, 10 min |
| `fs.delete` | `paths` (1 to 256), `recursive` | `deleted` | 60 s, 10 min |
| `fs.mkdir`, `fs.link` | `path`, and `parents` or `target` | `{}` | 10 s, 60 s |
| `fs.watch`, `fs.unwatch` | `watch_id`, and for `fs.watch` also `path`, `recursive` | `{}` | 1 s, 5 s |

- **Every method takes a `container`.** With it, paths start at that container's root. Without it, only `/workspace`, `/output`, `/input`, and `/context` exist, and the last two are read-only.
- **The guest opens each path with [`openat2`](https://man7.org/linux/man-pages/man2/openat2.2.html)** and the flags `RESOLVE_BENEATH` and `RESOLVE_NO_MAGICLINKS`. It refuses to write in `/workspace/.git`. That guards against accidents. The boundary is the virtual machine.
- **Sizes:** a path has up to 4,096 characters, a pattern 1,024 for `fs.glob` and 4,096 for `fs.grep`. `limit` goes up to 100,000 entries. `old` and `new` have 24 KiB together.
- **Lists come through a tunnel** as one JSON object for each line. `fs.grep` cuts a line at 4 KiB, and uses [RE2 syntax](https://github.com/google/re2/wiki/Syntax), which no pattern can slow down.
- **`fs.write` and `fs.replace`** write a temporary file, sync it, and rename it. A reader never sees half a file. `old` has to occur exactly once, unless `all` is set.
- **`fs.changed`** has `watch_id`, `path`, `op` (`create`, `write`, `remove`, `rename`), and `generation`. If the guest had to drop some, it sends `{"watch_id": …, "rescan": true}`, and the client lists the files again.

Their errors: `not_found` (`-32001`), `exists` (`-32002`), `no_match` and `ambiguous_match` (`-32003`), `disk_full` and `archive_too_large` (`-32004`), and `read_only_path`, `bad_archive`, `is_directory`, and `not_text` (`-32602`).

**`git.run`** takes an `op` with its own typed fields. It never takes a list of arguments:

- **The operations are** `status`, `log`, `show`, `diff`, `add`, `commit`, `checkout`, `restore`, `reset`, `branch-list`, `branch-create`, `branch-delete`, `branch-rename`, `merge`, `rebase`, `cherry-pick`, `revert`, `stash`, `fetch`, `format-patch`, `update-ref`, and `init`.
- **The guest builds the command line.** It puts `--end-of-options` before revisions and `--` before paths, and refuses a revision that starts with `-`. A commit message has up to 32 KiB, or comes from a file in `/output`.
- **It turns off** hooks, `core.fsmonitor`, prompts, and every protocol except HTTPS. Other settings of the agent's `.git/config` still apply, and can run programs as the run user. The host trusts nothing in the output.
- **`fetch`** takes its address from the host and never from the Git configuration. While the call is open, the host lets the guest read that repository.
- **`format-patch`** takes `base`, `head`, and `squash`, and sends the commits as patches. A merge commit between them fails with `merge_in_range`.
- **The result** has `exit_code`, `head_before`, `head_after`, `conflicts`, `bytes`, and `sha256`. With conflicts, `exit_code` is 1, and the operation stays open.
- **Its errors are** `bad_op` and `bad_revision` (`-32602`), and `not_a_repository`, `operation_in_progress`, `merge_in_range`, and `fetch_failed` (`-32003`).

### Shutdown

**`shutdown`** takes `grace_ms`, from 0 to 60,000, and returns `{}`.

- **The answer means that the files are safe.** All processes have ended, and the disks are synced and unmounted. The host can end the machine right away.
- **[VM init](vm-init.md) has the order** of the steps in the guest.
- **The supervisor starts its own timer first,** of the grace period plus 10 seconds. A guest that never answers can't delay the end.
- **Quarantine never uses it.** See [Containment](containment.md).

## Tunnels

Bytes don't fit into messages of 64 KiB, and a slow command shouldn't hold up a `shutdown`. So each task, port connection, and file gets a stream of its own.

1. The host picks an ID, `t_` and a ULID, and sends it as `tunnel.id` in the call.
2. The guest opens a `POST` with this ID in the header `afakt-tunnel`.
3. The host accepts it if the ID is waiting, for this kind and this path.

| Kind | Path | When the guest opens it |
| --- | --- | --- |
| Task | `/v1/execs/{task_id}` | Within 1 s after its answer |
| Port | `/v1/ports/{tunnel_id}` | Within 1 s after its answer |
| Transfer | `/v1/transfers/{tunnel_id}` | As soon as the call arrives. The answer comes after the tunnel |

| Status | Meaning |
| --- | --- |
| `200` | The tunnel is open |
| `400` | The path or the kind doesn't fit the ID |
| `404` | The ID came too late. For an ID that the host never issued, it also closes the connection |
| `409` | The ID was used before |
| Reset with `REFUSED_STREAM` | Too many streams of this kind |

### Frames

HTTP/2 can split and join the bytes of a stream anywhere. So each message in a tunnel has a header of 3 bytes: the channel, and the length in 2 bytes, big-endian. After it come 1 to 32,768 bytes.

| Channel | Task | Port | Transfer |
| --- | --- | --- | --- |
| 0 | Input, to the guest | Bytes to the guest | Bytes to the guest |
| 1 | Standard output | Bytes from the guest | Bytes from the guest |
| 2 | Standard error | | |
| 3 | Status | | Status |
| 4 | Terminal size, to the guest | | |
| 255 | `[255, 0]` from the host closes the input | `[255, 0]` from the host and `[255, 1]` from the guest: nothing more comes from this side | `[255, 0]` from the host ends an upload |

**The host refuses every other combination.** A channel that the guest may not use, a length of 0, or one above 32,768 ends the session.

A **task's status** is one of these JSON objects, and `exit` is always last:

```json
{"type": "truncated", "dropped_after": 16777216}
{"type": "exit", "code": 137, "signal": "KILL", "lost": false}
```

A **transfer's status** is `{"type": "end", "bytes": 1024, "sha256": "…"}`. The answer to the call repeats both values. If they don't match what the other side counted, the host treats the call as failed, with `transfer_mismatch`. The host also counts the bytes itself. Above its limit, it closes the tunnel and cancels the call. It never relies on the guest's limit.

### Tunnels of tasks

- **One message is one entry of the log.** The first message has the number `offset`, the next one the number after that. So both sides know the position without sending it.
- **One tunnel is the writer.** A new writer replaces the old one. Up to 3 readers can be there too. A reader that sends something gets closed.
- **Closing a tunnel means detaching.** The task goes on, and its input stays open. Only `[255, 0]` closes the input. When a task has to end because a person's connection broke, as with a foreground `run`, the host sends a `signal`. [Workload lifecycle](lifecycle.md) has that rule.
- **After `exit`, the host closes the tunnel in the normal way.** That confirms the exit code, and the guest deletes the log 10 minutes later. After any other end, the next `attach` gets the exit code again.
- **The host waits 1 second for the end of the stream** after an `exit`, then resets it.
- **The host never sends input twice.** After a break, nobody knows whether it arrived.

**Much data in both directions at once needs two streams.** Go's HTTP/2 server sends the permission to send more behind its own data on the same stream. If the guest writes and doesn't read, the stream stops after 64 KiB ([golang/go#82615](https://github.com/golang/go/issues/82615)). Only this one stream hangs, and the write limit of 2 seconds ends it.

## Limits

### Streams

| Kind | Streams at the same time |
| --- | --- |
| Hello and control | 4 |
| Tasks | 32: a writer for each of 16 tasks, and 16 readers |
| Ports | 32, of which 8 are for the workload's owner |
| Transfers | 8, of which 2 are in use at a time |
| [Network](network-egress.md) | 64 |
| Reserve | 4 |
| **Together** | **144**, as `SETTINGS_MAX_CONCURRENT_STREAMS` |

**Each stream has a window of 64 KiB, and the connection one of at least 9 MiB.** That's enough for all 144 windows. With less, a few stalled uploads could fill the connection, and no control message would get through. The price is up to 9 MiB of memory for a workload. The guest sets the same values for its direction.

### Sizes and rates

| What | Limit | Afterwards |
| --- | --- | --- |
| Control message | 64 KiB, 32 levels deep | Session ends |
| Calls at the same time | `max_calls`, up to 16 | The next one gets `too_many_calls` |
| HTTP/2 frame | 16 KiB. The host announces that | Session ends |
| Headers of a stream | 8 frames and 32 KiB | Session ends |
| New connections | 10 a second, and 4 at a time without a proof (proposed) | More have to wait |
| Frames without data | 4,096 a second | Session ends |
| New streams | 512 a second | Session ends |
| `RST_STREAM`, `SETTINGS`, `PING` | 64, 16, and 32 a second | Session ends |
| Requests from the guest | 10 a second, 10 at once | Session ends |
| Dropped messages | 100 a second, 200 at once | Session ends |
| Messages waiting for a writer | 256 | Session ends after 10 s |

A frame with data doesn't count, because the windows already limit it. At 509 MiB/s, an honest guest sends about 32,000 of those a second.

### Time

| What | Limit | Afterwards |
| --- | --- | --- |
| A control message, from its first byte to its last | 2 s | Session ends |
| A frame in a tunnel, from its first byte to its last | 2 s | Tunnel closes |
| Writing a control message | 10 s | Session ends |
| Writing a frame to a tunnel | 2 s | Tunnel closes |
| Between two messages | None | |
| Answer to a `PING`, sent every 5 s | Two missed ones | Session ends |

A tunnel that closes hurts nobody else. A program that doesn't read its input is slow, and not an attack.

The limits on rates and times are proposed. They stopped every flood in a test with hostile guests. A slow but honest guest hasn't been tested against them.

## Checks on the host

The proxy treats each message in this order. A step only runs if the one before it passed:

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
| A repeated or unknown name, or a wrong value, in a notification | Dropped, and counted |
| The same in an answer | The call fails with `bad_response` |
| An answer that no call waits for | Dropped, and counted |
| News about a task, start, or watch that the host doesn't know | Dropped, and counted |

- **Go's older `encoding/json` isn't enough.** It ignores upper and lower case in names, and takes the last of two equal ones. A guest could then show a checker one value and the program another.
- **The worst message takes 3 ms and 4 MiB.** With 100 dropped messages a second, a guest can use about a third of a CPU.
- **Logs have at most 256 bytes of an error from the schema check.** Its text can be long, and it repeats what the guest sent.
- **Nothing that the guest sends may cause a panic.** A fuzz test covers steps 1 to 7.

The guest checks what comes from the host as well, without step 5. It trusts the host, so that's only for finding mistakes.

**What a valid message says is still a claim.** A hostile guest can invent exit codes, times, and lists of changes. The host shows them, and never bases a permission on them.

### Rules for the implementation

These came from running hostile guests against a prototype:

- **The frame counter sits between TLS and HTTP/2.** It's a `net.Conn` that reads the 9-byte header of each frame. Go's own limits let 100,000 `SETTINGS` frames through. Because the wrapper isn't a TLS connection for Go, the server has to run with [`SetUnencryptedHTTP2(true)`](https://pkg.go.dev/net/http#Protocols.SetUnencryptedHTTP2). It only gets connections that have passed the proof.
- **Put a lock around each deadline.** If a handler has returned, a call of [`ResponseController.SetWriteDeadline`](https://pkg.go.dev/net/http#ResponseController.SetWriteDeadline) crashes the process with Go 1.27.3. Mark the stream as closed, under the lock, before the handler returns.
- **When a session ends, set all write deadlines to now.** Otherwise a blocked writer keeps the close waiting. Every open call has to fail over to the journal within 100 ms.
- **Read each hello completely before using any of it.**
- **Build with Go 1.27.5 or newer.** Older releases of 1.27 have a [memory error in the JSON decoder](https://pkg.go.dev/vuln/GO-2026-7038).

## Schemas

The source of all messages is [JSON Schema](https://json-schema.org/draft/2020-12), version 2020-12. The host needs lengths, patterns, and lists of allowed values for its checks anyway, and a schema states them in the contract itself.

| Path | Contents |
| --- | --- |
| `api/guest/v1/METHOD.json` | `params` and `result` of a method, such as `ContainerCreateParams` and `ContainerCreateResult` |
| `api/guest/v1/conventions.json` | Types that several methods share |
| `api/guest/v1/envelope.json` | Request, notification, answer, and error |
| `api/guest/v1/types.gen.go` | The Go types, generated by `internal/apigen` with `oapi-codegen`. They aren't in Git |
| `internal/support/wire/` | Scan and strict decoding, for both sides |
| `internal/support/wire/guestrules/` | The rules in Go, for both sides |
| `internal/support/wirecheck/` | The schema check with [`google/jsonschema-go`](https://github.com/google/jsonschema-go), for the host only |
| `internal/support/wirecheck/testdata/` | `golden/` with good and bad messages, and `released/` with the schemas and messages of the last release |

The paths are proposed.

- **The guest only links the standard library** for its messages. An architecture test keeps `wirecheck` out of it.
- **Each value has a limit.** The generator refuses a string without `maxLength` or `enum`, an integer without both bounds, an array without `maxItems`, an object that allows unknown fields, and a field without a description.
- **It only knows a short list of keywords.** `oneOf`, `if`, and `format` aren't on it. What needs them becomes a rule in Go.
- **The schemas are in the binary.** A `$ref` can't reach a file or the network.

## Versions

**The guest is never newer than the host.** The host accepts guests of its own release and of the one before. A running workload keeps its guest while the host gets an update.

- **The path has the major version.** Something that breaks the contract goes to `/v2/`. The host serves both for one release.
- **Smaller changes have a capability,** a name that the guest sends in its hello. The host leaves out a method or a field if the guest doesn't have its capability. If the workload can't do without the field, the host refuses the workload.
- **Both sides refuse unknown fields.** An older guest that ignored a new security setting would run a container with fewer limits than the host asked for. One exception: the guest ignores unknown fields in the answer to its hello, because nothing is agreed yet.

The first capabilities:

| Capability | What it allows |
| --- | --- |
| `exec.resume` | `attach` from an `offset` |
| `exec.resize` | Channel 4 and `tty_size` |
| `exec.stdin-on-resume` | Input after a new `attach` |
| `exec.readers` | Tunnels with the role `reader` |
| `call.dedupe` | The guest remembers the IDs of calls |
| `hop.rotate` | `rotateHopKey` |

**What may change within a version** depends on the direction:

| Change | In a message from the host | In a message from the guest |
| --- | --- | --- |
| Add an optional field | With a capability | Yes |
| Add a required field | No. Make it optional, and require it in Go once the capability is there | No. Make it optional |
| Add an allowed value, or raise a limit | No. Add a field, with a capability | Yes |
| Remove a value, or lower a limit | Yes | One release after the guest stopped using it |
| Remove an optional field | Yes, once the host stopped sending it | One release after the guest stopped sending it |
| Make a required field optional | No | Yes |
| Change a type, a pattern, a name, or a meaning | No. Add a field | No. Add a field |

Two tests check that on each change. One passes the messages of the last release through the new schemas, and the other way around. The other test compares each schema with its last released form.

## When something fails

![The guest agent dials, does TLS and the proof, and gets one byte. It sends its hello with versions, boot ID, and capabilities, gets 200, and opens the control stream. The proxy sends syncClock. For a command, the proxy sends exec with a task ID and a tunnel ID. The guest agent answers, opens the tunnel, and sends output entries 0 to 41. Then the connection breaks. The guest agent connects again with the same boot ID. The proxy sends syncClock and attach from entry 42 with a new tunnel ID. The guest agent sends the output from entry 42 and the exit code, and the proxy closes the tunnel to confirm it.](./vm-control-api-session.d2)

**Either everything of a session is there, or nothing.** The session ends when the connection breaks, the control stream ends, two `PING` answers are missing, or the guest goes over a limit from the tables above. [Supervision](supervision.md) describes what the host and the guest do then, and when the workload counts as `lost`.

After the new hello, the proxy goes in this order:

1. Send `syncClock`.
2. Wait 1 second for answers that the guest still has from the last session. The guest sends them on the new control stream.
3. Deal with each open call:

| Open call | What the proxy does |
| --- | --- |
| A task that has started | `attach`, from the last entry plus one |
| A start of a task or container without an answer | The same call with the same ID |
| `workspace.hydrate` | The same call with the same ID. The guest answers from memory or from `hydrated.json`, or once the work is done. If the notification went out on the dead connection, it sends it again |
| `workspaceDiff`, `extractChanges`, `writeRunFiles`, `workspace.export`, and the reading `fs.*` calls | A new call with a new tunnel. A transfer always starts from the beginning |
| `workspaceStatus`, `workspace.park`, `signal`, `shutdown`, and other calls that are safe to repeat | A new call |
| `watchPorts`, `fs.watch` | A new watch. Its result replaces the list on the host. For files, the client lists them again |
| `openPort` | Nothing. The connection is gone, and the client connects again |
| A changing `fs.*` or `git.run` | The same call with the same ID. If the guest agent has restarted since, it fails with `unavailable` (proposed) |

**The guest remembers the last 64 calls** with their answers. If an ID comes again, it sends the stored answer, or waits for the work that's under way. It never starts the work twice. This memory is gone after a restart of the guest agent, and `agent_starts` shows that.

### Mistakes and attacks

An honest guest can be slow, but it doesn't break the format. The host tells these cases apart:

| Kind | Examples | Counts as a violation |
| --- | --- | --- |
| Time ran out | A slow message, a full write queue, no hello after the proof | No |
| Wrong format | A message above 64 KiB, invalid UTF-8, an unknown channel | Yes |
| Wrong order | A stream before the hello, a second control stream, an ID that the host never issued | Yes |
| Too much | Frames, requests, or dropped messages above their rate | Yes |

Each violation ends the session and gets an audit record. **The third one in 10 minutes puts the workload into [quarantine](containment.md).**

When the host only blocks the network of a workload, the session stays. The host answers new network streams with `403` and resets the open ones. Commands and files keep working.

In a quarantine, the host pauses the machine first and then closes the connection without `GOAWAY`. No call from this list takes part, because each of them would depend on the guest.

## In the first iteration

The code in `internal/guest/rpc` and `internal/guest/pid1` has another protocol. [Command path](command-path.md) follows a command through it.

| Topic | Now |
| --- | --- |
| Encryption and proof | None. The host accepts the first connection from the guest, and no other |
| Streams | [yamux](https://github.com/hashicorp/yamux) instead of HTTP/2, with one stream for each call |
| Messages | Protocol Buffers with three fields, up to 65,536 bytes. No capabilities, and no hello |
| Calls | `Health`, `SyncClock`, `PrepareWorkspace`, `EnsureImage`, `RunContainer`, `Exec`, `Signal`, `DialPort`, `WatchPorts`, `ExtractChanges`, and `Shutdown` |
| After a break | The guest dials again, but the host has closed its port. A guest that's silent for 5 seconds loses its connection, and the host then ends the virtual machine (tbhb-dev/afakt#627) |
| Calls at the same time | 16, and a running command counts (tbhb-dev/afakt#632). The next one fails without a reason |
| Who reads the guest's messages | The supervisor itself. There's no proxy yet |

The new protocol replaces the old one before the network does its work, because the network needs it. The calls for files, Git, workspaces, and parking come after that.

## Open questions

- **One connection or two?** A second one could carry the network traffic, so that a flood there never delays a call. Recommendation: one, and a test that floods the finished proxy from a real guest on each hypervisor. The control stream has to answer within twice its normal time plus 1 ms, until the flood ends the session. If it can't, calls and tunnels move to a second connection. A corrected prototype passed 60 of 63 cases, but only without a virtual machine.
- **How does a guest agent keep its token when it restarts?** Until that's decided, a crash of the guest agent ends the workload. [Workload identity](identity.md) has the choices. Recommendation: a file in memory that only root can read.
- **Can the host replace the token of a running guest?** Recommendation: yes, with `rotateHopKey`, and never after a quarantine. Its parameters are open until then.
- **Should all methods have names with a dot?** Today, `workspaceStatus` and `workspace.park` stand side by side, and `runContainer` starts a launch and no container. Recommendation: yes, before the first release of the protocol: `workspace.status`, `launch.run`, `task.exec`, and so on. Later, it would be a new major version.
- **Are the limits right for slow, honest guests?** Recommendation: keep the proposed ones, and measure with a busy guest and a slow reader before the first release. A large upload to the guest needs a test too, because the guest then sends many `WINDOW_UPDATE` frames, which count.
- **Which tunnels need two streams for data in both directions?** Recommendation: none at first. The pair for a port would count as one of its 32. Decide when somebody measures a port or a task that stops because of it.
