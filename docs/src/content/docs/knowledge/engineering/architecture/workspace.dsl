workspace "afakt" "The architecture of afakt, a factory that runs AI agents in microVMs through Temporal workflows and keeps the record of their work." {
    !identifiers hierarchical

    model {
        operator = person "Operator" "Runs afakt, signs in model accounts, steers agent work and answers alarms."
        caller = person "Caller" "A person, agent or automation that requests agent launches and reads their results."

        providers = softwareSystem "Model providers" "Anthropic, OpenAI and Google, reached for model traffic and usage reports." "External"
        forge = softwareSystem "Forge" "Hosts repositories, sends push webhooks and receives afakt's signed commits." "External"
        mcpUpstreams = softwareSystem "MCP upstreams" "Remote MCP servers whose tools agents may call." "External"
        registry = softwareSystem "Image registry" "Serves afakt's signed guest images, workload images and releases." "External"
        telemetry = softwareSystem "Telemetry stack" "The operator's OpenTelemetry back end, in hosted mode." "External"
        internet = softwareSystem "Internet" "Package indexes and other sites a workload may reach past the egress floor." "External"

        afakt = softwareSystem "afakt" "Runs AI agents in microVMs." {
            # The arc42 pages and decision records stay Markdown files read
            # beside this workspace. Structurizr's importers don't skip YAML
            # frontmatter, and the MADR importer stamps records without a
            # date field with the build time, which breaks the freshness test.
            properties {
                "structurizr.inspection.model.softwaresystem.documentation" "ignore"
                "structurizr.inspection.model.softwaresystem.decisions" "ignore"
            }

            cli = container "CLI" "The afakt client commands. Call the API over the local socket or through the ingress gateway." "Go"
            webUi = container "Web UI" "The single-page dashboard, served by the server and run in the browser." "React, TypeScript"

            server = container "Server" "afakt server, the control plane. Serves the API, ends the worker and supervisor links, and runs the gateways and the session owners." "Go" {
                api = component "API server" "Serves REST and JSON under /api/v1, attach and exec streams, and the event watch. Admits each operation with Cedar and writes its audit entry." "Go, chi"
                sessionOwner = component "Session owner" "The ACP client of each agent session it owns. Appends the transcript and fences writer actions." "Go"
                llmGateway = component "LLM gateway" "Binds each model request to its running launch, records it, supplies the real credential and forwards it to the provider." "Go"
                mcpGateway = component "MCP gateway" "One MCP endpoint per launch. Freezes the tool table, decides and records each call, holds calls for approval and injects upstream credentials." "Go"
                linkEnds = component "Link ends" "Accept the worker links and supervisor links, verify SVIDs and bind each stream to its launch." "Go"
                identity = component "Certificate authority" "Issues SPIFFE X.509 SVIDs to servers, workers and workload supervisors." "Go, go-spiffe"
                committer = component "Committer" "Proposed. Re-applies a launch's patch on a trusted mirror and makes the signed commit." "Go"
                workflowsServer = component "Server workflows" "The agent dispatcher, the session workflows, the outbox relay, alarm response and the scheduled sweeps." "Go, Temporal SDK"
            }

            worker = container "Worker" "afakt worker, on each machine that runs workloads. Runs agent launcher activities, prepares workspaces and starts and adopts workload supervisors." "Go" {
                launcherActivities = component "Launcher activities" "Prepare the workspace, provision the workload, run the harness, collect the result and clean up." "Go, Temporal SDK"
                cache = component "Artifact cache" "The local store of verified OCI artifacts: guest images, workspace images and parked disks." "Go"
                pool = component "Warm pool" "Keeps booted single-use guests ready to claim." "Go"
            }

            supervisor = container "Workload supervisor" "afakt-workload, one process per workload. Holds the VM, the keys and the supervisor link, and makes every connection. Never parses guest bytes. Outlives worker restarts." "Go" {
                vm = component "VM provider" "Boots, pauses, snapshots and destroys the workload guest with vz, cloud-hypervisor or HCS. On Windows it asks a privileged VM service to run HCS." "Go"
                egress = component "Egress floor and mediator" "Resolves each name, applies the fixed floor and Cedar policy, and dials the address it checked." "Go, Cedar"
                forgeBroker = component "Forge broker" "Serves read-only fetches of one repository with a short-lived token the guest never sees." "Go"
            }

            proxy = container "Workload proxy" "afakt-workload-proxy, the confined child of each workload supervisor. Reads everything the guest sends and can't open a file, a socket or a program. On macOS a custom sandbox profile confines it." "Go" {
                hop = component "Hop server" "Ends the guest's TLS 1.3 session, checks its client certificate and serves HTTP/2: egress, control and tunnels." "Go"
                doors = component "Doors" "Handle llm.afakt.internal and mcp.afakt.internal and pass each request to the supervisor." "Go"
            }

            guest = container "Workload guest" "The workload's Linux microVM, with no network device. s6 is PID 1 and supervises containerd and afakt-guest-agent." "Linux" "Guest" {
                s6 = component "s6" "PID 1. Orders and supervises containerd and afakt-guest-agent, loads the eBPF hooks, reaps and shuts down." "s6"
                guestAgent = component "afakt-guest-agent" "Dials the hop, mounts the workspace, captures the guest's traffic and drives containerd." "Go"
                containerInit = component "afakt-container-init" "PID 1 of each workload container. Spawns each harness and exec under Landlock, writes task logs and sweeps a launch's processes." "Go"
                harness = component "Agent harness" "Claude Code, Codex or Antigravity, run headless or through its ACP adapter." "Untrusted"
            }

            temporal = container "Temporal" "Holds workflow histories and dispatches tasks. Embedded in embedded mode, a cluster in hosted mode." "Temporal" "Infrastructure"
            jetstream = container "NATS JetStream" "The event stream fed by the outbox, one capped transcript stream per session, the link registry and launch content." "NATS" "Infrastructure"
            database = container "Database" "Launches, sessions, workloads, workspaces, secrets metadata, alarms, idempotency keys and the outbox. SQLite in embedded mode, PostgreSQL in hosted mode." "SQLite, PostgreSQL" "Database"
            secretStore = container "Secret store" "Holds secret values in the OS keychain, behind the secret store port." "OS keychain" "Database"
        }

        # People and outside systems
        operator -> afakt.cli "Signs in accounts, steers launches and answers alarms" "Terminal"
        operator -> afakt.webUi "Watches work, attaches to sessions and answers approvals" "Browser"
        caller -> afakt.server.api "Requests launches and reads results" "HTTPS, JSON"
        afakt.cli -> afakt.server.api "Calls" "HTTPS or Unix socket"
        afakt.webUi -> afakt.server.api "Calls and attaches" "HTTPS, SSE, WebSocket"
        forge -> afakt.server.api "Sends push webhooks" "HTTPS"
        afakt.server.committer -> forge "Pushes the signed commit" "HTTPS"
        afakt.server.llmGateway -> providers "Forwards model requests" "HTTPS"
        afakt.server.mcpGateway -> mcpUpstreams "Calls tools" "MCP over HTTPS"
        afakt.worker.cache -> registry "Pulls signed images" "OCI"
        afakt.server -> telemetry "Exports telemetry in hosted mode" "OTLP"
        afakt.supervisor.egress -> internet "Dials allowed destinations" "TCP, UDP"
        afakt.supervisor.forgeBroker -> forge "Fetches one repository read-only" "HTTPS"

        # Inside the server
        afakt.server.api -> afakt.server.workflowsServer "Starts workflows" "In process"
        afakt.server.api -> afakt.server.sessionOwner "Relays attach and messages" "In process"
        afakt.server.linkEnds -> afakt.server.llmGateway "Hands model requests" "In process"
        afakt.server.linkEnds -> afakt.server.mcpGateway "Hands tool calls" "In process"
        afakt.server.linkEnds -> afakt.server.sessionOwner "Carries ACP bytes" "In process"
        afakt.server.linkEnds -> afakt.server.identity "Renews SVIDs" "In process"
        afakt.server.api -> afakt.database "Reads and writes records and the outbox" "SQL"
        afakt.server.sessionOwner -> afakt.jetstream "Appends transcripts" "NATS"
        afakt.server.workflowsServer -> afakt.temporal "Runs workflows" "gRPC"
        afakt.server.workflowsServer -> afakt.jetstream "Publishes outbox rows" "NATS"
        afakt.server.llmGateway -> afakt.secretStore "Reads provider secrets" "Secret store port"
        afakt.server.mcpGateway -> afakt.secretStore "Reads upstream secrets" "Secret store port"

        # Data plane
        afakt.worker.launcherActivities -> afakt.temporal "Polls its task queue" "gRPC"
        afakt.worker -> afakt.server.linkEnds "Enrolls, renews and relays CSRs" "Worker link: gRPC, mTLS"
        afakt.worker.launcherActivities -> afakt.supervisor "Starts, adopts and controls" "Unix socket"
        afakt.worker.pool -> afakt.supervisor "Claims warm guests" "Unix socket"
        afakt.supervisor -> afakt.server.linkEnds "Control, tunnels and gateway requests" "Supervisor link: HTTP/2, mTLS"
        afakt.supervisor.vm -> afakt.guest "Boots and attaches disks" "VM provider API"
        afakt.supervisor -> afakt.proxy "Starts, confines and copies bytes for" "Local pipe"
        afakt.guest.guestAgent -> afakt.proxy.hop "Dials" "Hop: TLS 1.3, HTTP/2 over the VM socket"
        afakt.proxy.hop -> afakt.proxy.doors "Dispatches reserved names" "In process"
        afakt.proxy.hop -> afakt.supervisor.egress "Passes each name, port and protocol" "Local pipe"
        afakt.proxy.doors -> afakt.supervisor "Sends model and tool requests on" "Local pipe"
        afakt.supervisor.egress -> afakt.supervisor.forgeBroker "Routes repository fetches (open)" "In process"
        afakt.guest.s6 -> afakt.guest.guestAgent "Supervises" "Process"
        afakt.guest.guestAgent -> afakt.guest.containerInit "Starts processes" "Unix socket"
        afakt.guest.containerInit -> afakt.guest.harness "Spawns" "Process"
        afakt.guest.harness -> afakt.guest.guestAgent "All network traffic, captured" "Captured TCP, UDP and DNS"
    }

    views {
        systemContext afakt "context" "afakt and the people and systems around it." {
            include *
            autoLayout lr
        }

        container afakt "containers" "The processes and stores inside afakt." {
            include *
            autoLayout lr
        }

        component afakt.server "server" "The components of afakt server." {
            include *
            autoLayout lr
        }

        component afakt.worker "worker" "The components of afakt worker." {
            include *
            autoLayout lr
        }

        component afakt.supervisor "supervisor" "The components of a workload supervisor, afakt-workload." {
            include *
            autoLayout lr
        }

        component afakt.proxy "proxy" "The components of a workload proxy, afakt-workload-proxy." {
            include *
            autoLayout lr
        }

        component afakt.guest "guest" "What runs inside a workload guest." {
            include *
            autoLayout lr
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
