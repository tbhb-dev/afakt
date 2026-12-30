workspace "afakt" "The architecture of afakt, a factory that runs AI agents in microVMs through Temporal workflows and keeps the record of their work." {
    !identifiers hierarchical

    model {
        operator = person "Operator" "Runs afakt, adds secrets for models, steers agent work and answers alarms."
        caller = person "Caller" "A person, agent or automation that creates agents, sends them messages and reads their results."

        providers = softwareSystem "Model providers" "Anthropic, OpenAI and Google, reached for model traffic, sign-ins and usage reports." "External"
        forge = softwareSystem "Forge" "Hosts repositories, sends webhooks and receives afakt's signed commits." "External"
        mcpUpstreams = softwareSystem "MCP upstreams" "Remote MCP servers whose tools agents may call." "External"
        registry = softwareSystem "Image registry" "Serves afakt's releases, its signed VM images and container images." "External"
        telemetry = softwareSystem "Telemetry stack" "The operator's OpenTelemetry back end, in hosted mode." "External"
        internet = softwareSystem "Internet" "Package indexes and other sites that a workload may reach." "External"
        messaging = softwareSystem "Message and call service" "Proposed delivery design. An external service delivers alarms and holds replies. afakt initiates each exchange. The choice of service is open." "External"

        afakt = softwareSystem "afakt" "A software factory. Runs AI agents in microVMs and keeps the record of their work." {
            # The arc42 pages and decision records stay Markdown files read
            # beside this workspace. Structurizr's importers don't skip YAML
            # frontmatter, and the MADR importer stamps records without a
            # date field with the build time, which breaks the freshness test.
            properties {
                "structurizr.inspection.model.softwaresystem.documentation" "ignore"
                "structurizr.inspection.model.softwaresystem.decisions" "ignore"
            }

            cli = container "CLI" "afakt, the command for people. Calls the API. With --local, it runs a workload on this machine without a worker." "Go"
            webUi = container "Web UI" "The single-page dashboard, served by the server and run in the browser." "React, TypeScript"

            server = container "Server" "afakt-server, the control plane. Serves the API, and runs the gateways, the session owners, the secrets service and the fault manager." "Go" {
                api = component "API server" "Serves REST and JSON under /api/v1, attach and exec streams, and the event watch. Admits each operation with Cedar. The application code behind it writes the audit records that the operation states (proposed)." "Go, chi"
                webhooks = component "Webhook receiver" "Takes GitHub's webhooks on a port of its own, checks the signature and publishes an external event." "Go"
                sessionOwner = component "Session owner" "The ACP client of each agent session it owns. Appends the transcript and fences writer actions." "Go"
                llmGateway = component "LLM gateway" "Binds each model request to its running launch, records it, adds the secret of the launch's LLM profile and forwards it. Keeps the spend ledger." "Go"
                mcpGateway = component "MCP gateway" "One MCP endpoint per launch, also for afakt's own tools. Freezes the tool table, handles approvals, and decides and records each call." "Go"
                forgeProxy = component "Forge proxy" "Proposed. Adds a read-only token to a fetch of the workload's repository." "Go"
                connections = component "Connection endpoint" "Accepts worker links and supervisor connections. Verifies SVIDs and checks the launch token on each stream from a managed launch. Binds each stream to its launch. Checks and confirms signed audit records (proposed)." "Go"
                identity = component "Certificate authority" "Issues SPIFFE X.509 SVIDs to servers, workers and workload supervisors." "Go, go-spiffe"
                secrets = component "Secrets service" "Creates, refreshes and lends secrets. Each type has a provider in the server's code." "Go"
                faultManager = component "Fault manager" "Collects fault reports, finds a common cause, starts recovery, gives permits for new work and keeps safe mode." "Go"
                collector = component "Telemetry collector" "Proposed. Receives telemetry from commands, the web UI, workers, supervisors and the server. Stores or exports it. Agents, the web UI and detectors read it through the server." "Go, OpenTelemetry"
                committer = component "Committer" "Proposed. Checks a launch's patch against a trusted copy of the repository and makes the signed commit." "Go"
                workflowsServer = component "Server workflows" "The agent dispatcher, the workload dispatcher, the session workflows, the outbox relay, alarm response and the scheduled sweeps." "Go, Temporal SDK"
                scheduler = component "Scheduler" "Proposed. Chooses the worker for each workload that waits, and reserves its room there." "Go"
            }

            worker = container "Worker" "afakt-worker runs on hosts of managed workloads, including beside a server. Prepares disks and starts and adopts supervisors. Local workloads use no worker." "Go" {
                workloadRunner = component "Workload runner" "Proposed. Claims a workload, prepares its workspace, and follows its VM from the boot to the cleanup. Doesn't know agents." "Go, Temporal SDK"
                cache = component "Artifact cache" "The local store of verified OCI artifacts: VM images, container images, workspace images and suspended disks." "Go"
                pool = component "Warm pool" "Proposed. Keeps booted machines without a workload ready to claim. macOS has no warm pool in this design." "Go"
                harnessTelemetry = component "Telemetry endpoint" "Proposed. Accepts and limits harness telemetry and supplies the workload identity." "Go, OpenTelemetry"
            }

            supervisor = container "Workload supervisor" "afakt-workload, one process per workload. Holds the VM and the keys, and makes every connection. Never parses guest data. Outlives worker restarts." "Go" {
                control = component "Workload control" "Serves the control socket. Starts and ends the VM and the proxy, and keeps the lease, the quarantine flag and the logs." "Go"
                egressMediator = component "Egress mediator" "Resolves each name, checks its addresses against the built-in deny list and then applies Cedar policy. The supervisor dials an address it checked." "Go, Cedar"
                driverMacos = component "macOS driver" "Runs the VM with Apple's Virtualization framework (vz)." "Go, cgo" "Driver"
                driverLinux = component "Linux driver" "Runs the VM in a confined cloud-hypervisor process, without root." "Go" "Driver"
                driverWindows = component "Windows driver" "Runs the VM with the Host Compute Service (hcs), through a privileged VM service." "Go" "Driver"
            }

            proxy = container "Workload proxy" "afakt-workload-proxy, the confined child of each workload supervisor. Reads everything the guest sends and can't open a file, a socket or a program." "Go" {
                guestEndpoint = component "Guest endpoint" "Ends the guest connection: TLS 1.3 that accepts only this guest's client certificate, then HTTP/2 for network, control and tunnels." "Go"
                reconcileLoop = component "Reconcile loop" "Compares the spec with the containers. Decides start order, restarts, probes and completion." "Go"
                proxyEndpoints = component "Proxy endpoints" "End TLS for llm, mcp and api under afakt.internal. The model endpoint serves llm. Both api and mcp require API authentication. mcp also needs the MCP gateway." "Go"
            }

            guest = container "Workload guest" "An untrusted Linux microVM with one or more containers and no network device. An exited workload keeps its disks on the host and has no VM." "Linux" "Guest" {
                s6 = component "s6" "PID 1. Orders and supervises containerd, afakt-guest-agent and the services of add-ons, and shuts down." "s6"
                guestAgent = component "afakt-guest-agent" "Dials the proxy, mounts disks attached after boot, captures guest traffic, answers DNS and drives containerd." "Go"
                containerd = component "containerd" "Creates the containers and starts each main process and each exec." "containerd"
                launcher = component "afakt-launch" "Applies Landlock in the container, then becomes the command." "Go"
                harness = component "Agent harness" "Claude Code, Codex or Antigravity, run headless or through its ACP adapter." "Untrusted"
                af = component "af" "The command for agents inside a launch. Calls the REST API through api.afakt.internal once API authentication is available." "Go"
            }

            inference = container "Inference server" "Direction, with its design open. Runs local models on GPU and CPU machines. Only the server calls it." "Python (open)"

            watchdog = container "Watchdog" "afakt-watchdog watches the local server. It can end a hung server once an hour. If the server stays down or hangs again within the hour, the watchdog raises an alarm and attempts to start one repair agent. For a server that runs but isn't ready, it only raises an alarm." "Go"
            repairAgent = container "Repair agent" "Claude runs outside a workload under a separate user account with fixed commands. Shares the watchdog's limit of one automatic server restart per hour." "Claude Code"
            observer = container "Observer" "afakt-observer runs on another computer. Replies to the watchdog and raises an alarm if its signal stops. Has no access to the server's computer." "Go"
            serverComputer = container "Server's computer" "What the repair agent works on: afakt's logs, state and caches, and the service manager that starts the server." "Linux, macOS, Windows" "Infrastructure"

            temporal = container "Temporal" "Holds workflow histories and dispatches tasks. Embedded in embedded mode, a cluster in hosted mode." "Temporal" "Infrastructure"
            jetstream = container "NATS JetStream" "The event stream fed by the outbox, one capped transcript stream per session, the link registry and launch content." "NATS" "Infrastructure"
            database = container "Database" "Agents, launches, sessions, workloads, workspaces, secrets metadata, faults, alarms, idempotency keys, the audit log and the outbox. SQLite or PostgreSQL." "SQLite, PostgreSQL" "Database"
            secretStore = container "Secret store" "Holds secret values in the system keychain. Encrypted files on a Linux server are proposed." "Keychain, encrypted files (proposed)" "Database"
        }

        # People and outside systems
        operator -> afakt.cli "Adds secrets, steers agents and answers alarms" "Terminal"
        operator -> afakt.webUi "Watches work, attaches to sessions and answers approvals" "Browser"
        caller -> afakt.server.api "Creates agents and reads results" "HTTPS, JSON"
        afakt.cli -> afakt.server.api "Calls the API. Command telemetry is proposed." "HTTPS or Unix socket"
        afakt.cli -> afakt.supervisor.control "Runs local workloads" "Control socket"
        afakt.webUi -> afakt.server.api "Calls and attaches" "HTTPS, SSE, WebSocket"
        forge -> afakt.server.webhooks "Sends webhooks" "HTTPS"
        afakt.server.committer -> forge "Pushes the signed commit" "HTTPS"
        afakt.server.forgeProxy -> forge "Fetches one repository" "HTTPS"
        afakt.server.llmGateway -> providers "Forwards model requests" "HTTPS"
        afakt.server.secrets -> providers "Signs in, checks and refreshes with the vendors' own tools" "HTTPS"
        afakt.server.mcpGateway -> mcpUpstreams "Calls tools" "MCP over HTTPS"
        afakt.worker.cache -> registry "Pulls signed images" "OCI"
        afakt.server.collector -> telemetry "Exports telemetry in hosted mode" "OTLP"
        afakt.supervisor.egressMediator -> internet "Dials allowed destinations" "TCP, UDP"
        afakt.supervisor.egressMediator -> afakt.worker.harnessTelemetry "Passes harness telemetry" "OTLP"
        afakt.server -> messaging "Sends alarms and asks for answers" "HTTPS"
        messaging -> operator "Sends a text message, then calls if it's urgent" "Phone"

        # Inside the server
        afakt.server.api -> afakt.server.workflowsServer "Starts workflows" "In process"
        afakt.server.api -> afakt.server.sessionOwner "Relays attach and messages" "In process"
        afakt.server.api -> afakt.server.secrets "Manages secrets" "In process"
        afakt.server.connections -> afakt.server.llmGateway "Hands model requests" "In process"
        afakt.server.connections -> afakt.server.mcpGateway "Hands tool calls" "In process"
        afakt.server.connections -> afakt.server.forgeProxy "Hands repository fetches" "In process"
        afakt.server.connections -> afakt.server.api "Forwards API requests from af" "In process"
        afakt.server.connections -> afakt.server.sessionOwner "Carries ACP bytes" "In process"
        afakt.server.connections -> afakt.server.identity "Renews SVIDs" "In process"
        afakt.server.connections -> afakt.server.faultManager "Hands fault reports" "In process"
        afakt.server.connections -> afakt.server.collector "Hands telemetry" "In process"
        afakt.server.llmGateway -> afakt.server.secrets "Borrows the profile's secret" "In process"
        afakt.server.mcpGateway -> afakt.server.secrets "Borrows upstream secrets" "In process"
        afakt.server.forgeProxy -> afakt.server.secrets "Borrows a read token" "In process"
        afakt.server.committer -> afakt.server.secrets "Borrows a write token and the signing key" "In process"
        afakt.server.workflowsServer -> afakt.server.faultManager "Asks before new work" "In process"
        afakt.server.faultManager -> afakt.server.workflowsServer "Raises alarms" "In process"
        afakt.server.workflowsServer -> afakt.server.committer "Has a launch's patch committed" "In process"
        afakt.server.workflowsServer -> afakt.server.scheduler "Has a workload placed" "In process"
        afakt.server.scheduler -> afakt.database "Reads the workers and reserves room" "SQL"
        afakt.server.api -> afakt.database "Reads and writes records and the outbox" "SQL"
        afakt.server.faultManager -> afakt.database "Keeps the history of faults" "SQL"
        afakt.server.sessionOwner -> afakt.jetstream "Appends transcripts" "NATS"
        afakt.server.workflowsServer -> afakt.temporal "Runs workflows" "gRPC"
        afakt.server.workflowsServer -> afakt.jetstream "Publishes outbox rows" "NATS"
        afakt.server.webhooks -> afakt.jetstream "Publishes external events" "NATS"
        afakt.server.secrets -> afakt.secretStore "Stores and reads values" "Secret store port"
        afakt.server -> afakt.inference "Runs local models" "gRPC"

        # Data plane
        afakt.worker.workloadRunner -> afakt.temporal "Polls its task queue" "gRPC"
        afakt.worker -> afakt.server.connections "Enrolls, renews, relays CSRs, sends faults and telemetry" "Worker link: gRPC, mTLS"
        afakt.worker.harnessTelemetry -> afakt.server.connections "Passes harness telemetry on" "Worker link: gRPC, mTLS"
        afakt.worker.workloadRunner -> afakt.supervisor.control "Starts, adopts and controls" "Control socket"
        afakt.worker.pool -> afakt.supervisor.control "Boots and claims machines" "Control socket"
        afakt.supervisor.control -> afakt.server.connections "Carries commands, tunnels, requests, audit records, fault reports and telemetry" "Supervisor connection: HTTP/2, mTLS"
        afakt.supervisor.control -> afakt.supervisor.driverMacos "Uses on macOS" "In process"
        afakt.supervisor.control -> afakt.supervisor.driverLinux "Uses on Linux" "In process"
        afakt.supervisor.control -> afakt.supervisor.driverWindows "Uses on Windows" "In process"
        afakt.supervisor -> afakt.guest "Boots" "One driver for each host system"
        afakt.supervisor.driverMacos -> afakt.guest "Boots" "Virtualization framework"
        afakt.supervisor.driverLinux -> afakt.guest "Boots" "cloud-hypervisor API"
        afakt.supervisor.driverWindows -> afakt.guest "Boots" "Host Compute Service"
        afakt.supervisor.control -> afakt.proxy "Starts, and copies bytes for" "Pipe"
        afakt.guest.guestAgent -> afakt.proxy.guestEndpoint "Dials" "Guest connection: TLS 1.3, HTTP/2 over the VM socket"
        afakt.proxy.guestEndpoint -> afakt.proxy.proxyEndpoints "Hands requests to internal names" "In process"
        afakt.proxy.guestEndpoint -> afakt.supervisor.egressMediator "Passes each name, port and protocol" "Pipe"
        afakt.proxy.reconcileLoop -> afakt.proxy.guestEndpoint "Has containers created, started and stopped" "In process"
        afakt.proxy.proxyEndpoints -> afakt.supervisor.control "Opens streams to the server" "Pipe"
        afakt.guest.s6 -> afakt.guest.guestAgent "Supervises" "Process"
        afakt.guest.s6 -> afakt.guest.containerd "Supervises" "Process"
        afakt.guest.guestAgent -> afakt.guest.containerd "Creates containers and starts processes" "containerd's Go client"
        afakt.guest.containerd -> afakt.guest.launcher "Starts" "Process"
        afakt.guest.launcher -> afakt.guest.harness "Becomes" "execve"
        afakt.guest.harness -> afakt.guest.af "Runs" "Process"
        afakt.guest.harness -> afakt.guest.guestAgent "All network traffic, captured" "Captured TCP, UDP and DNS"
        afakt.guest.af -> afakt.guest.guestAgent "API calls, captured" "Captured TCP"

        # Watching the server
        afakt.watchdog -> afakt.server "Checks, and ends it if it hangs" "HTTP, signal"
        afakt.watchdog -> afakt.worker "Checks, and ends it if it hangs (proposed)" "HTTP, signal"
        afakt.watchdog -> afakt.repairAgent "Attempts to start when the server stays down" "Process"
        afakt.server.faultManager -> afakt.watchdog "Could later request a repair agent (proposed)" "Local"
        afakt.watchdog -> afakt.observer "Sends a regular signal and expects a reply (proposed)" "HTTPS"
        afakt.watchdog -> messaging "Sends alarms and asks for answers" "HTTPS"
        afakt.observer -> messaging "Sends alarms and asks for answers" "HTTPS"
        afakt.repairAgent -> afakt.serverComputer "Reads logs and state, and repairs" "Fixed commands"
        afakt.serverComputer -> afakt.server "Starts again after it ends" "Service manager"
        afakt.repairAgent -> providers "Asks its model" "HTTPS"
    }

    views {
        systemContext afakt "context" "afakt and the people and systems around it." {
            include *
            autoLayout lr
        }

        container afakt "containers" "The processes and stores inside afakt." {
            include *
            exclude afakt.watchdog afakt.repairAgent afakt.observer afakt.serverComputer
            exclude providers forge mcpUpstreams registry telemetry internet messaging
            autoLayout tb
        }

        container afakt "watching" "The programs that watch the server and the operator's alarm delivery path." {
            include operator providers messaging afakt.server afakt.worker afakt.watchdog afakt.repairAgent afakt.observer afakt.serverComputer
            exclude "afakt.server -> providers"
            exclude "afakt.worker -> afakt.server"
            autoLayout tb
        }

        component afakt.server "server" "The components of afakt-server that handle requests and lend secrets." {
            include afakt.supervisor
            include afakt.server.api afakt.server.connections afakt.server.sessionOwner afakt.server.identity
            include afakt.server.llmGateway afakt.server.mcpGateway afakt.server.forgeProxy afakt.server.secrets
            include providers mcpUpstreams forge afakt.secretStore
            autoLayout tb
        }

        component afakt.server "server-work" "The components of afakt-server that start work, watch over it and keep its record." {
            include afakt.server.api afakt.server.workflowsServer afakt.server.faultManager afakt.server.collector
            include afakt.server.committer afakt.server.connections afakt.server.scheduler afakt.server.webhooks
            include afakt.worker forge telemetry afakt.database afakt.temporal afakt.jetstream afakt.watchdog
            exclude "afakt.server.connections -> afakt.server.api"
            exclude "afakt.watchdog -> afakt.worker"
            autoLayout lr
        }

        component afakt.worker "worker" "The components of afakt-worker." {
            include *
            exclude afakt.watchdog
            autoLayout lr
        }

        component afakt.supervisor "supervisor" "The components of a workload supervisor, afakt-workload, with one driver for each host system." {
            include *
            exclude "afakt.cli -> afakt.server"
            exclude "afakt.worker -> afakt.server"
            autoLayout tb
        }

        component afakt.proxy "proxy" "The components of a workload proxy, afakt-workload-proxy." {
            include *
            autoLayout lr
        }

        component afakt.guest "guest" "What runs inside a workload guest." {
            include *
            autoLayout tb
        }

        styles {
            element "External" {
                background #999999
                color #ffffff
            }
            element "Infrastructure" {
                background #6b8fb3
                color #ffffff
            }
            element "Database" {
                shape cylinder
            }
            element "Guest" {
                shape box
            }
        }
    }

    configuration {
        scope softwaresystem
    }
}
