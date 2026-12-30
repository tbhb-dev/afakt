---
type: RFC Page
title: Rules
description: Every rule that the module layout makes possible, with what would check each one.
x-afakt-id: 01mb2ybeqhe5t9h2bbb59gxkxb
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T08:00:00Z"
x-afakt-relations:
  part-of: [index.md]
sidebar: {label: Rules, order: 2}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# Rules

These are the rules that the layout makes possible. None is in force yet. Approval of this RFC would add them to the [standards](../../../../../rules/engineering/go/boundaries.yaml), each in the file for its subject. The numbers are only for review, so gaps don't matter.

**Layer test** means `//test/layers`, which reads the Go files and compiles nothing. Today it checks some rules of this kind. Most of its checks here would be new. A new module gets them from its folder names, with no new line anywhere. The new tree starts with an empty list of exceptions, and it isn't in `.go-arch-lint.yml`.

## Modules and folders

| ID | Rule | Check |
| --- | --- | --- |
| M1 | Each folder of `internal/modules/` is one module and has a `doc.go` | Layer test |
| M55 | [`shared`](modules.md#the-shared-module) is one package without folders, and of afakt's packages it imports only `internal/platform/typeid` | Layer test |
| M2 | A public folder of a module is `events`, a folder of declarations, `<module>test`, or a program's name. The name of a `cmd/` folder counts without its `-next` | Layer test |
| M3 | A folder of a module's `internal/` with a name that [the module tree](modules.md#a-full-module) doesn't list is a package for one job. Of its module, it imports only the root and the declarations | Layer test |
| M4 | Test helpers are `testonly`, and production code doesn't import them | Bazel |

## Files and names

| ID | Rule | Check |
| --- | --- | --- |
| M6 | A module's migrations are in `store/migrate/{sqlite,postgresql}/`, and those of a package in `internal/platform/` in its own `migrate/{sqlite,postgresql}/` | Layer test |
| M7 | `subscribers` has one file for each module that it hears, with that module's name | Layer test |
| M9 | Apart from the methods of `Module`, a program's package exports only [the listed names](modules.md#exported-names) | Layer test |
| M10 | A folder of declarations exports `All` | Layer test |
| M11 | `config.go` declares `Config`, `DefaultConfig`, and `Config.Validate` | Layer test |
| M13 | A command's folder is `internal/cli/<program>/` and then [its words](modules.md#commands), and it has one constructor whose name starts with `NewCmd` | Layer test |
| M46 | A program's package imports only its own folder of `internal/cli` | Layer test |
| M49 | A folder in `api/` with paths has a package of its name in `internal/httpapi` and in `sdk/go`. The client of `guest` is `internal/guestclient` instead | Layer test |
| M54 | A server refuses a caller that it doesn't know on each route, apart from [a short list](wiring.md#who-can-call) | A test that calls every registered route |
| M50 | A package of `internal/httpapi` imports of a module only its root and declarations | Layer test |

## Imports

| ID | Rule | Check |
| --- | --- | --- |
| M14 | No module imports another module's `internal/` | Compiler |
| M15 | A folder of a module imports only what [its row](modules.md#imports) names | Layer test |
| M16 | `workflows` doesn't import `settings` | Layer test |
| M17 | In a module, only `adapters`, `internal/guest`, program packages, `internal/wiring`, and another `osdrivers` import an `osdrivers`. `internal/platform/` can import its own | Layer test |
| M18 | Imports between modules, apart from those in `subscribers`, form a graph without cycles | Layer test |
| M19 | `workloads` doesn't import `agents` | Layer test |
| M20 | `internal/platform/` doesn't import a module, apart from `shared` | Layer test |
| M21 | `sdk/` doesn't import a module. In a module, only `cli`, `adapters`, and program packages import `sdk/` | Layer test |
| M22 | `domain` imports only `shared`, the public parts of modules, and the packages of `internal/platform/` that a list names, and none of Go's packages for input or output | `depguard` |
| M23 | Only the folders on a list import a library from outside. For a database driver, that's `internal/platform/database` | `depguard` |
| M51 | Only the `adapters` of `workloads`, `afaktworkloadproxy`, and `internal/httpapi/guest` import `internal/guestclient` in production. The guest link integration test uses it on the host side | Layer test |
| M52 | `workflows` doesn't import `app` | Layer test |

## Programs

| ID | Rule | Check |
| --- | --- | --- |
| M24 | The Go files of a `cmd/` package are only [its standard files](wiring.md#the-files-of-a-cmd-package) | Layer test |
| M25 | `main.go` has the doc comment, the version, and a `main` that calls `run` and exits with its status. It can also set up signals. The guest's programs are the exception | Layer test |
| M26 | One `cmd/` package doesn't import another | Compiler |
| M27 | `af`, `afakt`, `afaktup`, `afakt-worker`, and `afakt-workload` don't link `internal/platform/database` or a server. Those five and `afakt-workload-proxy` don't link the SDK of Temporal | Each program's test of its linked packages, `deps_test` or `linked_test` |
| M28 | `afakt-guest`, `afakt-guest-init`, `afakt-launch`, and `afakt-workload-proxy` link only what their lists name | Each program's `linked_test` |
| M44 | No folder of a module's `internal/`, apart from an `osdrivers`, opens a listener. The check covers `net.ListenConfig` and each `Listen` function of `net`, `tls`, and `http` | `forbidigo` |
| M45 | `New` and the `Register` methods don't start a goroutine or open a listener | Review, and `goleak` in a test that builds the module |

## Code for one system

| ID | Rule | Check |
| --- | --- | --- |
| M29 | A file with a build constraint for a system is below a folder named `osdrivers`, apart from the guest's | `//test/systems` |
| M47 | Below `osdrivers`, [the path of a file](modules.md#code-for-one-operating-system) agrees with its build constraint | `//test/systems` |
| M48 | Each path pattern of `ci/select/choose-jobs.sh` matches a file, and sample paths get the right jobs | Its test |

## Records and events

| ID | Rule | Check |
| --- | --- | --- |
| M30 | The SQL in a module uses only the tables that the module's migrations create | [Layer test](#tables-in-sql), and the store contract tests, which run only those migrations and the ones for the outbox, history, and audit |
| M31 | A migration's name starts with a time as `YYYYMMDDHHMMSS`. No two migrations have the same time, and each has a file for each database | Layer test |
| M57 | A module's new migration is later than its newest one on `main` | `af pr check`, which compares with `main` |
| M53 | No foreign key points to another module's table | The same as for M30 |
| M32 | A store joins only its module's transactions | `internal/platform/database`, while the program runs |
| M33 | A change and its event commit together | Store contract tests |
| M34 | Code in a transaction doesn't call another module, Temporal, NATS, or another server | Review |
| M35 | Records that must commit together belong to one module, apart from the audit record | Review |
| M56 | A module that others list from [offers `Get<Resources>ByIDs`](index.md#questions-about-two-modules), and a list calls it once for a page | A test of each list that counts the calls, and review |
| M36 | A subscriber copes with a late, repeated, or missing event | Its tests, and review |
| M37 | An event says what happened, not what to do | Review |

### Tables in SQL

A handle of `internal/platform/database` knows its module, but not what a statement reads. The layer test reads the SQL in the files instead:

- **The migrations say which module a table belongs to,** also after they rename it. A table that two modules create fails.
- **Each constant string with SQL in a module's Go files counts,** with joined strings as one. Stores write SQL's words in capitals, and that tells a statement from other text. If one names another module's table where SQL expects a table, the check fails and names that module. That includes the second table after a comma, and a name in quotes or with a schema. Migrations and other `.sql` files get the same check, so it also finds foreign keys.
- **SQL takes a table's name only from a constant.** The check can't see a name that the program puts together, so it refuses such a statement. The rest of a statement can still come from code, such as its conditions or a list of IDs.
- **The tables of `internal/platform/` belong to no module.** The check refuses them in a module's SQL. A store writes to the outbox and the history through `internal/platform/events`.

## Configuration and settings

| ID | Rule | Check |
| --- | --- | --- |
| M38 | The full name of a key or setting of a module starts with the module's name | A test that reads each program's `config` and every definition |
| M39 | No name is both a key and a setting | The same test |

## Tests and the web app

| ID | Rule | Check |
| --- | --- | --- |
| M40 | Tests take every condition in `domain` both ways, in every module that has one | Coverage check, which finds the modules itself |
| M41 | Each store's contract runs on SQLite and PostgreSQL | CI finds the stores itself, and fails on a skipped case |
| M42 | A test that runs two modules together is in `test/integration`, `test/e2e`, or `test/perf` | Layer test |
| M43 | A folder of `web/src` imports only what [its row](web.md#imports) names | `//web:boundaries_test`, as today |

## Present rules

| Rule today | What happens to it |
| --- | --- |
| [`go-layout-005`](../../../../../rules/engineering/go/layout.yaml#go-layout-005), [`go-layout-006`](../../../../../rules/engineering/go/layout.yaml#go-layout-006), and [`go-layout-011`](../../../../../rules/engineering/go/layout.yaml#go-layout-011) | Replaced by the rules for programs, folders, and code for one system |
| [`go-boundaries-001`](../../../../../rules/engineering/go/boundaries.yaml#go-boundaries-001) and [`go-boundaries-002`](../../../../../rules/engineering/go/boundaries.yaml#go-boundaries-002) | Replaced by the table of folders |
| [`go-boundaries-006`](../../../../../rules/engineering/go/boundaries.yaml#go-boundaries-006), a list of imports for each package | Goes. The table of folders and the lists for `depguard` take its place |
| [`go-boundaries-011`](../../../../../rules/engineering/go/boundaries.yaml#go-boundaries-011) to [`go-boundaries-013`](../../../../../rules/engineering/go/boundaries.yaml#go-boundaries-013), about composition roots | Replaced by the files of a `cmd/` package |
| [`go-boundaries-014`](../../../../../rules/engineering/go/boundaries.yaml#go-boundaries-014) | The compiler does it for every adapter in a module's `internal/` |
| [`go-boundaries-016`](../../../../../rules/engineering/go/boundaries.yaml#go-boundaries-016) | Replaced by the modules `agents` and `workloads` |
| [`go-cli-002`](../../../../../rules/engineering/go/cli.yaml#go-cli-002), [`go-cli-006`](../../../../../rules/engineering/go/cli.yaml#go-cli-006), and [`go-cli-011`](../../../../../rules/engineering/go/cli.yaml#go-cli-011) | A command takes its own options struct in place of its program's factory |
| [`go-cli-010`](../../../../../rules/engineering/go/cli.yaml#go-cli-010) | The root command moves to `cmd/`, and each command to its module |
| The other rules for boundaries, layout, and commands | They stay, with new paths |
