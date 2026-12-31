---
description: The programs, stores, and components of afakt, and the package layers that build them.
generated:
  - role: generated
    harness: claude-code
    model: anthropic:claude-opus-5-6
    at: "2026-12-25T04:53:12Z"
status: draft
updated: "2026-12-31"
tags: [afakt, architecture]
title: Building block view
type: Architecture Overview
sidebar: {order: 5}
---

# 5. Building block view

## Containers (level 1)

Open `containers` in [workspace.dsl](workspace.dsl) for the processes and stores inside afakt. The diagrams on this page show the planned design. In the tables, (proposed) or (planned) marks a part that nobody has built yet.

![Containers](diagrams/structurizr-containers.svg)

Today, a named `afakt-worker` on a Mac takes agent launches from Temporal and runs them, one at a time. On Linux, a named worker only reports to the server. On the server's computer, a person sees the workers with `afakt worker list` and sets their labels with `afakt worker label`. `afakt worker cordon` closes one to new workloads, and `afakt worker uncordon` opens it. For one that's gone, there's `afakt worker remove`. An unnamed worker only answers health checks. A caller can start a launch through the server's Unix socket, but no `afakt` command does that yet. The result comes back on the same socket. You can start `afakt-worker` with either worker command or run it directly.

The local watchdog detects server hangs, and the remote observer (proposed) notices when the server’s computer is down.

![Programs that watch the server](diagrams/structurizr-watching.svg)

| Container | Responsibility |
| --- | --- |
| Command-line tool | `afakt` calls the API over a local socket, or through the ingress gateway (proposed). `afakt server start` and `afakt worker start` start their respective programs from the same directory. On `main`, `--local` commands start workloads directly. In the design, even workloads on the server's computer go through the API and a worker |
| Web UI | (Proposed) The dashboard, a single-page app the server embeds and serves. It watches events and attaches to sessions through the API. |
| Server | `afakt-server` serves the API and accepts supervisor-server connections. It runs the LLM gateway and the secrets service, and never starts a worker. It takes the reports of named workers and what they say about their instances, and records a stop from the owner. Claims and refusals of reserved instances go to it too. With the database lock, it also takes back reservations without progress. The design also gives it worker-server connections over mutual Transport Layer Security (TLS), proxy-server connections, the web UI, the Model Context Protocol (MCP) gateway, session owners, the fault manager, and the telemetry collector (proposed). |
| Worker | `afakt-worker` runs workloads on its host, whether an agent runs in one or not. It prepares disks and starts supervisors. A worker on the server's computer runs as its own program. The design also has it adopt running supervisors and enroll with the server (proposed). |
| Workload supervisor | `afakt-workload` holds the VM and keys. In the design, it passes the guest's connection to the proxy. The values of the workload's [entries](../../rfcs/0009-credential-brokering/index.md) go from the server through it to the proxy, without a copy that stays. It also stores and sends the audit records. In the programs in use today, it reads the guest's data and makes every connection itself. The new tree on `main` has a proxy, `cmd/afakt-workload-proxy-next`. It continues running during a worker restart, but a crash of a named worker ends its current agent run. See [Workload supervision](workloads/supervision.md). |
| Workload proxy | (Planned) `afakt-workload-proxy` reads the guest. It resolves and checks names before it connects to sites, and it adds the credentials of the entries. It has its own connection to the server, and later [tokens of its own](../../rfcs/0023-spiffe-identities/index.md#parties-and-identities). The first version has [no sandbox](../../rfcs/0019-workload-trust-boundary/steps.md#gaps), so a guest that takes over the proxy has the rights of the user's account. A later step refuses it files and programs. See [the processes](../../rfcs/0019-workload-trust-boundary/processes.md). |
| Workload guest | An untrusted Linux microVM that has one container while the workload runs, or more by design (proposed). A workload without an instance has no VM, and [keeps its disks](workloads/storage.md#stored-copies). |
| Watchdog | On the server's computer, `afakt-watchdog` can end a hung server once an hour. The service manager starts it again. Today, a person starts each check, and the restart works on a Mac. Nobody has built the rest of this row yet. If the server stays down or hangs again within the hour, the watchdog alarms the operator and attempts to start one Claude agent outside a workload. The agent runs under a dedicated user account with fixed commands, and shares the watchdog's restart limit. If the server runs but isn't ready, such as without its database, the fault manager directs recovery, and the watchdog only raises an alarm. Later, the watchdog could also start the agent at the server's request (proposed). The design proposes a watchdog for every computer with a worker. See [The watchdog](fdir/watchdog.md). |
| Observer | (Proposed) On a separate computer, `afakt-observer` alarms the operator if the watchdog's signal stops. It has no access to the server's computer. It replies to each signal so the watchdog can also detect its absence. See [The observer](fdir/observer.md). |
| Updater | `afaktup` installs and updates releases on supported hosts, including worker hosts. Server deployment is separate. See [afaktup](https://github.com/tbhb-dev/afakt/issues/571). |
| Inference server | (Proposed) Runs local models on GPU or CPU machines behind the server's model APIs. The design is open. |
| Temporal | Workflow histories and task queues. |
| NATS JetStream | (Proposed) The event stream, session transcripts, the connection registry, and an object store for launch content. Today the server starts an embedded NATS or connects to one outside. It checks the connection and sets up the stream for external events and the `AFAKT_CONTENT` bucket for workloads. afakt writes the content of workloads to the bucket, and nothing to the stream yet. |
| Database | The records that need queries, fences, or transactions. SQLite in embedded mode and PostgreSQL in hosted mode. |
| Secret store | The system keychain or, with a key file as on Linux servers, encrypted values in the database. See [Secret stores](secrets/stores.md). |

In the proposed [alarm delivery design](alarms/delivery.md), the server, watchdog, and observer each send alarms to a service that texts the operator, and then calls if the alarm is urgent. All communication starts in afakt, including requests for replies. Which service to use is open.

Use the database for fenced and queryable records. Temporal holds timers and turn order. JetStream holds transcripts, events, the connection registry, and launch content. Secret values belong in the secret store. Repository files hold fault pages and YAML alarm definitions.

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
| API server | REST under `/api/v1`. The design adds attach and exec streams and the event watch. It also has the server admit each operation with Cedar. Each one states its [audit records](audit/adding-an-action.md#statement-of-an-api-operation), and the package behind it writes them (proposed). |
| Webhook receiver | Takes GitHub's webhooks on a port of its own and checks each signature. For a signed one, it publishes an external event. See [GitHub webhooks](github-webhooks/index.md). |
| Session owner | (Proposed) The one Agent Client Protocol (ACP) client of each session assigned to it. Appends the transcript and fences writer actions with the writer epoch. |
| LLM gateway | Binds each request to its workload and logs it. On the workload API of `afakt-server-next`, a token binds it to the instance. The design also looks up the launch if there is one. It stores a record too (proposed). An [LLM profile](secrets/access.md#llm-profiles) pairs an LLM provider with a secret. The gateway adds the secret of the launch's profile, or of the one in the spec of a workload without an agent, and forwards the request. It keeps the spend ledger (proposed). |
| MCP gateway | (Proposed) Serves afakt's own tools and upstream tools on one endpoint per launch. The gateway builds the tool table and handles approvals. It decides on every call, and writes it into [a table of its own](audit/actions.md#what-gets-in-and-what-doesnt). |
| Connection endpoint | Accepts supervisor-server connections. In the design, it also accepts connections from proxies, and from workers over mutual TLS. At first, both processes of a workload use the server's Unix socket, and the supervisor shows the worker's claim. Later, each shows a [token for one service](../../rfcs/0023-spiffe-identities/tokens-and-routes.md#audiences), and the server checks that the instance is current and looks up its launch in its own records (planned). It also takes the supervisors' [audit records](audit/writing.md#from-a-supervisor-to-the-server) and acknowledges them (proposed). |
| Certificate authority | (Planned) Issues and renews SPIFFE X.509 SVIDs, and short tokens for one service each. |
| Secrets service | Creates, refreshes, and lends secrets. For a workload's entry, it checks the right and records the grant before it gives out a value (planned). Signing keys stay here, and it signs commits for workloads (planned). See [Secrets](secrets/index.md). |
| Content service | Stores the inputs that the owner uploads and the output that workers send. It returns output to the owner, and a claimed instance's input to its worker. It keeps a record in the database for each object, and sweeps what nothing refers to. It's in `internal/app/workload/content`. |
| Fault manager | (Proposed) Correlates fault reports and starts recovery. New work needs its permit. See [Fault management](fdir/index.md). |
| Telemetry collector | Collects telemetry from commands, the web UI, workers, supervisors, and the server (proposed). See [Observability](observability/index.md). |
| Scheduler | (Proposed) Chooses the worker for each workload that waits, and reserves its room there. See [Workload scheduling](workloads/scheduling.md). |
| Server workflows | (Proposed) The agent dispatcher, the [Workload workflow](workloads/workflows/workload/index.md), the session workflows, the outbox relay, alarm response, and scheduled sweeps. All run on the server's own Temporal worker. Today the server starts `AgentLauncher` on the queue of an `afakt-worker` |

## Worker components (level 2)

![Worker components](diagrams/structurizr-worker.svg)

| Component | Responsibility |
| --- | --- |
| Workload execution | (Proposed) The worker prepares and claims the reservations it receives in report answers. It starts supervisors and adopts them after a restart. The report answers also tell it which workloads to stop. On `main`, one activity, `RunHarness`, runs agent launches on the worker |
| Artifact cache | Holds verified OCI artifacts by digest, including VM images and container images. The design adds stored disks (proposed). |
| Warm pool | Keeps booted VMs ready to claim (proposed). The design omits a macOS pool because attaching disks after boot is slow. See [Workload lifecycle](workloads/lifecycle.md). |
| Telemetry endpoint | Receives and limits harness telemetry, and replaces the identity the workload reports with its assigned identity (proposed). |

On `main`, the life of each poller is generic: it dials Temporal, polls, and stops. What it registers comes from the composition root, so `internal/adapter/inbound/temporalworker` doesn't import code for agents. Today's one registration, `AgentLauncher` with its activities, is in `temporalworker/agentlaunches`, the one exception in `.go-arch-lint.yml` until [the split](workloads/scheduling.md#the-split) replaces `AgentLauncher`. For `/healthz` and `/readyz`, the server's API and the worker share `internal/support/health`, which puts only the program's state into an answer.

A named worker has one slot, guarded by the gate in `internal/app/workload`. Its one permit to poll goes out only when no other is out, and no supervisor of any name that the worker had still runs. Meanwhile, the health check and the reports go on, and the gate's answer goes into each report as the `Ready` condition. Agent launches take the slot. An instance from the server occupies the slot too, for as long as its virtual machine may still run, although only a test can create such an instance. `internal/adapter/outbound/vmprovider` reads and writes the folders of these instances. `internal/app/workerreport` puts what they say into the reports, and sends the server the outcome and the end of each one.

## Workload supervisor components (level 2)

![Workload supervisor components](diagrams/structurizr-supervisor.svg)

| Component | Responsibility |
| --- | --- |
| Workload control | Uses the control socket to manage the VM and proxy. It passes the proxy its sockets, its keys, and the values of the entries. It also stores and sends the audit records. It writes the logs, and holds the lease and quarantine flag (proposed). |
| macOS driver | Runs the VM with the Virtualization framework (`vz`). |
| Linux driver | Runs the VM with `cloud-hypervisor` without root. |
| Windows driver | (Proposed) Runs the VM with Host Compute Service (`hcs`) through a privileged VM service. Today, a driver for `hcs` exists that no program uses. |

## Workload proxy components (level 2)

![Workload proxy components](diagrams/structurizr-proxy.svg)

| Component | Responsibility |
| --- | --- |
| Guest endpoint | Ends the guest-proxy connection, which the guest dials. In Transport Layer Security (TLS) 1.3, the guest checks the proxy's certificate. Then the guest serves HTTP/2, and the proxy is the client, for egress, control, and tunnels. Once the guest [checks a workload's certificate](../../rfcs/0019-workload-trust-boundary/processes.md#needs-of-the-guests-http-api), a later step, it shows none of its own. Until then, both ends show one of the boot. Guards the host against a hostile guest with stream budgets, frame limits, and deadlines. |
| [Egress mediator](../../terms/egress-mediator.md) | (Planned) Resolves names and checks them against the built-in deny list before applying Cedar policy. Connects only to an address that it checked. Today the supervisor does this, without a policy. |
| Credential entries | (Planned) Matches each request at a destination with a credential against the workload's [entries](../../rfcs/0009-credential-brokering/requests.md), and adds the value, which stays only in memory. A request that doesn't match goes on without it. |
| Reconcile loop | (Proposed) Compares the workload specification with its containers and decides start order, restarts, probes, and completion. |
| Proxy endpoints | The [model endpoint](../../terms/model-endpoint.md) receives connections to `llm.afakt.internal`. Separate endpoints (proposed) receive tool calls to `mcp.afakt.internal` and API calls to `api.afakt.internal`. They end the harness’s TLS. The model endpoint preserves the placeholder for the gateway to check, and the others remove guest credentials. The proxy passes requests to the server over the [proxy-server connection](../../terms/proxy-server-connection.md). |

## Workload guest components (level 2)

![Workload guest components](diagrams/structurizr-guest.svg)

| Component | Responsibility |
| --- | --- |
| s6 | (Proposed) Runs as PID 1 and supervises containerd, `afakt-guest-agent`, and add-on services such as Docker. It loads the eBPF hooks at startup. It also reaps processes and shuts down the guest. Today, s6 only prepares the kernel. Then `afakt-guest-init` runs as PID 1 and starts containerd. |
| `afakt-guest-agent` | Dials the guest-proxy connection and drives containerd. It captures traffic and answers DNS. Today, it's a part of `afakt-guest-init`. As a program of its own, it also mounts disks attached after boot (proposed). |
| containerd | Creates containers and starts each main process and each command from `exec`. |
| `afakt-launch` | Applies Landlock and becomes the command. A container without a command runs `catatonit`. |
| Agent harness | Claude Code, Codex, or Antigravity runs headless or through its ACP adapter (proposed). Today, a launch on a named worker runs Claude Code, Codex, or Antigravity, headless. |
| `af` | The command for agents. Calls the REST API through `api.afakt.internal` without holding a credential (proposed). The server authenticates the launch, which also identifies its agent, and authorizes each request. |

The proxy refuses `api.afakt.internal` and `mcp.afakt.internal` until the API can authenticate requests. After that, the API name opens only for a workload with an [`afaktAPI` entry](../../rfcs/0023-spiffe-identities/tokens-and-routes.md#a-program-in-the-workload). It opens the MCP name only once the MCP gateway is available too. See [Workload identity](workloads/identity.md#who-may-use-a-workload) and [Internal names](workloads/network-egress.md#internal-names).

## Packages (level 3)

afakt's code follows ports and adapters, also called hexagonal architecture. Decisions are in the middle, in packages that don't import anything from the outside. Around them, adapters talk to databases, sockets, and other programs. For each program, one package connects the two.

| Layer | Packages | What belongs there | Example |
| --- | --- | --- | --- |
| Domain | `internal/domain/*` | Entities, values, errors, and pure rules. A function here gets everything it needs as arguments, and doesn't read or write anything itself. | `domain/network` says whether a connection goes to the model proxy. |
| Application | `internal/app/*` | Use cases. They decide on the order of the steps and on what a failure means, and declare the interfaces to the outside that they call. | `app/watchdog` decides when to restart a server that hangs. |
| Workflows | `internal/workflow`, `internal/workflow/activities` | Temporal workflows and activities. Only activities call the app layer. | `workflow` starts an agent launch on a worker's queue. |
| Inbound adapters | `internal/adapter/inbound/*` | Whatever accepts calls from outside and turns them into calls of a use case. | `inbound/httpapi` serves the API. |
| Outbound adapters | `internal/adapter/outbound/*` | Whatever a use case reaches outside, such as a store, a vendor's service, Git, or a file of afakt. An adapter also translates the errors of its other side, and leaves what they mean for the product to a use case. | `outbound/egress` dials public addresses. |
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

Code for agents, such as launches, harnesses, and sessions, gets packages of its own, such as `internal/domain/agent` and `internal/app/agent`. Workload packages never import them (proposed). [Agent architecture](agents/index.md#the-boundary) has the line between the two.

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

First it builds the parts and connects them. Then it starts them, waits, and stops them in order. The code between the parts always has another home, even if it's one line. For example, a check whether a socket belongs to the right user is a driver's work, and the choice to retry is a use case's. Entry packages only pass on values, and leave the choice of adapters and drivers to the composition root. On `main`, `afakt` and the worker share `bootstrap/localworkload`.

A composition root is one file and at most one test. Its test only shows that the program starts, answers, refuses a wrong start, and stops. With an interface or a method, the root would have behavior of its own. To replace a part, a test passes in another value, such as an address, a folder, or its own version of the use case's interface.

`main` isn't there yet. `test/layers/exceptions.yaml` lists each file that still has to move, with the reason, and the list only gets shorter.

### What CI checks

CI enforces the dependency direction with `go-arch-lint` and `depguard`. In `.go-arch-lint.yml`, each package is a component of its own, with a list of the packages that it may import. `//test/layers:layers_test` refuses anything but composition in a composition root, and `//test/systems:systems_test` refuses code for one operating system outside the drivers. The first test misses a decision in a plain function that imports nothing on its list. Reviewers have to look for those. Every adapter of an interface must pass the same contract suite. The [Go boundaries standard](../../../../../rules/engineering/go/boundaries.yaml) has the rules.
