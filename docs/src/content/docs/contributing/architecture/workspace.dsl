workspace "afakt" "The architecture of afakt, a software factory that runs coding agents in microVMs through Temporal workflows." {
    model {
        operator = person "Operator" "Runs afakt, starts agent work and reads the results."

        github = softwareSystem "GitHub" "Hosts the repositories and sends push webhooks." "External"
        telemetrySource = softwareSystem "Telemetry source" "Any process that exports traces over OTLP/HTTP." "External"

        afakt = softwareSystem "afakt" "Runs coding agents in microVMs, one workflow per launch, and records what they did." {
            # The arc42 pages and decision records stay Markdown files read
            # beside this workspace. Structurizr's importers don't skip YAML
            # frontmatter, and the MADR importer stamps records without a
            # date field with the build time, which breaks the freshness test.
            properties {
                "structurizr.inspection.model.softwaresystem.documentation" "ignore"
                "structurizr.inspection.model.softwaresystem.decisions" "ignore"
            }
            server = container "Server" "The afakt server command. Serves the HTTP API, the GitHub webhook and the OTLP trace receiver on loopback, and hosts the embedded Temporal service, message bus, OCI registry and store." "Go"
            worker = container "Worker" "The afakt worker command. Dials a Temporal service and runs activities from the compute task queue." "Go"
            temporal = container "Temporal service" "Stores workflow histories and dispatches tasks. Runs as a development server inside the server process." "Temporal" "Embedded"
            bus = container "Message bus" "Fans out events inside the server process. Binds no port." "NATS" "Embedded"
            registry = container "OCI registry" "Stores container images on loopback. Runs inside the server process." "distribution" "Embedded"
            store = container "Store" "Holds events, agent records and the outbox. In memory today, with the same schema for Postgres." "SQLite, Postgres" "Database"
            guest = container "Guest init" "PID 1 of each Linux microVM. Prepares the workspace, runs containers and commands, and reports ports, over one vsock connection to the host." "Go" "Guest"
        }

        operator -> server "Reads health and version" "HTTP"
        github -> server "Sends push events" "HTTPS webhook"
        telemetrySource -> server "Exports traces" "OTLP/HTTP JSON"
        server -> temporal "Starts workflows and runs the hello and agents task queues" "gRPC"
        worker -> temporal "Polls the compute task queue" "gRPC"
        server -> store "Reads and writes records" "SQL"
        server -> bus "Publishes events" "In-process"
        server -> registry "Starts" "In-process"
        server -> guest "Controls the guest; the host-side VM driver isn't built yet" "vsock, yamux"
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

        styles {
            element "External" {
                background #999999
                color #ffffff
            }
            element "Embedded" {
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
