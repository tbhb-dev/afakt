---
type: RFC Page
title: Programs and their wiring
description: What a module offers each program, what a program's main package does, and how a module declares what it needs, hooks, and can be set to.
x-afakt-id: 01mb2qpp5kf7saaaax3y79bb83
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T05:47:00Z"
x-afakt-relations:
  part-of: [index.md]
sidebar: {label: Programs and wiring, order: 3}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Programs and their wiring

## Programs

| Program | Module packages that it uses |
| --- | --- |
| `af` | `af` of each module with everyday commands (`agents`, `workloads`, `models`, `knowledge`, `forge`) |
| `afakt` | `afakt` of each module with administration commands (`workloads`, `secrets`, `models`, `audit`, `projects`) |
| `afakt-server` | `afaktserver` of each module |
| `afakt-worker` | `afaktworker` of each module |
| `afakt-workload` | `workloads/afaktworkload` |
| `afakt-workload-proxy` | `afaktworkloadproxy` of `workloads` and `models` |
| `afakt-watchdog` | `watchdog/afaktwatchdog` |
| `afakt-guest`, `afakt-guest-init`, `afakt-entrypoint` | `afaktguest`, `afaktguestinit`, and `afaktentrypoint` in `workloads` |
| `afaktup`, `afakt-release` | `afaktup` and `afaktrelease` in `afaktdistrib` |
| `afakt-dev` | `afaktdev/afaktdev` |

`afakt-entrypoint` replaces today's `afakt-launch`. `release-list` and `release-root` become one program, `afakt-release`, with four commands: `list publish`, `list renew`, `root create`, and `root renew`. And `apigen`, `lint-packages`, and `vulnscan` become `afakt-dev`, as `gen-api`, `lint-packages`, and `scan-vulns`. The other programs keep their names. When two modules have a package of the same name, `cmd/` imports each under the module's name and the program's, such as `workloadsserver`.

## The files of a `cmd/` package

A `cmd/` package puts one program together from its modules. It doesn't make decisions about the product. Each one splits that work between files with the same names:

| File | What's in it |
| --- | --- |
| `main.go` | The doc comment, the version, and `main`, which calls `run` and exits with its status |
| `run.go` | `run`, which has the order of work: read the configuration, connect, build, start, wait, and stop. In a command line program, it also has the root command and its global flags |
| `config.go` | The program's `config` type, its flags, and the function that reads them |
| `connections.go` | What the modules share, such as the database and NATS, and the function that closes it |
| `modules.go` | The call to `New` for each module, and then the `Register` calls |
| `main_test.go` | A start of the program, with `--version`, a wrong flag, and for a service, a health request |

```go
// cmd/afakt-server/main.go
var version = "dev"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, cli.Current(version)) // arguments, streams, and environment

	stop()
	os.Exit(code)
}

// cmd/afakt-server/run.go
func run(ctx context.Context, p cli.Process) int

// cmd/afakt-server/config.go
type config struct {
	Server    serverConfig     `toml:"server"` // the program's own keys
	Workloads workloads.Config `toml:"workloads"`
	Secrets   secrets.Config   `toml:"secrets"`
}

func load(p cli.Process) (config, error)

// cmd/afakt-server/connections.go
type connections struct {
	DB       *database.DB
	Temporal client.Client
	Bus      events.Bus
}

func connect(ctx context.Context, cfg config) (connections, func() error, error)

// cmd/afakt-server/modules.go
func build(cfg config, c connections) (*program, error)
```

- **A program without one of these jobs doesn't have the file.** For example, `afakt-dev` has no `connections.go`.
- **A `cmd/` package has no other Go files,** apart from a `doc.go`, though it can have scripts and Bazel files. Go code that doesn't fit these goes in a module or in `internal/platform/`.
- **One `cmd/` package can't import another.** Wiring that two program packages of a module share goes in its `internal/wiring`.
- **The guest's programs are the exception.** `afakt-guest`, `afakt-guest-init`, and `afakt-entrypoint` run on Linux only and don't read configuration. They watch signals in their own way. Each has `main_linux.go`, and a `doc.go` so that the folder builds on other systems.

## A program's package

```go
// internal/modules/workloads/afaktserver
type Deps struct {
	Config   workloads.Config
	DB       *database.Handle // bound to this module
	Temporal client.Client
	Settings settings.Reader
}

func New(d Deps) (*Module, error)

func (m *Module) RegisterEvents(bus events.Subscriber, from Sources) error
func (m *Module) RegisterTemporal(w worker.Registry)
func (m *Module) RegisterHealth(h health.Registry)
func (m *Module) Run(ctx context.Context) error

func Migrations() fs.FS
```

A method that starts with `Register` hooks running code into the program. Each package has only the methods that its program can use:

| Method | Hooks |
| --- | --- |
| `RegisterMCP` | Tools for the Model Context Protocol (MCP) |
| `RegisterCLI` | The program's [commands](modules.md#commands) |
| `RegisterEvents` | Subscriptions, in `afakt-server`, which alone connects to NATS |
| `RegisterTemporal` | Workflows and activities, which only `afakt-server` runs |
| `RegisterHealth` | Checks of readiness and, apart from them, of liveness |
| `RegisterAuditLogger` | The module's [audited actions](#audit), in exchange for the logger that writes them |

A module's activities are in its `internal/activities`. Interfaces declare what an activity needs, and the program's package passes in the adapters. Activities that more than one module runs are in `internal/platform/activities`. `cmd/` registers those once, because Temporal refuses a name that's already registered.

`cmd/` calls them by name. A list of optional interfaces would be shorter to write. It has one large fault. A module whose method name has a mistake drops out of the list, and the compiler says nothing.

```go
// cmd/afakt-server/modules.go
secrets, err := secretsserver.New(secretsserver.Deps{DB: c.DB.For("secrets")})
// ...
models, err := modelsserver.New(modelsserver.Deps{
	DB: c.DB.For("models"), Secrets: secrets.ForGateway(),
})
workloads, err := workloadsserver.New(workloadsserver.Deps{
	DB: c.DB.For("workloads"), Temporal: c.Temporal, Settings: values,
})
// ...
err = workloads.RegisterAuditLogger(auditLog.Registry())
api, err := workloadsapi.New(workloadsapi.Deps{Workloads: workloads.Facade()})
// ...
api.RegisterHTTP(mux)
workloads.RegisterTemporal(temporalWorker)

// after every New
err = forge.RegisterEvents(bus, forgeserver.Sources{GitHub: github.Reader()})
err = github.RegisterEvents(bus, githubserver.Sources{Forge: forge.Reader()})
```

**`secrets` has no general way to read a value.** It offers one grant for each part of the server that may use one, such as `ForGateway` for model requests. A grant gives the value together with its version, so that `models` can tell when a cached one is old.

`Sources` has what the module's subscribers read from other modules, and it isn't part of `Deps`. `forge` and `github` hear each other. With one struct for both, `cmd/` couldn't build either of the two first.

## Audit

Most modules write to the [audit log](../../engineering/architecture/audit/index.md), which is the job of the `audit` module. Its root has what the others depend on:

```go
// internal/modules/audit
type Logger interface {
	Log(ctx context.Context, r Record) error
}

type Registry struct { /* the writer that the program chose */ }

func (r *Registry) Logger(actions ...Action) (Logger, error)
```

```go
// internal/modules/workloads/afaktserver
func (m *Module) RegisterAuditLogger(reg *audit.Registry) error
```

- **A module registers its actions and gets a logger for them.** The registry refuses an action that two modules claim.
- **`Log` writes in the transaction that the context carries.** An action that only changes the database [needs one commit for both](../../engineering/architecture/audit/writing.md#one-rule-for-each-branch). For such an action, `Log` returns an error when the context has no transaction, so a wrong context can't split the two writes. No other call lets a module's transaction write another module's tables.
- **Without a logger, the module doesn't start.** `Run` returns an error, so a missing call in `cmd/` shows at once and not at the first audited action.
- **`audit` is at the bottom of the graph.** It doesn't call other modules.

## Start and stop

Work in the background is one `Run(ctx)` that returns when the context ends. `Start` prepares what `Run` needs, and `Stop` is only for what a context can't end. `cmd/` starts after every module has registered, and stops in the reverse order. Order matters. The server keeps serving while its workers drain, so one signal can't cancel every `Run` together, and each gets a context of its own that `cmd/` cancels when its turn comes. If one returns earlier, with or without an error, the program stops.

## Listeners

A program has these shared servers:

| Shared server | Hook for its routes | Programs that open it |
| --- | --- | --- |
| The API, over HTTP | `RegisterHTTP`, on each [group's handler](api.md#handlers) | `afakt-server` |
| The link that workers and supervisors dial | `RegisterHTTP`, on the handlers of [`worker` and `workload`](api.md#workers-and-workloads) | `afakt-server` |
| [Administration](#the-administration-server), health | None | `afakt-server` and `afakt-worker` |
| [Administration](#the-administration-server), on a Unix socket | `RegisterHTTP`, on the handler of the administration API | `afakt-server` and `afakt-worker` |

Their code is in `internal/platform/httpserver`. Modules and handlers only add routes to them. Each server has a `Start` and a `Run` like a module's, and `cmd/` uses them the same way.

- **Paths follow resources,** so a resource can move to another module and keep its path. `http.ServeMux` panics when two patterns conflict, and a test that builds the program finds that.
- **Each route has a caller check and a limit on its body.** See [who can call](#who-can-call).
- **Middleware for every request wraps a server once,** in `internal/platform/httpserver`, as with recovery from a panic and traces. A module adds only what its routes need, such as the check of a webhook's signature.

A module has a listener of its own when it needs another protocol or address, such as the port of the web app in `web`, the receiver of webhooks in `github`, or DNS in the guest. It's in the package of the program that needs it. `workloads/afaktguest` opens DNS and the capture proxy, and `workloads/afaktworkload` opens its control socket. Neither listener is in `afakt-server`, though `workloads` has an `afaktserver` package too.

- **The protocol's code takes a `net.Listener`,** or a function that opens one, and never calls `net.Listen`. Its tests pass a listener on a free port.
- **The module's program package opens it** at start, and never in `New` or a `Register` method. A test can then build the module without taking a port.
- **It opens in `Start` and serves in `Run`.** A port that's in use then fails the program before it reports that it's ready. If serving ends before the context does, `Run` returns, and the program stops.
- **An address that can change is a key** in the module's `Config`, and an empty one leaves the listener off. The `config` of a `cmd/` package has each of these types, so a program's addresses are in one place.
- **Stopping has a deadline.** When the context of `Run` ends, the listener takes no new connections, waits for the open ones, and then closes what's left.

### Who can call

**Each API route refuses a caller that it doesn't know.** `internal/platform/httpserver` checks the caller and limits the body before the generated code decodes it. Only two routes are open to anybody: `GET /api/v1/system/health` and `GET /api/v1/system/version`. A test compares the server's list with these. Until people sign in, all other routes answer only the server's own user on the Unix socket.

### The administration server

The server and the worker each have one, in two parts. The first part has `/healthz` and `/readyz`, on an address of its own. What `/readyz` returns depends on the checks from `RegisterHealth`.

By default it listens only on the computer's own address, so probes from outside, as on Kubernetes, need another address in the configuration. These routes only read, and have no sign-in.

The second part is a Unix socket that only the program's own account can open. It has `pprof`, and in the server also the [administration API](api.md), which can change data. Neither has a TCP address, because any page in a browser can send requests to one on the same computer.

Clients ask `/healthz` on the listener of the server's API today. They move to `GET /api/v1/system/health`.

## Configuration and settings

A program takes two kinds of value, and one question tells them apart: does a change need a restart?

| | Configuration | Setting |
| --- | --- | --- |
| A change takes effect | At the next start | While the program runs |
| Comes from | Defaults, files, environment variables, and flags | The database, through OpenFeature |
| Changed by | Whoever runs the program | A person, through the API |
| In a module | `config.go` | [`settings/`](#runtime-settings) |
| In `internal/platform/` | `internal/platform/config` | `internal/platform/settings` |

- **“Setting” means only the second kind.** A value of configuration is a key.
- **“Flag” means only a command-line flag.** An on/off switch that changes at runtime is a Boolean setting.
- **A value is never both kinds,** so a file and the database can't disagree.
- **Both kinds of name start with the module's,** such as the key `workloads.reserved_memory` and the setting `workloads.run.default_timeout`. A key of a program, such as `server.port`, stays.

A module's `Config` type has what the module reads at start, and it's in the module's root:

```go
// internal/modules/workloads/config.go
type Config struct {
	ReservedMemory string `toml:"reserved_memory"`
	ReservedCPUs   int    `toml:"reserved_cpus"`
}

func DefaultConfig() Config
func (c Config) Validate() error
```

- **A program's package takes it in `Deps`,** and its `AddFlags` declares that program's flags for it.
- **`cmd/` fills it before it calls `New`,** through `internal/platform/config`, from the places that the [configuration rules](../../../../../rules/engineering/configuration.yaml) name.

## Declarations

What a module declares, rather than does, is an exported value in a public package of its own. Other programs, tests, and the docs build can then read it without building the module:

- Faults and alarms
- Actions for authorization
- Runtime settings

Each module defines its faults and alarms in Go, with their text, in its `faults` and `alarms` packages. Those packages have the declarations, so they define what can go wrong and the rules for alarms, not the occurrences. A module declares a `faults.FailureMode` with `faults.NewFailureMode` and an `alarms.Rule` with `alarms.NewRule`. One occurrence is a `faults.Fault` from `faults.New` or an `alarms.Alarm` from `alarms.New`. Each fault and alarm names the system it comes from. A fault that more than one module can have, such as a full disk, goes in `internal/modules/faults`.

A tool writes the definitions out as data, and the docs site builds their pages from that data. Alarm procedures stay as pages.

### Runtime settings

A setting is a typed value with a handle, and code reads it through that handle:

```go
// internal/modules/workloads/settings/settings.go
var DefaultRunTimeout = settings.Duration("workloads.run.default_timeout", 30*time.Minute)

func All() []settings.Definition {
	return []settings.Definition{DefaultRunTimeout.Definition()}
}
```

```go
// inside the module, where workloadsettings is internal/modules/workloads/settings
timeout := workloadsettings.DefaultRunTimeout.Get(ctx, s.settings)
```

- **A wrong key or type doesn't compile,** and the default is what a reader gets when there's no other value.
- **The server has every definition,** so it can check a whole new set of values before it commits them.
- **A definition says whether it's a control,** which decides who can approve a change to it.
- **Workflow code never reads a setting.** The server or an activity reads it and passes the value in, so that a replay sees the same.
- **`internal/platform/settings` has only the definitions and the `Reader` interface.** The package that evaluates them with OpenFeature is apart, so that a module's `settings` links nothing more.
