---
description: The programs, stores, and components of afakt, and the package layers that build them.
generated:
  - role: generated
    harness: claude-code:2.1.330
    model: anthropic:claude-sonnet-5-6
    effort: high
    surface: sdk-cli
    session: sha-256-64:62a5b28813a5f903
    at: "2026-12-24T02:47:06Z"
status: draft
updated: "2026-12-27"
tags: [afakt, architecture]
title: Building block view
type: Architecture Overview
sidebar: {order: 5}
---

# 5. Building block view

## Containers (level 1)

Open `containers` in [workspace.dsl](workspace.dsl) for the processes and stores inside afakt.

![Containers](diagrams/structurizr-containers.svg)

Today, a named `afakt-worker` takes agent launches from Temporal and runs them on its Mac, one at a time. An unnamed worker only answers health checks. The server takes launch requests on its Unix socket, but no `afakt` command sends one yet, and the server returns a launch's result on the same socket. You can start `afakt-worker` with either worker command or run it directly.

The local watchdog detects server hangs, and the remote observer notices when the server’s computer is down.

![Programs that watch the server](diagrams/structurizr-watching.svg)

| Container | Responsibility |
| --- | --- |
| Command-line tool | `afakt` calls the API over a local socket or through the ingress gateway. `afakt server start` and `afakt worker start` start their respective programs from the same directory. With `--local`, the command runs a workload on this computer without a worker or Temporal. An agent in a local workload still needs the server for model requests. |
| Web UI | The dashboard, a single-page app the server embeds and serves. It watches events and attaches to sessions through the API. |
| Server | `afakt-server` serves the API and web UI and accepts worker links and supervisor connections. It runs the LLM and Model Context Protocol (MCP) gateways, session owners, secrets service, fault manager, and proposed telemetry collector. It never starts a worker. |
| Worker | `afakt-worker` runs launcher activities on each host of managed workloads. It prepares disks and starts and adopts supervisors. A worker on the server's computer runs as its own service and enrolls like any other worker. |
| Workload supervisor | `afakt-workload` holds the VM and keys and makes every connection. It continues running during a worker restart. Its confined child parses the guest data. See [Workload supervision](workloads/supervision.md). |
| Workload proxy | `afakt-workload-proxy` parses data from the guest. The supervisor copies its bytes to and from the outside. The proxy can't open files, sockets, or programs. See [Workload supervision](workloads/supervision.md). |
| Workload guest | An untrusted Linux microVM with one or more containers while the workload runs. An `exited` workload keeps its disks on the host and has no VM. |
| Watchdog | On the server's computer, `afakt-watchdog` can end a hung server once an hour. The service manager starts it again. If the server stays down or hangs again within the hour, the watchdog alarms the operator and attempts to start one Claude agent outside a workload. The agent runs under a dedicated user account with fixed commands, and shares the watchdog's restart limit. If the server runs but isn't ready, such as without its database, the fault manager directs recovery, and the watchdog only raises an alarm. Later, the watchdog could also start the agent at the server's request (proposed). The design proposes a watchdog for every computer with a worker. See [The watchdog](fdir/watchdog.md). |
| Observer | On a separate computer, `afakt-observer` alarms the operator if the watchdog's signal stops. It has no access to the server's computer. In the proposed signal exchange, it replies to each signal so the watchdog can also detect its absence. See [The observer](fdir/observer.md). |
| Updater | `afaktup` installs and updates releases on supported hosts, including worker hosts. Server deployment is separate. See [afaktup](https://github.com/tbhb-dev/afakt/issues/571). |
| Inference server | Runs local models on GPU or CPU machines behind the server's model APIs. The design is open. |
| Temporal | Workflow histories and task queues. |
| NATS JetStream | The event stream, session transcripts, the link registry, and an object store for launch content. |
| Database | The records that need queries, fences, or transactions. SQLite in embedded mode and PostgreSQL in hosted mode. |
| Secret store | The system keychain or, on Linux servers, encrypted files (proposed). See [Secret stores](secrets/stores.md). |

In the proposed [alarm delivery design](alarms/delivery.md), the server, watchdog, and observer each send alarms to a service that texts the operator, and then calls if the alarm is urgent. All communication starts in afakt, including requests for replies. Which service to use is open.

Use the database for fenced and queryable records. Temporal holds timers and turn order. JetStream holds transcripts, events, the link registry, and launch content. Secret values belong in the secret store. Repository files hold fault pages and YAML alarm definitions.

### Names of long-running programs

Services and containers start `afakt-server` and `afakt-worker` directly. In these names, `NAME` is the role of any long-running program of afakt, such as `server` or `worker`:

| What | Name |
| --- | --- |
| Program, its folder in `cmd/`, systemd unit, and Windows service | `afakt-NAME` |
| launchd label | `dev.afakt.NAME` |
| Identifier in the macOS code signature | `dev.tbhb.afakt-NAME` |
| Log field `service` | `NAME` |
| OpenTelemetry `service.name` (proposed) | `afakt-NAME` |

## Server components (level 2)

![Server components](diagrams/structurizr-server.svg)

![Server components that start and record work](diagrams/structurizr-server-work.svg)

| Component | Responsibility |
| --- | --- |
| API server | REST under `/api/v1`, attach and exec streams, and the event watch. Admits every operation with Cedar and writes its audit entry. |
| Session owner | The one Agent Client Protocol (ACP) client of each session assigned to it. Appends the transcript and fences writer actions with the writer epoch. |
| LLM gateway | Binds each request to its launch and records it. An [LLM profile](secrets/access.md#llm-profiles) pairs an LLM provider with a secret. The gateway adds the secret of the launch's profile and forwards the request. It keeps the spend ledger. |
| MCP gateway | Serves afakt's own tools and upstream tools on one endpoint per launch. The gateway builds the tool table and handles approvals. It decides and records every call. |
| Connection endpoint | Accepts each worker link and supervisor connection. Verifies the certificate and launch token for each stream from a managed launch. It binds the stream to the running launch. |
| Certificate authority | Issues and renews SPIFFE X.509 SVIDs. |
| Secrets service | Creates, refreshes, and lends secrets. See [Secrets](secrets/index.md). |
| Fault manager | Correlates fault reports and starts recovery. New work needs its permit. See [Fault management](fdir/index.md). |
| Telemetry collector | Collects telemetry from commands, the web UI, workers, supervisors, and the server (proposed). See [Observability](observability/index.md). |
| Forge proxy | Adds a read-only token to fetch the workload's repository (proposed). See [Network credentials](workloads/network-credentials.md). |
| Committer | Checks a launch's patch against a trusted copy of the repository and signs the commit (proposed). |
| Server workflows | The agent dispatcher, the session workflows, the outbox relay, alarm response, and the scheduled sweeps. |

## Worker components (level 2)

![Worker components](diagrams/structurizr-worker.svg)

| Component | Responsibility |
| --- | --- |
| Launcher activities | Prepare the workspace, provision the workload, run the harness, collect the result and clean up, on the worker's own task queue. |
| Artifact cache | Holds verified OCI artifacts by digest, including VM images, container images, workspace images, and suspended disks. |
| Warm pool | Keeps booted VMs ready to claim (proposed). The design omits a macOS pool because attaching disks after boot is slow. See [Workload lifecycle](workloads/lifecycle.md). |
| Telemetry endpoint | Receives and limits harness telemetry, and replaces the identity the workload reports with its assigned identity (proposed). |

## Workload supervisor components (level 2)

![Workload supervisor components](diagrams/structurizr-supervisor.svg)

| Component | Responsibility |
| --- | --- |
| Workload control | Uses the control socket to manage the VM and proxy. It holds the lease and quarantine flag and writes the logs. |
| [Egress mediator](../../terms/egress-mediator.md) | Resolves names and checks them against the built-in deny list before applying Cedar policy. The supervisor dials an address it checked. |
| macOS driver | Runs the VM with the Virtualization framework (`vz`). |
| Linux driver | Runs the VM with `cloud-hypervisor` without root. |
| Windows driver | Runs the VM with Host Compute Service (`hcs`) through a privileged VM service. |

## Workload proxy components (level 2)

![Workload proxy components](diagrams/structurizr-proxy.svg)

| Component | Responsibility |
| --- | --- |
| Guest endpoint | Ends the guest's Transport Layer Security (TLS) 1.3 session, and accepts only the client certificate of that workload's guest. Serves HTTP/2 for egress, control, and tunnels. Guards the host against a hostile guest with stream budgets, frame limits, and deadlines. |
| Reconcile loop | Compares the workload specification with its containers and decides start order, restarts, probes, and completion. |
| Proxy endpoints | The [model endpoint](../../terms/model-endpoint.md) receives connections to `llm.afakt.internal`. Separate endpoints receive tool calls to `mcp.afakt.internal` and API calls to `api.afakt.internal`. They end the harness’s TLS. The model endpoint preserves the placeholder for the gateway to check, and the others remove guest credentials. The proxy passes requests to the server over the supervisor connection. |

## Workload guest components (level 2)

![Workload guest components](diagrams/structurizr-guest.svg)

| Component | Responsibility |
| --- | --- |
| s6 | Runs as PID 1 and supervises containerd, `afakt-guest-agent`, and add-on services such as Docker. It loads the eBPF hooks at startup. It also reaps processes and shuts down the guest. |
| `afakt-guest-agent` | Dials the guest connection and drives containerd. It mounts disks attached after boot. It captures traffic and answers DNS. |
| containerd | Creates containers and starts each main process and each command from `exec`. |
| `afakt-launch` | Applies Landlock and becomes the command (proposed). A container without a command runs `catatonit`. |
| Agent harness | Claude Code, Codex, or Antigravity runs headless or through its ACP adapter. |
| `af` | Calls the REST API through `api.afakt.internal` without holding a credential. The server authenticates the launch and authorizes each request. |

The proxy refuses `api.afakt.internal` and `mcp.afakt.internal` until the API can authenticate requests. It opens the MCP name only once the MCP gateway is available too. See [Workload identity](workloads/identity.md#who-may-use-a-workload) and [Internal names](workloads/network-egress.md#internal-names).

## Packages (level 3)

afakt's code follows ports and adapters, also called hexagonal architecture. Decisions are in the middle, in packages that don't import anything from the outside. Around them, adapters talk to databases, sockets, and other programs. For each program, one package connects the two.

| Layer | Packages | What belongs there | Example |
| --- | --- | --- | --- |
| Domain | `internal/domain/*` | Entities, values, errors, and pure rules. A function here gets everything it needs as arguments, and doesn't read or write anything itself. `internal/domain/port` still has interfaces, which move [beside their callers](08-crosscutting-concepts.md#interfaces-and-adapters) (planned). | `domain/network` says whether a connection goes to the model proxy. |
| Application | `internal/app/*` | Use cases. They decide on the order of the steps and on what a failure means, and declare the interfaces to the outside that they call. | `app/watchdog` decides when to restart a server that hangs. |
| Workflows | `internal/workflow`, `internal/workflow/activities` | Temporal workflows and activities. Only activities call the app layer. | `workflow` starts an agent launch on a worker's queue. |
| Inbound adapters | `internal/adapter/inbound/*` | Whatever accepts calls from outside and turns them into calls of a use case. | `inbound/httpapi` serves the API. |
| Outbound adapters | `internal/adapter/outbound/*` | Whatever a use case reaches outside, such as a store, a vendor's service, Git, or a file of afakt. An adapter also translates the errors of its other side. | `outbound/egress` dials public addresses. |
| Supervisor adapters | `internal/adapter/control`, `internal/adapter/supervisor` | Both ends of the control socket, and the session with the guest. They're neither inbound nor outbound, because the worker, `afakt`, and the supervisor share them. | `adapter/control` checks the key of a request. |
| Drivers | `internal/driver/<job>`, `internal/driver/{linux,macos,windows}`, `internal/driver/<concern>/host` | Code that depends on the operating system, such as owners, modes, and signals. See [Code for one operating system](#code-for-one-operating-system). Drivers never import adapters. | `driver/diskspace` asks how much room a disk has. |
| Settings | `internal/config` | Reads and checks settings, and says what they mean, such as whether the model socket is on. | `config` refuses a public address for the API. |
| Shared libraries | `internal/support/*` | Mechanics that would work the same in any other program. | `support/atomicfile` replaces a file in one step. |
| Commands | `internal/cmd/<binary>`, `internal/cmdutil` | One package for each command, which turns flags into a request and a result into text. The entry package `internal/cmd/<binary>/<binary>` reads the arguments, the environment, and the streams, and passes them on. | `cmd/af/pr/size` is `af pr size`. |
| Composition roots | `internal/bootstrap/*` | Builds the parts of a program, connects, starts, and stops them. See [Composition roots](#composition-roots). | `bootstrap/watchdog` builds one check. |
| Guest | `internal/guest/*` | Guest agent and launcher, linked with a small allowed set of packages. | `guest/launch` applies Landlock. |

### A place for new code

Take the first line that fits:

1. It works on one operating system only: a driver.
2. More than one package needs it, and it would make sense in a program that has nothing to do with afakt: a shared library.
3. Something outside the program is on its other side: an adapter.
4. A setting gets its meaning there: `config`.
5. It decides something without calling the outside: a rule of the domain.
6. It decides something and also calls the outside: a use case.

If the code only connects such parts, it's composition.

### Code for one operating system

A small job that every system does in its own way is one package below `internal/driver`. The build picks the file, and callers can't tell the systems apart. For example, `driver/diskspace` has these files:

| File | Content |
| --- | --- |
| `diskspace.go` | The exported function, for every system |
| `diskspace_unix.go` | What Linux and macOS share, with the line `//go:build unix`, because Go ignores this suffix |
| `diskspace_windows.go` | The code for Windows |

Where Linux and macOS differ, the package has a file that ends in `_linux.go` and one that ends in `_darwin.go`.

The folders `linux`, `macos`, and `windows` hold what only one system has, such as its hypervisor. A `host` package picks one of these drivers at build time. `main` isn't there yet: small jobs such as `driver/files` still have a package in each folder and a `host` package. Each moves into one package (planned).

### Composition roots

Only a composition root says which adapter each interface gets, and that holds for small programs too.

First it builds the parts and connects them. Then it starts them, waits, and stops them in order. The code between the parts always has another home, even if it's one line. For example, a check whether a socket belongs to the right user is a driver's work, and the choice to retry is a use case's. Entry packages only pass on values, and leave the choice of adapters and drivers to the composition root. When programs run the same parts, they can share a composition root, as `afakt` and the worker do with `bootstrap/localworkload`.

A composition root is one file and at most one test. Its test only shows that the program starts, answers, refuses a wrong start, and stops. With an interface or a method, the root would have behavior of its own. To replace a part, a test passes in another value, such as an address, a folder, or its own version of the use case's interface.

`main` isn't there yet. `test/layers/exceptions.yaml` lists what still has to move, and the list only gets shorter. For example, `afakt`, `afakt-watchdog`, `release-list`, and `release-root` still pick an adapter or a driver in their entry packages, and so does `internal/cmdutil/service`.

### What CI checks

CI enforces the dependency direction with `go-arch-lint` and `depguard`. In `.go-arch-lint.yml`, each package is a component of its own, with a list of the packages that it may import. `//test/layers:layers_test` refuses anything but composition in a composition root, and `//test/systems:systems_test` refuses code for one operating system outside the drivers. The first test misses a decision in a plain function that imports nothing on its list. Reviewers have to look for those. Every adapter of an interface must pass the same contract suite. The [Go boundaries standard](../../../../../rules/engineering/go/boundaries.yaml) has the rules.
