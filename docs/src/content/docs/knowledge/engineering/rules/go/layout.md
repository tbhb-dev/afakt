---
type: Standard
id: go-layout
practice: software-development
title: Go layout standard
description: Module and package layout of every Go program, including the thin command entry point.
status: active
owner: tools
updated: "2026-12-24"
generated:
  - role: generated
    harness: claude-code:2.1.353
    model: anthropic:claude-opus-5-5
    surface: cli
    session: sha-256-64:a324d5a3e0a7d08f
    at: "2026-12-20T05:39:51Z"
---

# Go layout standard

<!-- cspell:words testdata -->

## Purpose

Use this standard to give every Go program the same module and package layout, including a thin `cmd/<name>/main.go`. Stable rule IDs (`go-layout-NNN`) let reviews, build briefs, and checks cite the same layout obligation as modules grow.

## Scope

This standard applies to every afakt Go module and to each new or changed Go program. The [Go boundaries standard](boundaries.md) sets the layers and import edges inside a module and the [Go standard](index.md) sets size caps, so this page links to them. New module paths apply to new modules, and existing modules keep their published paths.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `go-layout-001` | `must` | Keep a `go.mod` at the root of each independent Go module. | Each module resolves its own dependencies. | Pull request review |
| `go-layout-002` | `must` | Give each new module the path `go.tbhb.dev/afakt/<name>`, and leave the path of an existing module unchanged. | A vanity prefix keeps imports independent of hosting, and a stable path keeps existing imports valid. | Pull request review |
| `go-layout-003` | `must` | Put `README.md` and `OWNERS` at the root of each module. | Readers can find what the module does and who owns it. | Pull request review |
| `go-layout-004` | `must` | Put each program in `cmd/<name>/main.go` with `package main`, where `<name>` is the binary name. | A fixed location lets tooling and readers find every entry point. | Pull request review |
| `go-layout-005` | `must` | Limit `main.go` to the package doc comment `// Command <name> ...`, a signal-aware context, an invocation built from `os.Args`, the standard streams, and environment variables, one call to `Main` in `internal/cmd/<name>/<name>`, and `os.Exit` with the result. | A thin entry point leaves flag parsing, policy, and I/O to packages that tests can call without a process. | `go_arch_lint_test` (a command's `mayDependOn` list names only `internal/cmd/<name>/<name>`) and Pull request review |
| `go-layout-006` | `must` | Except for binary integration tests in `test/e2e`, put every other package of a module under `internal/`, with one directory per package and the layer folders from the [Go boundaries standard](boundaries.md). | `internal/` stops other modules from importing a package that has no stable API. | `go_arch_lint_test` |
| `go-layout-007` | `must` | Give each package a doc comment that states what it does. | Readers and generated documentation can tell what a package is for. | Pull request review |
| `go-layout-008` | `must` | Declare a Bazel target for each Go package and its tests. | Package targets limit how much Bazel rebuilds. | Pull request review |
| `go-layout-009` | `must` | Put a package test in `<file>_test.go` beside the code it tests, and put fixtures in `testdata/` beside the test. | Keeping a test and its fixtures beside the code they cover makes them easy to find, and the Go tool ignores `testdata/` when it builds packages. | Pull request review |
| `go-layout-010` | `must` | Import another module by its module path, with a `require` entry in `go.mod` and no `replace` directive. | A `replace` directive hides a module boundary and breaks isolated module checks. | Pull request review |

## How it's checked

`go_arch_lint_test` checks the package placement and the import edges that the [Go boundaries standard](boundaries.md) defines. Reviewers check the rules that cite pull request review against the changed files.

## Exceptions

This standard has no exceptions.

## Related

- [Standard for writing standards](../../../../../../rules/engineering/standards.yaml)
- [Go boundaries standard](boundaries.md)
- [Go standard](index.md)
- [Repository instructions](../../../../../../../../AGENTS.md)
