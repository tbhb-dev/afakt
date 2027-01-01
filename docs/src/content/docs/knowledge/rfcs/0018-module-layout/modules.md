---
type: RFC Page
title: The structure of a module
description: The folders, files, exported names, and imports that every module has in common.
x-afakt-id: 01mb2ybepzf3qttswtget8a8bw
generated:
  by: claude-code/claude-sonnet-5-6
  at: "2026-12-30T08:00:00Z"
x-afakt-relations:
  part-of: [index.md]
sidebar: {label: Module structure, order: 1}
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# The structure of a module

Modules are laid out alike. Folder names and exported names come from fixed lists, so a test can check them without knowing what a module does. Most filenames are a habit and not a rule. [Rules](rules.md) has each rule and its check.

## A full module

A module has only the folders that it needs.

```text
internal/modules/workloads/
  doc.go                        what the module is for
  workload.go                   a resource: its ID and record
  errors.go
  config.go
  actions/actions.go            alarms/, faults/, and settings/ the same way
  events/workload.go
  afaktserver/                  module.go, register.go, flags.go
  afaktworker/  afakt/  af/     the same names
  afaktworkload/  afaktworkloadproxy/
  afaktguest/  afaktguestinit/  afaktentrypoint/   the programs in the guest
  workloadstest/                fakes that other modules' tests need
  internal/
    domain/                     workload.go, workload_state.go
    app/                        workload.go
    store/                      store.go, workload_repo.go, migrate/, storetest/
    mcp/                        tools.go, workload.go
    cli/af/workload/create/     create.go, the command `af workload create`
    workflows/                  register.go, workload.go
    activities/                 register.go, workload.go
    subscribers/                secrets.go
    adapters/containerd/        containerd.go
    osdrivers/hypervisor/       the interface, linux/, macos/, windows/, and host/
    wiring/                     what two of its program packages share
    guest/runtime/              what runs inside a workload, in packages of its own
```

## Folders

These are the public folders that a module can have:

| Public folder | What it has |
| --- | --- |
| `events` | What other modules can subscribe to |
| `actions`, `alarms`, `faults`, `settings` | What the module declares |
| A program's name | What that program gets from the module. The name is a folder of `cmd/` without hyphens |
| `<module>test` | Fakes for tests, marked `testonly` |

In `internal/`, the names in the tree have a fixed meaning. A folder with any other name, such as `forge/internal/prsize`, is a package for one job, and it imports only the root. A misspelled `stores` then fails as soon as it imports anything more.

A layer such as `domain` starts as one package. One that grows can have packages below it, such as `domain/lint` in `knowledge`. For their imports, use the row of the layer in the [import table](#imports).

## Resources and files

A **resource** is a root file with records of its own. `doc.go`, `errors.go`, `config.go`, and `registry.go` aren't resources. The last one is for a `Registry` that other modules plug into, such as the one for loggers in `audit`. The layers reuse its name where they have something for it. A reader who knows that `workloads` has a `workload` can then find its rules, use cases, queries, and handlers without a search.

This table is the usual form. No test refuses another filename that says what's in it, such as `machine.go`, and every package can have a `doc.go`.

| Folder | Fixed files | For each resource |
| --- | --- | --- |
| Root | `doc.go`, `errors.go`, `config.go`, `registry.go` | `workload.go` |
| `events` | None | `workload.go` |
| A folder of declarations | `<folder>.go` | None |
| `domain`, `app` | None | `workload.go` |
| `store` | `store.go` | `workload_repo.go` |
| `mcp` | `tools.go` | `workload.go` |
| `workflows`, `activities` | `register.go` | `workload.go` |
| `subscribers` | None | None. One file for each module that it hears |
| `cli/<program>/…`, [a command](#commands) | The command's name, as `create.go` | None |
| `adapters/<name>` | `<name>.go` | Any other name |
| A program's package | `module.go`, `register.go`, `flags.go` | None |

A file for a resource or a command can have a topic after the name, such as `workload_state.go` or `workload_events_repo.go`. Tests are in `<file>_test.go` beside their file, and generated files end in `gen.go`.

## Commands

A command declares the calls that it needs, in an options struct that its constructor takes. No factory for a whole program exists. A module can have commands for more than one program. The first folder in `cli` names the program, as its program package does. Below that, there's a folder for each word that runs the command, and the file has the last word's name, with `_` for `-`:

| Command | File |
| --- | --- |
| `af pr` | `cli/af/pr/pr.go` |
| `af pr check` | `cli/af/pr/check/check.go` |
| `afakt llm profile create` | `cli/afakt/llm/profile/create/create.go` |
| `afakt-dev gen-api` | `cli/afaktdev/gen-api/gen_api.go` |

A command can import every command of the same program in its module, and no command of another program. A reviewer watches that commands don't grow into each other. A program's package imports only its own folder of `cli`, so `af` doesn't link the commands of `afakt`. Each folder below `cli` is a command. Code that commands share can still go in a package for one job.

When a command belongs to no module, such as `afakt version` or `afakt server start`, its code is in `internal/platform/cli` and `cmd/` adds it.

## Exported names

| In | What it exports |
| --- | --- |
| A program's package | `Deps`, `Sources`, `Module`, `New`, `AddFlags`, and `Migrations`. The methods of `Module` are free: `Run`, `Start`, and `Stop`, the [`Register` methods](wiring.md#a-programs-package), and those that hand `cmd/` a value for another module or a handler, such as `Facade` |
| A folder of declarations | `All`, and a handle for each declaration |
| `config.go` | `Config` with `Validate`, and `DefaultConfig` |
| A group in [`internal/httpapi`](api.md#handlers) | `Deps` and the interfaces in it, `Handler`, `New`, `RegisterHTTP`, and `RegisterWeb` |
| A command | [`NewCmd<Name>`](../../../../../rules/engineering/go/cli.yaml#go-cli-002) |

## Code for one operating system

- **It's below a folder named `osdrivers`.** Its first place is under its only user, such as `internal/adapters/<name>/osdrivers`. When a second folder of the module needs it, it goes in `internal/osdrivers`, and when a second module does, in `internal/platform/osdrivers`.
- **A small job is one package,** such as `osdrivers/files`, with a file for each system and `_unix.go` for what Linux and macOS share. What only one system has goes in a folder `linux`, `macos`, or `windows`. A `host` folder beside those three picks the one for the present system.
- **It has types of its own** where the module's would make a cycle or point upward. For example, `internal/platform/osdrivers/signals` has a `Signal`, and `workloads` converts its own.
- **A file's path says which systems build it.** A file for one system ends in `_linux.go`, `_darwin.go`, or `_windows.go`, or it's in that system's folder. What Linux and macOS share ends in `_unix.go`, and has a `unix` constraint, because Go doesn't read one from that name. Any other file is for all three. Tests follow the same endings, as in `files_linux_test.go`.
- **Two more endings are for code without a file for each system.** `_other.go` has what the rest of the systems get. When code needs C, its file adds the `cgo` constraint, and `_other.go` also covers a build without it.

### Choosing the CI runners

A pull request takes a macOS runner only when its change can behave differently there. `ci/select/choose-jobs.sh` decides. It reads paths, build constraints, and a list of folders that somebody keeps by hand. After the move, the list and paths such as `internal/driver/macos/` match no file, which the script doesn't report. The merge queue reads the same list, so a change that breaks something on macOS could reach `main` before anyone hears of it.

With the rule on paths, the script can tell the system of any file below `osdrivers`:

| A changed file below `osdrivers` | Tested on |
| --- | --- |
| `linux/`, or `_linux.go` | Linux |
| `macos/`, `_darwin.go`, or `_unix.go` | Linux and macOS |
| `windows/`, or `_windows.go` | Linux and Windows |
| Any other | All three |

The list by hand stays, for code outside `osdrivers` whose tests differ by system, and so do the Bazel targets that the script names. A copy of something in either list adds its new path in the same change. A new test fails when one of the script's patterns matches no file, and it checks which jobs a sample of paths gets.

## The shared module

`internal/modules/shared` is the exception to this structure. Modules import it to mean the same thing by the same word, so each type there is an agreement between them.

- **It's one package, without folders.** It has values and the functions that check them. It has no store, use case, event, or program package.
- **A type goes there when two modules need it with the same meaning and neither owns it.** The ID of a project stays in `projects`, although others store it. Types that only look alike stay apart, each in its module.
- **It's at the bottom.** Of afakt's packages, it imports only `internal/platform/typeid`. Every folder of a module can import it, `domain` too.
- **`internal/platform/` can import `shared` and the root of `faults`.** `internal/platform/events` needs `Change` to write the history of records. Packages such as `registryhttp` return named faults. Of afakt's packages, the root of `faults` imports only `internal/platform/errs` and `internal/modules/shared`, so those imports can't form a cycle. Every module can import the root of `faults`.
- **Code without a word of afakt's own stays in `internal/platform/`,** such as sizes in bytes or the format of an ID.

## Imports

| Folder in a module | Can import from its module |
| --- | --- |
| Root | Nothing |
| `events` | Root |
| An `osdrivers` | Root, other packages of `osdrivers` |
| A package for one job | Root |
| `actions`, `alarms`, `faults`, `settings` | Root |
| `internal/domain` | Root |
| `internal/app` | `domain`, root, `events`, packages for one job |
| `store` | `app`, `domain`, root, `events`, packages for one job |
| `adapters` | The same as `store`, other adapters, and `osdrivers` |
| `mcp`, `activities` | `app`, `domain`, root, `events`, packages for one job |
| `workflows` | `activities`, `domain`, root, `events` |
| `subscribers` | `app`, `domain`, root, `events`, packages for one job |
| `internal/guest` | Root, packages for one job, `osdrivers`, and other packages of `guest` |
| `cli` | `domain`, root, packages for one job, and the commands of the same program |
| A program's package, `internal/wiring` | Everything in the module |

A package can also import others of its own layer. The table says so where that's between folders with separate jobs. Each folder in `internal/`, and each program's package, can import the declarations too. The one exception is `workflows`, which can't import `settings`. A replay then never reads a value that has changed since the first run. Every folder can use `shared` and the public parts of other modules, and all but `domain` can use `internal/platform/`. For `domain`, the check has a list of packages with only values in them, such as `internal/platform/typeid`. Only `adapters`, `guest`, the program packages, `internal/wiring`, and other packages of `osdrivers` import an `osdrivers`. Those in `internal/platform/osdrivers` are for `internal/platform/` and for the same folders of each module.

In the other direction, `sdk/` doesn't import a module. Inside one, `cli`, `adapters`, and the program packages can use it. Handlers are stricter. One in `internal/httpapi` imports only the roots and declarations of modules. Only the `adapters` of `workloads`, the workload proxy's program package, and `internal/httpapi/guest` import `internal/guestclient`.
