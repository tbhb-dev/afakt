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
updated: "2026-12-26"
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

| Layer | Packages | Contents |
| --- | --- | --- |
| Domain | `internal/domain/*` | Entities, values, errors, and pure rules, with dependencies on nothing outside the layer. `internal/domain/port` still has interfaces, which move [beside their callers](08-crosscutting-concepts.md#interfaces-and-adapters) (planned). |
| Application | `internal/app/*` | Use cases such as intake, dispatch, runner, session, workspace, the gateways, and alarms, and the interfaces to the outside that they call. |
| Workflows | `internal/workflow`, `internal/workflow/activities` | The Temporal workflows and activities. Activities are the one part that calls the app layer. |
| Inbound adapters | `internal/adapter/inbound/*` | The HTTP API, connection endpoints, and webhook receiver. |
| Outbound adapters | `internal/adapter/outbound/*` | Stores, Temporal, NATS, the secret store, identity, Cedar, network access, the portable VM provider, Git, the forge, and native harness tools. Adapters call driver interfaces for host-specific behavior. |
| Drivers | `internal/driver`, `internal/driver/{macos,linux,windows}` | The shared interfaces and their host implementations for hypervisors, keychains, service managers, directories, and processes. Drivers never import adapters. Each hypervisor has a package below the host driver, such as `linux/cloudhypervisor`. See [Driver layer](https://github.com/tbhb-dev/afakt/issues/899). |
| Composition roots | `internal/cmd/<binary>/factory`, `internal/bootstrap/{afaktup,server,worker,workload}` | Each program has its own composition root and a folder in `cmd/`: `afakt`, `afakt-server`, `afakt-worker`, `afakt-workload`, `afakt-workload-proxy`, `afakt-watchdog`, `afakt-observer`, `afaktup`, and `af`. The guest's programs, such as `afakt-launch`, have folders there too. See [Program layout](https://github.com/tbhb-dev/afakt/issues/969). |
| Guest | `internal/guest/*` | The guest agent and launcher, linked with a small allowed set of packages. |

CI enforces the dependency direction with `go-arch-lint` and `depguard`. In `.go-arch-lint.yml`, each package is a component of its own, with a list of the packages that it may import. Every adapter of an interface must pass the same contract suite.
