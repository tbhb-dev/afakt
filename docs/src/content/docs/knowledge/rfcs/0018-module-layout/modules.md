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

Modules are laid out alike. Folder names, filenames, and exported names come from fixed lists, so a test can check them without knowing what a module does. [Rules](rules.md) has each rule and its check.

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
  afaktguest/  afaktguestinit/  afaktlaunch/   the programs in the guest
  workloadstest/                fakes that other modules' tests need
  internal/
    domain/                     workload.go, workload_state.go
    app/                        workload.go
    store/                      store.go, workload_repo.go, migrate/, storetest/
    mcp/                        tools.go, workload.go
    cli/afakt/workload/create/  create.go, the command `afakt workload create`
    workflows/                  register.go, workload.go
    activities/                 register.go, workload.go
    subscribers/                agents.go
    adapters/containerd/        containerd.go
    osdrivers/files/            files_linux.go, files_darwin.go, files_windows.go
    wiring/                     what two of its program packages share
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

## Resources and files

A **resource** is a root file with records of its own. `doc.go`, `errors.go`, `config.go`, and `registry.go` aren't resources. The last one is for a `Registry` that other modules plug into, such as the one for loggers in `audit`. The layers reuse its name. A reader who knows that `workloads` has a `workload` can find its rules, use cases, queries, and handlers without a search.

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

A module can have commands for more than one program. The first folder in `cli` names the program, as its program package does. Below that, there's a folder for each word that runs the command, and the file has the last word's name, with `_` for `-`:

| Command | File |
| --- | --- |
| `af pr` | `cli/af/pr/pr.go` |
| `af pr check` | `cli/af/pr/check/check.go` |
| `afakt llm profile create` | `cli/afakt/llm/profile/create/create.go` |
| `afakt-dev gen-api` | `cli/afaktdev/gen-api/gen_api.go` |

A command that groups others imports the folders below it. A program's package imports only its own folder of `cli`, so `af` doesn't link the commands of `afakt`. Each folder below `cli` is a command. What commands share goes in a package for one job.

## Exported names

| In | What it exports |
| --- | --- |
| A program's package | `Deps`, `Sources`, `Module`, `New`, `AddFlags`, and `Migrations`. On `Module`, `Run` and the [`Register` methods](wiring.md#a-programs-package) |
| A folder of declarations | `All`, and a handle for each declaration |
| `config.go` | `Config` with `Validate`, and `DefaultConfig` |
| A group in [`internal/httpapi`](api.md#handlers) | `Deps`, `Handler`, `New`, and `RegisterHTTP` |
| `store/workload_repo.go` | `WorkloadRepo` |
| A command | [`NewCmd<Name>`](../../../../../rules/engineering/go/cli.yaml#go-cli-002) |

## Code for one operating system

- **It's below a folder named `osdrivers`.** Its first place is under its only user, such as `internal/adapters/<name>/osdrivers`. When a second folder of the module needs it, it goes in `internal/osdrivers`, and when a second module does, in `internal/platform/osdrivers`.
- **A small job is one package,** such as `osdrivers/files`, with a file for each system and `_unix.go` for what Linux and macOS share. What only one system has goes in a folder `linux`, `macos`, or `windows`.
- **A file's path says which systems build it.** A file for one system ends in `_linux.go`, `_darwin.go`, or `_windows.go`, or it's in that system's folder. What Linux and macOS share ends in `_unix.go`, and has a `unix` constraint, because Go doesn't read one from that name. Any other file is for all three.

### Choosing the CI runners

A pull request takes a macOS runner only when its change can behave differently there. `ci/select/choose-jobs.sh` decides. It reads paths, build constraints, and a list of folders that somebody keeps by hand. After the move, the list and paths such as `internal/driver/macos/` match no file, which the script doesn't report. The merge queue reads the same list, so a change that breaks something on macOS could reach `main` before anyone hears of it.

With the rule on paths, the script can tell the system of any file below `osdrivers`:

| A changed file below `osdrivers` | Tested on |
| --- | --- |
| `linux/`, or `_linux.go` | Linux |
| `macos/`, `_darwin.go`, or `_unix.go` | Linux and macOS |
| `windows/`, or `_windows.go` | Linux and Windows |
| Any other | All three |

The list by hand stays, for code outside `osdrivers` whose tests differ by system. A new test fails when one of the script's patterns matches no file.

## Imports

| Folder in a module | Can import from its module |
| --- | --- |
| Root | Nothing |
| `events` | Root |
| `internal/osdrivers` | Nothing |
| A package for one job | Root |
| `actions`, `alarms`, `faults`, `settings` | Root |
| `internal/domain` | Root |
| `internal/app` | `domain`, root, `events` |
| `store`, `adapters` | `app`, `domain`, root, `events` |
| `mcp`, `activities` | `app`, `domain`, root, `events` |
| `workflows` | `activities`, `app`, `domain`, root, `events` |
| `subscribers` | `app`, `domain`, root, `events` |
| `cli` | `domain`, root, a package for one job, and the command folders below it |
| A program's package, `internal/wiring` | Everything in the module |

No folder imports another folder of the same row, apart from what a later decision names. Each folder in `internal/`, and each program's package, can import the declarations too. The one exception is `workflows`, which can't import `settings`. A replay then never reads a value that has changed since the first run. Every folder can use `internal/platform/` and the public parts of other modules. The root, `events`, `domain`, and `app` don't import an `osdrivers`.

In the other direction, `sdk/` doesn't import a module. Inside one, `cli`, `adapters`, and the program packages can use it. Handlers are stricter. One in `internal/httpapi` imports only the roots and declarations of modules.
