---
type: Standard
id: go
practice: software-development
title: Go standard
sidebar:
  label: Overview
description: Small, typed, formatted Go modules, packages, functions, and pull requests with no ambient process state.
status: active
owner: tools
updated: "2026-12-24"
generated:
  - role: generated
    harness: codex:0.171.0
    model: openai:gpt-6.3-astra
    surface: exec
    session: sha-256-64:2b07a329f38533b4
    at: "2026-12-23T23:10:49Z"
---

# Go standard

<!-- cspell:words cyclop deadcode errorlint forbidigo funlen gocognit gofumpt goheader goimports golines govet govulncheck nilaway testdata wrapcheck -->

## Purpose

Use this standard to keep Go modules, packages, functions, and pull requests small, typed, formatted, and free of ambient process state. Stable rule IDs (`go-NNN`) let reviews, build briefs, and checks cite the same obligation as wording evolves.

## Scope

This standard applies to all Go modules and Go source, test, and build files in this repository.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `go-001` | `must` | Pass `context.Context` as the first parameter of I/O, process, and network operations and use typed request and result structs at package boundaries. | Explicit cancellation and typed contracts keep domain logic testable and independent of command-line tool flags. | Pull request review |
| `go-002` | `must` | Return wrapped errors with `%w` or structured error types carrying code, message, fix hint, and exit class, and call `os.Exit` from `main` alone. | Preserving causes and exit classes lets callers act on failures without stopping tests or libraries. | `golangci_lint_test` (`errorlint`, `wrapcheck`, `forbidigo`) and `//:nogo` |
| `go-003` | `must` | Don't use ambient process globals (`os.Args`, `os.Stdin`, `os.Stdout`, `os.Stderr`, `os.Getenv`, `os.LookupEnv`) or direct `fmt.Print*` calls in domain packages and command leaves. Use injected readers, writers, and `log/slog` instead. | Injecting streams and configuration makes commands and domain logic deterministic and testable. | `golangci_lint_test` (`forbidigo`, `depguard`) and Pull request review |
| `go-004` | `must` | Use the repository's pinned Go toolchain, `golangci-lint` formatters (`gci`, `gofumpt`, `goimports`, `golines` with max line length 120), and `go.mod` / `go.sum` pins. | Pinned toolchains and formatters make builds reproducible and diffs free of style noise. | `golangci_fmt` / `format_test`, `go_mod_tidy_test`, and `go_mod_scan_test` |
| `go-005` | `must` | Keep Bazel `BUILD.bazel` files synchronized with Go sources and module dependencies using Gazelle. | Stale `BUILD.bazel` files break incremental builds and dependency visibility checks. | Pull request review |
| `go-006` | `must` | Pass `golangci-lint` (default-all configuration), `govet` (`enable-all` with strict shadowing), root `nogo` (`vet = True`), and `go_deadcode_test` on every Go module. Apply the [Go security standard](security.md) to vulnerability scans. | Static analysis, dead-code elimination, and vulnerability scanning catch defects before review. | `golangci_lint_test`, `//:nogo`, `go_deadcode_test`, and pull request review |
| `go-007` | `must` | Write type-aware custom lint rules as `golang.org/x/tools/go/analysis` analyzers under `tools/lint` registered in `//:nogo`, and syntactic lint rules as `ast-grep` rules under `rules/lint/ast_grep/rules/`. | Type-aware rules catch aliases and symbol misuse at compile time, while syntactic rules remain declarative. | Pull request review |
| `go-008` | `must` | Cap each pull request at 400 added code lines and 1,500 added raw lines, and mark `go.sum` and generated files as `linguist-generated`. Paths with `-pr-size` in the `.gitattributes` file on `main` don't count. The check trusts `linguist-generated` from the pull request itself. For that reason, a reviewer checks each new use. | Small pull requests remain reviewable and isolate failures. | `af pr size` in CI |
| `go-009` | `must` | Cap non-test Go source files at 400 code lines and Go test files at 800 code lines, moving excess test cases to `testdata/`. | Bounded files stay cohesive and quick to read and review. | Pull request review (automated file ceiling check per module planned) |
| `go-010` | `must` | Ratchet each Go package to at most 2,000 code lines and 40 exported symbols. | Bounded packages prevent monoliths and keep public APIs minimal. | Pull request review |
| `go-011` | `must` | Cap function cognitive complexity at 15, `cyclop` max complexity at 15 with package average at 10.0, and `funlen` at 60 lines and 40 statements. | Small, shallow functions are easier to reason about, test, and maintain. | `golangci_lint_test` (`gocognit`, `cyclop`, `funlen`) |
| `go-012` | `must` | Include the Apache-2.0 SPDX license header and copyright notice at the top of every Go file. | Consistent license headers meet repository compliance checks. | `golangci_lint_test` (`goheader`) and `reuse_test` |

## How it's checked

Check each module for the required Bazel targets. The [known vulnerabilities standard](../vulnerabilities.md) sets the response to scan findings. Reviewers count lines containing code in non-test declarations and exported package-level names for each workspace package. Growth stops at the target. Already over it? Accept the base count or a reduction. Reviewers check rules whose `enforced_by` cites pull request review against changed files until the repository merges those automated checks.

In this repository, `//:golangci_lint_test` and `//:go_fix_test` check every package on a developer's machine and on `main`. Pull requests and the merge queue check only the packages that have a changed file of their own, plus direct importers of Go modules whose `go.mod` entries changed. The selection excludes vendored packages. A change to `.bazelrc`, the linter configuration or version, the Go version, or the lint rules checks every package. To check only your changed packages, run this command:

```sh
bazelisk test //:golangci_lint_test //:go_fix_test --repo_env=AFAKT_LINT_PACKAGES="$(bash .github/lint-packages.sh origin/main)"
```

## Exceptions

This standard has no exceptions.

## Related

- [Standard for writing standards](../../../../../../rules/engineering/standards.yaml)
- [Go boundaries standard](boundaries.md)
- [Repository instructions](../../../../../../../../AGENTS.md)
