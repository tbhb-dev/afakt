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

These are the rules that the layout makes possible. Approval of this RFC would add them to the [standards](../../../../../rules/engineering/go/boundaries.yaml), each in the file for its subject. The numbers are only for review, and none of the rules is in force yet.

**Layer test** means `//test/layers`, which reads the Go files and compiles nothing. Today it checks some rules of this kind. Most of its checks here would be new. A new module gets them from its folder names, with no new line anywhere. The new tree starts with an empty list of exceptions.

## Modules and folders

| ID | Rule | Check |
| --- | --- | --- |
| M1 | Each folder of `internal/modules/` is one module and has a `doc.go` | Layer test |
| M2 | A public folder of a module is `events`, a folder of declarations, `<module>test`, or a program's name | Layer test |
| M3 | A folder of a module's `internal/` with a name that [the module tree](modules.md#a-full-module) doesn't list is a package for one job, and imports only the root | Layer test |
| M4 | Test helpers are `testonly`, and production code doesn't import them | Bazel |

## Files and names

| ID | Rule | Check |
| --- | --- | --- |
| M5 | In `events`, `domain`, `app`, `mcp`, `workflows`, and `activities`, a filename is a resource's name or one of the folder's fixed filenames | Layer test |
| M6 | In `store`, a file is `<resource>_repo.go` or `store.go`, and migrations are in `migrate/{sqlite,postgresql}/` | Layer test |
| M7 | `subscribers` has one file for each module that it hears, with that module's name | Layer test |
| M8 | A program's package has only `module.go`, `register.go`, and `flags.go` | Layer test |
| M9 | A program's package exports only [the listed names](modules.md#exported-names) | Layer test |
| M10 | A folder of declarations exports `All` | Layer test |
| M11 | `config.go` declares `Config`, `DefaultConfig`, and `Config.Validate` | Layer test |
| M12 | `store/<resource>_repo.go` declares `<Resource>Repo` | Layer test |
| M13 | A command's folder is `internal/cli/<program>/` and then [its words](modules.md#commands), and it has a constructor `NewCmd<Name>` | Layer test |
| M46 | A program's package imports only its own folder of `internal/cli` | Layer test |
| M49 | A group in `api/` with an `index.yaml` has a package of its name in `internal/httpapi` and in `sdk/go`. The client of `guest` is `internal/guestclient` instead | Layer test |
| M50 | A package of `internal/httpapi` imports of a module only its root and declarations | Layer test |

## Imports

| ID | Rule | Check |
| --- | --- | --- |
| M14 | No module imports another module's `internal/` | Compiler |
| M15 | A folder of a module imports only what [its row](modules.md#imports) names | Layer test |
| M16 | `workflows` doesn't import `settings` | Layer test |
| M17 | The root, `events`, `domain`, and `app` don't import an `osdrivers` | Layer test |
| M18 | Modules call each other in a graph without cycles, apart from `subscribers` | Layer test |
| M19 | `workloads` doesn't import `agents` | Layer test |
| M20 | `internal/platform/` doesn't import a module | Layer test |
| M21 | `sdk/` doesn't import a module. In a module, only `cli`, `adapters`, and program packages import `sdk/` | Layer test |
| M22 | `domain` doesn't import a package that does input or output | `depguard`, as today |
| M23 | Each package imports only what its list names | `go-arch-lint`, as today |

## Programs

| ID | Rule | Check |
| --- | --- | --- |
| M24 | A `cmd/` package has only [its standard files](wiring.md#the-files-of-a-cmd-package) | Layer test |
| M25 | `main.go` has the doc comment, the version, and a `main` that calls `run` and exits with its status | Layer test |
| M26 | One `cmd/` package doesn't import another | Compiler |
| M27 | `af` and `afakt-worker` link no database and no server | Each program's `deps_test` |
| M28 | `afakt-guest-init` links only what its list names | Its `linked_test` |
| M44 | No folder of a module's `internal/`, apart from an `osdrivers`, calls `net.Listen` | `forbidigo` |
| M45 | `New` and the `Register` methods don't start a goroutine or open a listener | `goleak` in a test that builds the module, and review |

## Code for one system

| ID | Rule | Check |
| --- | --- | --- |
| M29 | A file with a build constraint for a system is below a folder named `osdrivers`, apart from the guest's | `//test/systems` |
| M47 | Below `osdrivers`, [the path of a file](modules.md#code-for-one-operating-system) agrees with its build constraint | `//test/systems` |
| M48 | Each path pattern of `ci/select/choose-jobs.sh` matches a file | Its test |

## Records and events

| ID | Rule | Check |
| --- | --- | --- |
| M30 | A module's `store` names only tables that the module's migrations create | Layer test |
| M31 | No two migrations have the same number | A migration test |
| M32 | A store joins only its module's transactions | `internal/platform/database`, while the program runs |
| M33 | A change and its event commit together | Store contract tests |
| M34 | Code in a transaction doesn't call another module, Temporal, NATS, or another server | Review |
| M35 | Records that must commit together belong to one module, apart from the audit record | Review |
| M36 | A subscriber copes with a late, repeated, or missing event | Its tests, and review |
| M37 | An event says what happened, not what to do | Review |

## Configuration and settings

| ID | Rule | Check |
| --- | --- | --- |
| M38 | The name of a key or setting of a module starts with the module's name | Layer test |
| M39 | No name is both a key and a setting | Layer test |

## Tests and the web app

| ID | Rule | Check |
| --- | --- | --- |
| M40 | Tests take every condition in `domain` both ways | Coverage check, as today |
| M41 | Each store's contract runs on SQLite and PostgreSQL | CI fails on a skipped case |
| M42 | Tests across modules are in `test/integration`, `test/e2e`, or `test/perf` | Layer test |
| M43 | A folder of `web/src` imports only what [its row](web.md#imports) names | `//web:boundaries_test`, as today |

## Present rules

| Rule today | What happens to it |
| --- | --- |
| [`go-layout-005`](../../../../../rules/engineering/go/layout.yaml#go-layout-005), [`go-layout-006`](../../../../../rules/engineering/go/layout.yaml#go-layout-006), and [`go-layout-011`](../../../../../rules/engineering/go/layout.yaml#go-layout-011) | Replaced by the rules for programs, folders, and code for one system |
| [`go-boundaries-001`](../../../../../rules/engineering/go/boundaries.yaml#go-boundaries-001) and [`go-boundaries-002`](../../../../../rules/engineering/go/boundaries.yaml#go-boundaries-002) | Replaced by the table of folders |
| [`go-boundaries-011`](../../../../../rules/engineering/go/boundaries.yaml#go-boundaries-011) to [`go-boundaries-013`](../../../../../rules/engineering/go/boundaries.yaml#go-boundaries-013), about composition roots | Replaced by the files of a `cmd/` package |
| [`go-boundaries-014`](../../../../../rules/engineering/go/boundaries.yaml#go-boundaries-014) | The compiler does it for every adapter in a module's `internal/` |
| [`go-boundaries-016`](../../../../../rules/engineering/go/boundaries.yaml#go-boundaries-016) | Replaced by the modules `agents` and `workloads` |
| [`go-cli-010`](../../../../../rules/engineering/go/cli.yaml#go-cli-010) | The root command moves to `cmd/`, and each command to its module |
| The other rules for boundaries, layout, and commands | They stay, with new paths |
