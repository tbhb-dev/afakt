---
type: RFC
title: A module for each area
description: Proposes that each area of afakt is one folder with its layers, API files, database code, and the packages that programs import.
x-afakt-id: 01mb2qphyrekntsqcv2gnva90q
x-afakt-label: RFC-0018
x-afakt-rfc-status: approved
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T05:47:00Z"
tags: [go, layout]
sidebar: {label: Overview, order: 0}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# A module for each area

## Summary

The top folders of afakt's Go code are layers: `internal/domain`, `internal/app`, `internal/adapter`, and so on, each with a folder for some of the areas. This RFC turns that around. Each area gets one folder, its **module**, with its own layers, database code, and the packages that programs import. The API's files, handlers, and clients have trees of their own, by group. Modules react to each other through events, and call each other where events can't do the job. `cmd/` reads configuration and connects the modules.

The new tree grows beside the present one, in temporary programs, and one change switches over. afakt hasn't built any of this.

A module here is the folder of one area. It isn't a Go module, and the repository keeps the Go modules that it has.

This page has the folders and the import rules. See also [the structure of a module](modules.md), [rules](rules.md), [the programs and their wiring](wiring.md), [the API](api.md), [the web app](web.md), [the tests](testing.md), and [the move](moving.md).

## Why

- One feature changes files in distant trees, and parallel agents meet in the same shared files.
- Little stops one area from reaching into the code of another. A rule and a list of allowed imports do it, and each change adds to the list.
- `cmd/`, `internal/cmd`, and `internal/bootstrap` each build part of a program.

With one folder for each area, the Go compiler keeps every other module out of a module's `internal/`.

## The folders

```text
cmd/
  afakt-server/                 main.go, run.go, config.go, connections.go, modules.go
  afakt-worker/  afakt/  af/    the same names in each program
api/
  common/  <group>/  admin/  guest/  events/
internal/
  modules/
    workloads/
      workload.go                 IDs and records that others can use
      errors.go
      config.go                   what it reads when a program starts
      actions/  alarms/           what the module declares,
      faults/  settings/            each in a package
      events/                     what other modules can subscribe to
      af/  afakt/  afaktserver/  afaktworker/  afaktworkload/
      afaktworkloadproxy/  afaktguest/  afaktguestinit/  afaktentrypoint/
      internal/
        domain/                   workload.go: rules, as functions of values
        app/                      use cases, and the interfaces that they call
        store/                    workload_repo.go, migrate/{sqlite,postgresql}/
        mcp/  cli/                how a request comes in
        workflows/  activities/
        subscribers/              reactions to events
        adapters/                 everything else outside the program
        wiring/                   what two program packages share
        osdrivers/                code for one system
        guest/                    what runs inside a workload
    shared/                       the few types that no area owns, as one package
    projects/  audit/  agents/    more areas, in the same shape
    faults/                       names for what can go wrong, and their types
    alarms/                       what needs somebody's attention, and its types
    web/                          serves the web app
    forge/                        pulls, reviews, and checks, from any forge
      events/
      af/  afaktserver/
      internal/prsize/
    github/                       what knows GitHub: webhooks in, calls out
      events/
      afaktserver/
      internal/
    afaktdev/
      afaktdev/                   the tools for the build, as one program
      internal/
    afaktdistrib/
      afaktup/  afaktrelease/
      internal/
  httpapi/                      handlers of the APIs
    <group>/  worker/  workload/  admin/  guest/
  guestclient/                the workload proxy's client for the guest
  platform/
    activities/  cli/  httpserver/
    config/  settings/  database/  events/  health/  lifecycle/
    problemdetails/  osdrivers/  webroutes/  testutil/
    typeid/  egress/  ownership/  and other small packages with two users
sdk/
  go/  ts/  python/             API clients
web/src/
  app/  shared/  modules/       the web app
test/
  integration/  e2e/  perf/   tests across modules
```

- **A module has only the folders that it needs.**
- **A package for a program has the program's name,** without hyphens. It's everything that the program gets from the module.
- **The root of a module has its types,** such as IDs, records, and errors, and its `Config` in `config.go`. It imports nothing from the module's `internal/`.
- **Each module declares its actions, alarms, faults, and settings in packages of those names,** such as `internal/modules/workloads/faults`. Like `events`, they're public. The types for settings are in `internal/platform/`. The types for faults and alarms are in the roots of `faults` and `alarms`, respectively. Code that imports both packages of one name gives the package of declarations an alias, such as `workloadsettings`, `workloadfaults`, or `workloadalarms`.
- **`internal/platform/` has nothing that belongs to one area.** Most of `internal/support` and `internal/cmdutil` goes there, and `internal/config` becomes `internal/platform/config`. What only one module uses goes in that module’s `internal/`.
- **`internal/modules/shared` has the types that different areas use and none owns.** Its first ones are `Actor`, for who made a change, and `Change`, for one revision of any record. It's one package of plain values and their checks.
- **The tools for the build are a module too,** `afaktdev`. It never imports code that it generates, or Bazel couldn’t build either one.

The proposed modules are `projects`, `workloads`, `agents`, `models`, `secrets`, `knowledge`, `audit`, `faults`, `alarms`, `watchdog`, `forge`, `github`, `web`, `afaktdistrib`, and `afaktdev`.

Under the proposal, imports between the two modules go only from `alarms` to `faults`. When `faults` publishes an event, `alarms` hears it through its `subscribers`. `watchdog` stays a module of its own.

Most names come from an area of the architecture, and each new area gets a module. Beside them is [`shared`](modules.md#the-shared-module). A worker is a resource of `workloads`, because one transaction often changes both.

## Forge and GitHub

The [design of the integration service](../../engineering/architecture/project-management/integration-service/index.md) puts it all in one service. Here its parts go to two modules, which talk through events. `github` has the side that faces GitHub, and `forge` has afakt's records:

| Module | From the design |
| --- | --- |
| `github` | The receiver of webhooks, intake, the lists to read and to send, comparisons, links, the calls with their tokens and limiter, and the connection and installations of the GitHub App |
| `forge` | Repositories, pulls, reviews, and checks |

Events go both ways:

- **From GitHub to afakt.** `github` reads what changed and saves it, with an event in its outbox. `forge` subscribes, reads through `github`, and changes its own records.
- **From afakt to GitHub.** `forge` commits a change with its event. `github` subscribes, reads through `forge`, and writes to GitHub.

Only the `subscribers` of each side import the other module. Other areas that sync, such as work items with issues, subscribe in the same way. A second forge is one more module that `forge` subscribes to. The types for secrets, such as `github-app`, stay in `secrets`, and so does today's provider of tokens for GitHub Packages.

## Inside a module

`domain`, `app`, and the packages around them keep their meaning. A decision that needs only values goes in `domain`. Steps that read or change something outside go in `app`, and each interface stands beside the use case that calls it:

```go
// internal/modules/workloads/internal/app
type WorkloadRepo interface {
	Get(ctx context.Context, id workloads.WorkloadID) (workloads.Workload, error)
	Create(ctx context.Context, w workloads.Workload, e events.WorkloadChanged) error
}

type WorkloadService struct{ repo WorkloadRepo }
```

- **One set of code in `store` serves SQLite and PostgreSQL.** Its tests run each case on both. What differs between the two, such as how a repeated key shows, is in `internal/platform/database`.
- **`mcp` and `activities` call `app`.** They don't make decisions.
- **A workflow calls `domain` and starts activities.** It never calls `app`, because Temporal runs a workflow's code again on a replay, and a use case reads the clock and the database. Work on a timer is a Temporal schedule in `workflows`, or part of the module's [`Run`](wiring.md#start-and-stop).
- **`cli` declares the calls that it needs.** The program's package hands it the [client from `sdk/go`](api.md). `afakt` always calls a server, and links no database and no server. The commands of `knowledge` run without a server, and `knowledge/af` gives them its own use cases.
- **Domain types and API types stay apart.** `sdk/go` and `internal/guestclient` have the generated types. `internal/httpapi` and `cli` convert.

## Between modules

A module reacts to another through an [event](../../engineering/architecture/events/index.md). The one whose record changed doesn't know who listens.

- **The change and its event commit together.** `Create` writes the record and the outbox row in one transaction, and the relay in `internal/platform/events` publishes the row.
- **An event points to a record and doesn't copy it,** [as today's rules require](../../../../../rules/engineering/events.yaml#events-003). The subscriber reads the record through an interface that it declares, and then calls its own `app`.
- **A subscriber copes with a late, repeated, or missing event.** It also compares the records from time to time.
- **An event says what happened,** never what to do.

A direct call is for the cases that an event can't serve:

| Call when | Such as | Why an event can't |
| --- | --- | --- |
| The caller needs the answer to go on | `agents` creates a launch's workload, and `workloads` can refuse it | An event has no reply |
| The answer has to be current | A right, or the state and version of a secret that `models` uses | An event doesn't replace a check |

- **A call goes through an interface.** The caller's `app` declares what it needs in the other module's types. The other module's program package offers a value that has those methods, and `cmd/` passes it in.
- **Calls form a graph without cycles.** A module calls modules below it. Its `subscribers` can also hear and read a module above it, so `cmd/` builds every module before any of them subscribes.
- **A module can import another module's public parts:** its root, `events`, and declarations. The compiler refuses its `internal/`.
- **A module's tables are private to it.** Other modules don't read or write them, and no foreign key points to them. The ID of another module's record is only a value.
- **A transaction belongs to one module.** It has the module's records and their outbox rows. Records that must commit together belong in the same module, apart from the [audit record](wiring.md#audit).
- **`internal/platform/events` writes the outbox and the history of records.** A `store` hands it the change, and it writes both in the transaction of that store. SQL for those two tables is in that package alone.
- **`internal/platform/database` has `InTx`.** It puts the transaction in the context, where a `store` finds it, and joins one that's already open. An error inside rolls back the whole transaction, even if the outer code handles it, so half of the work can't commit. Nor does code in a transaction call another module, Temporal, NATS, or any other server.
- **Each module gets its own handle from `internal/platform/database`.** The pool of connections stays inside that package, so no code can go around the open transaction by mistake. The transaction in the context remembers which module opened it. Another module's handle returns an error when it finds that transaction, so no module can join by accident. The [audit writer](wiring.md#audit) is the exception.
- **Across two modules, a workflow repeats the call until it gets an answer.** To start an agent, `agents` writes the launch and starts its workflow, which calls `workloads` with the launch's ID. If the server stops before the workflow starts, a sweep finds the launch and starts it, as [the launch design](../../engineering/architecture/agents/execution.md) has it. A second call with that ID doesn't make another workload. If `workloads` refuses, the workflow marks the launch as failed. Separate commits are on purpose. They keep a clear boundary between `workloads` and whatever builds on it.
- **A migration's name starts with its time in UTC,** as `YYYYMMDDHHMMSS`, with a file of that name for each database. Modules can then add migrations side by side without agreeing on the next number. A module's folder has its migration files, and `internal/platform/events` has those for the outbox and the history of records.
- **[goose](https://github.com/pressly/goose) applies them,** in place of today's own runner. It keeps a row for each applied migration, and applies every file without one in the order of their times. Today's stores only the highest number, and would skip a migration that merges after a later one. The server takes its lock before goose starts, and refuses a database with a row that it has no file for.
- **A module's new migration has to be later than its own on `main`,** because it can change what they created. The times of other modules don't matter for it, since no foreign key crosses.

### Questions about two modules

No query joins the tables of two modules. The module that asks stitches the answer together from two queries:

- **The module that makes a link stores it.** `agents` creates a launch's workload, so it stores the workload's ID, with an index. It answers which launches used a workload, too.
- **For details from both, it reads its own page of records first.** Then it asks the other module once, with the list of their IDs.
- **The module above asks.** `agents` knows `workloads`, and never the other way around. A page about a workload gets its launches from the API of `agents`.

A list that filters or sorts by fields of both modules can't work this way. It would need a copy of those fields in the asking module, which events keep current. That copy waits until a screen needs it.

What a module offers to others has a batch method for each resource that they list:

```go
GetWorkloadsByIDs(ctx context.Context, ids []workloads.WorkloadID) (map[workloads.WorkloadID]workloads.Workload, error)
```

- **It's one query** for the whole list.
- **An ID without a record is missing from the map,** and that isn't an error. The other module can delete a record at any time. The list then shows the row without those details.
- **A call for one record never stands in a loop over rows.** With 50 launches on a page, that would be 51 queries in place of 2.

## Imports and checks

![The layers of one module. A program uses a module's package for it. That package connects the edges, such as store and activities. The edges call app, app calls domain, and domain uses the module's root. Workflows start activities and call domain, and never app. From outside the module, the public parts are its root with its events and declarations. A module's subscribers call its app and hear another module. Every package can use shared, and shared doesn't use any module. Code in internal/platform can also use the root of the faults module.](./layers.d2)

Folder names, exported names, and imports come from fixed lists, so a test can check them by name. See [the structure of a module](modules.md) for the lists, and [rules](rules.md) for each rule and its check.

## Pages that change on approval

The operator approved this RFC. These pages and rules change with the code that they're about.

| Page or rule | What changes |
| --- | --- |
| [Go boundaries](../../../../../rules/engineering/go/boundaries.yaml) | Layers are folders of a module. The list of imports for each package goes, and with it `go-boundaries-006`. `internal/cmd`, `internal/bootstrap`, and the rules for composition roots go, and the files of a `cmd/` package take their place |
| [Go layout](../../../../../rules/engineering/go/layout.yaml) | `go-layout-005` allows the standard files of a `cmd/` package, `sdk/` is outside `internal/`, and `go-layout-011` allows code for one system below any `osdrivers` folder |
| Rules for testing, commands, configuration, databases, and [the web app](../../../../../rules/engineering/web.yaml) | The paths that they name |
| [Database rules](../../../../../rules/engineering/database.yaml) | `database-029` names a migration by its time and not by the next number. `database-020` asks for no foreign key to another module's table |
| [How to test Go code](../../engineering/guides/go-testing.md) | Its paths, and the shared helpers |
| [How to write a fault page](../../processes/fault-management/fault-pages.md) | A module declares its faults in Go, with their text, in its `faults` package. A fault that more than one module can have goes in `internal/modules/faults` |
| [The integration service](../../engineering/architecture/project-management/integration-service/index.md) | Its parts go to `github` and `forge`, and two events replace the transaction that a read shares with the work service |
| [Events architecture](../../engineering/architecture/events/index.md) and [events standard](../../../../../rules/engineering/events.yaml) | Parts of the server react to each other's records through a module's `subscribers` |
| [Building block view](../../engineering/architecture/05-building-block-view.md) and [crosscutting concepts](../../engineering/architecture/08-crosscutting-concepts.md) | The package table and the section about ports and adapters |
| [The web UI's frontend](../../engineering/architecture/web-ui/frontend.md) and [backend](../../engineering/architecture/web-ui/bff.md) | Modules take the place of the five layers, and the listener is `internal/modules/web` |
| [Configuration rules](../../../../../rules/engineering/configuration.yaml) | A value that's read at start is a *key*, and [*setting*](wiring.md#configuration-and-settings) means only a runtime one |
| [Command standard](../../../../../rules/engineering/go/cli.yaml) | A command declares the calls that it needs, and the factory of a whole program goes (`go-cli-002`, `go-cli-006`, and `go-cli-011`). `go-cli-007` gets an exception for the commands of `afakt-dev`. Those for `release-list`, `release-root`, and the tools without subcommands go |
| RFC 0014, the API's files | Retired. This RFC replaces it |
