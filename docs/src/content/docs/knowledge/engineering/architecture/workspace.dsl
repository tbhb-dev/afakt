workspace "afakt" "The architecture of afakt, a factory that runs workloads in microVMs and keeps the record of their work." {
    !identifiers hierarchical

    model {
        operator = person "Operator" "Runs afakt, adds secrets for models, steers agent work and answers alarms."
        caller = person "Caller" "A person, agent or automation that creates tasks and conversations, sends messages to conversations and reads results."

        providers = softwareSystem "Model providers" "Anthropic, OpenAI and Google, reached for model traffic, sign-ins and usage reports." "External"
        forge = softwareSystem "Forge" "Hosts repositories, sends webhooks and receives the signed commits of agents." "External"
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

            cli = container "CLI" "afakt, the command for people. Calls the server API for every workload." "Go"
            webUi = container "Web UI" "The single-page dashboard, served by the server and run in the browser." "React, TypeScript"

            server = container "Server" "afakt-server, the control plane. Serves the API, and runs the gateways, the session owners, the secrets service and the fault manager." "Go" {
                api = component "API server" "Serves REST and JSON under /api/v1, attach and exec streams, and the event watch. Admits each operation with Cedar. The application code behind it writes the audit records that the operation states (proposed)." "Go, chi"
                webhooks = component "Webhook receiver" "Takes GitHub's webhooks on a port of its own, checks the signature and publishes an external event." "Go"
                sessionOwner = component "Session owner" "The ACP client of each agent session it owns. Appends the transcript and fences writer actions." "Go"
                llmGateway = component "LLM gateway" "Binds each model request to the instance that sends it, and looks up its launch if there is one. Records it, adds the secret of the LLM profile of the launch, or of the workload's spec without an agent, and forwards it. Keeps the spend ledger." "Go"
                mcpGateway = component "MCP gateway" "One MCP endpoint per launch, also for afakt's own tools. Freezes the tool table, handles approvals, and decides and records each call." "Go"
                connections = component "Connection endpoint" "Accepts the worker-server, supervisor-server and proxy-server connections. Checks who a workload is and that its instance is current, and looks up the launch in the server's records. Takes and acknowledges audit records (proposed)." "Go"
                identity = component "Certificate authority" "Signs SPIFFE certificates for the server, workers and workloads, and short tokens for one service each." "Go"
                secrets = component "Secrets service" "Creates, refreshes and lends secrets. Gives out a value for a workload's entry only after checking the right and recording the grant, and signs commits. Each type has a provider in the server's code." "Go"
                faultManager = component "Fault manager" "Collects fault reports, finds a common cause, starts recovery, gives permits for new work and keeps safe mode." "Go"
                collector = component "Telemetry collector" "Proposed. Receives telemetry from commands, the web UI, workers, supervisors and the server. Stores or exports it. Agents, the web UI and detectors read it through the server." "Go, OpenTelemetry"
                workflowsServer = component "Server workflows" "The agent dispatcher, the Workload workflow, the session workflows, the outbox relay, alarm response and the scheduled sweeps." "Go, Temporal SDK"
                scheduler = component "Scheduler" "Proposed. Chooses the worker for each workload that waits, and reserves its room there." "Go"
            }

            worker = container "Worker" "afakt-worker runs workloads, including beside a server. Takes reservations and stops from the server and starts and adopts supervisors." "Go" {
                execution = component "Workload execution" "Proposed. Reports to the server, prepares and claims reservations, and reports outcomes. Keeps a receipt on disk before starting a supervisor." "Go"
                cache = component "Artifact cache" "The local store of verified OCI artifacts: VM images, container images and stored disks." "Go"
                pool = component "Warm pool" "Proposed. Keeps booted machines without a workload ready to claim. macOS has no warm pool in this design." "Go"
                harnessTelemetry = component "Telemetry endpoint" "Proposed. Accepts and limits harness telemetry and supplies the workload identity." "Go, OpenTelemetry"
            }

            supervisor = container "Workload supervisor" "afakt-workload, one process per workload. Holds the VM and the keys, and passes the guest's connection to the proxy. Gets the workload's values from the server and keeps no copy. Reads nothing from the guest once the proxy has its sandbox. Outlives worker restarts." "Go" {
                control = component "Workload control" "Serves the control socket. Starts and ends the VM and the proxy, and passes the proxy its sockets, keys and values. Numbers, stores and sends audit records, and keeps the lease, the quarantine flag and the logs." "Go"
                driverMacos = component "macOS driver" "Runs the VM with Apple's Virtualization framework (vz)." "Go, cgo" "Driver"
                driverLinux = component "Linux driver" "Runs the VM in a confined cloud-hypervisor process, without root." "Go" "Driver"
                driverWindows = component "Windows driver" "Runs the VM with the Host Compute Service (hcs), through a privileged VM service." "Go" "Driver"
            }

            proxy = container "Workload proxy" "afakt-workload-proxy, the child of each workload supervisor. Reads everything the guest sends, checks it, connects to sites and adds credentials. Its sandbox, which comes after the first version, refuses files and programs." "Go" {
                guestEndpoint = component "Guest endpoint" "Ends the guest-proxy connection, which the guest dials. In TLS 1.3, the guest checks the proxy's certificate. Then the guest serves HTTP/2, and the proxy is the client, for network, control and tunnels. From a later step, the guest shows no certificate of its own." "Go"
                reconcileLoop = component "Reconcile loop" "Compares the spec with the containers. Decides start order, restarts, probes and completion." "Go"
                proxyEndpoints = component "Proxy endpoints" "End TLS for llm, mcp and api under afakt.internal. The model endpoint serves llm. Both api and mcp require API authentication. mcp also needs the MCP gateway." "Go"
                egressMediator = component "Egress mediator" "Resolves each name, checks its addresses against the built-in deny list and then applies the network rules. Connects only to an address that it checked." "Go, Cedar"
                entries = component "Credential entries" "Matches each request at a destination with a credential against the workload's entries, and adds the value. It holds values only in memory." "Go"
            }

            guest = container "Workload guest" "An untrusted Linux microVM with one or more containers and no network device. A finished one-off workload has no running instance. Its disks remain until deletion or expiry." "Linux" "Guest" {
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
            jetstream = container "NATS JetStream" "The event stream fed by the outbox, two capped transcript streams that all sessions share, the connection registry and launch content." "NATS" "Infrastructure"
            database = container "Database" "Agents, launches, sessions, workloads, secrets metadata, faults, alarms, idempotency keys, the audit log and the outbox. SQLite or PostgreSQL." "SQLite, PostgreSQL" "Database"
            secretStore = container "Secret store" "Holds secret values in the system keychain, or encrypted in the database with a key file." "Keychain, encrypted database" "Database"
        }

        # People and outside systems
        operator -> afakt.cli "Adds secrets, steers agents and answers alarms" "Terminal"
        operator -> afakt.webUi "Watches work, attaches to sessions and answers approvals" "Browser"
        caller -> afakt.server.api "Creates tasks and conversations, sends messages to conversations and reads results" "HTTPS, JSON"
        afakt.cli -> afakt.server.api "Calls the API. Command telemetry is proposed." "HTTPS or Unix socket"
        afakt.webUi -> afakt.server.api "Calls and attaches" "HTTPS, SSE, WebSocket"
        forge -> afakt.server.webhooks "Sends webhooks" "HTTPS"
        afakt.server.secrets -> forge "Requests and revokes tokens of a GitHub App" "HTTPS"
        afakt.server.llmGateway -> providers "Forwards model requests" "HTTPS"
        afakt.server.secrets -> providers "Signs in, checks and refreshes with the vendors' own tools" "HTTPS"
        afakt.server.mcpGateway -> mcpUpstreams "Calls tools" "MCP over HTTPS"
        afakt.worker.cache -> registry "Pulls signed images" "OCI"
        afakt.server.collector -> telemetry "Exports telemetry in hosted mode" "OTLP"
        afakt.proxy.egressMediator -> internet "Connects to allowed destinations" "TCP, UDP"
        afakt.proxy.entries -> forge "Fetches repositories, calls the API and pushes one checked commit" "HTTPS"
        afakt.proxy.entries -> internet "Sends matching requests with their credential" "HTTPS"
        afakt.supervisor.control -> afakt.worker.harnessTelemetry "Passes harness telemetry" "OTLP"
        afakt.server -> messaging "Sends alarms and asks for answers" "HTTPS"
        messaging -> operator "Sends a text message, then calls if it's urgent" "Phone"

        # Inside the server
        afakt.server.api -> afakt.server.workflowsServer "Starts workflows" "In process"
        afakt.server.api -> afakt.server.sessionOwner "Relays attach and messages" "In process"
        afakt.server.api -> afakt.server.secrets "Manages secrets" "In process"
        afakt.server.connections -> afakt.server.llmGateway "Hands model requests" "In process"
        afakt.server.connections -> afakt.server.mcpGateway "Hands tool calls" "In process"
        afakt.server.connections -> afakt.server.secrets "Gets the values of an instance's entries, and signatures" "In process"
        afakt.server.connections -> afakt.server.api "Forwards API requests from af" "In process"
        afakt.server.connections -> afakt.server.sessionOwner "Carries ACP bytes" "In process"
        afakt.server.connections -> afakt.server.identity "Renews certificates and tokens" "In process"
        afakt.server.connections -> afakt.database "Looks up the current instance, its entries and its bound launch" "SQL"
        afakt.server.connections -> afakt.server.faultManager "Hands fault reports" "In process"
        afakt.server.connections -> afakt.server.collector "Hands telemetry" "In process"
        afakt.server.llmGateway -> afakt.server.secrets "Borrows the profile's secret" "In process"
        afakt.server.mcpGateway -> afakt.server.secrets "Borrows upstream secrets" "In process"
        afakt.server.workflowsServer -> afakt.server.faultManager "Asks before new work" "In process"
        afakt.server.faultManager -> afakt.server.workflowsServer "Raises alarms" "In process"
        afakt.server.workflowsServer -> afakt.database "Follows workload and launch records" "SQL"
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
        afakt.worker -> afakt.server.connections "Enrolls, reports workloads, receives reservations and stops, claims and reports ends" "Worker-server connection: HTTP, mTLS"
        afakt.worker.harnessTelemetry -> afakt.server.connections "Passes harness telemetry on" "Worker-server connection: HTTP, mTLS"
        afakt.worker.execution -> afakt.supervisor.control "Starts, adopts and controls" "Control socket"
        afakt.worker.pool -> afakt.supervisor.control "Boots and claims machines" "Control socket"
        afakt.supervisor.control -> afakt.server.connections "Requests values and network rules, and sends audit records, faults and telemetry" "Supervisor-server connection: HTTP/2, TLS"
        afakt.proxy.proxyEndpoints -> afakt.server.connections "Sends model requests, signatures and name lookups, and carries tunnels" "Proxy-server connection: HTTP/2, TLS"
        afakt.supervisor.control -> afakt.supervisor.driverMacos "Uses on macOS" "In process"
        afakt.supervisor.control -> afakt.supervisor.driverLinux "Uses on Linux" "In process"
        afakt.supervisor.control -> afakt.supervisor.driverWindows "Uses on Windows" "In process"
        afakt.supervisor -> afakt.guest "Boots" "One driver for each host system"
        afakt.supervisor.driverMacos -> afakt.guest "Boots" "Virtualization framework"
        afakt.supervisor.driverLinux -> afakt.guest "Boots" "cloud-hypervisor API"
        afakt.supervisor.driverWindows -> afakt.guest "Boots" "Host Compute Service"
        afakt.supervisor.control -> afakt.proxy "Starts, and passes sockets, keys and values" "Pipe"
        afakt.guest.guestAgent -> afakt.proxy.guestEndpoint "Dials" "Guest-proxy connection: TLS 1.3, HTTP/2 over the VM socket"
        afakt.proxy.guestEndpoint -> afakt.proxy.proxyEndpoints "Hands requests to internal names" "In process"
        afakt.proxy.guestEndpoint -> afakt.proxy.egressMediator "Passes each name, port and protocol" "In process"
        afakt.proxy.egressMediator -> afakt.proxy.entries "Hands over connections to destinations with an entry" "In process"
        afakt.proxy.reconcileLoop -> afakt.proxy.guestEndpoint "Has containers created, started and stopped" "In process"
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
            include afakt.supervisor afakt.proxy
            include afakt.server.api afakt.server.connections afakt.server.sessionOwner afakt.server.identity
            include afakt.server.llmGateway afakt.server.mcpGateway afakt.server.secrets
            include providers mcpUpstreams forge afakt.secretStore
            autoLayout tb
        }

        component afakt.server "server-work" "The components of afakt-server that start work, watch over it and keep its record." {
            include afakt.server.api afakt.server.workflowsServer afakt.server.faultManager afakt.server.collector
            include afakt.server.connections afakt.server.scheduler afakt.server.webhooks
            include afakt.worker forge telemetry afakt.database afakt.temporal afakt.jetstream afakt.watchdog
            exclude "afakt.server.connections -> afakt.server.api"
            exclude "afakt.watchdog -> afakt.worker"
            autoLayout lr
        }

        component afakt.worker "worker" "The components of afakt-worker." {
            include * afakt.proxy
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
