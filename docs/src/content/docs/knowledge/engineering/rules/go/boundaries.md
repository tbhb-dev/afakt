---
type: Standard
id: go-boundaries
practice: software-development
title: Go boundaries standard
description: Layered, acyclic Go modules and packages with no leaked test helpers or transport dependencies.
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

# Go boundaries standard

<!-- cspell:words cmdutil depguard forbidigo koanf pflag pkgtest testkit testonly -->

## Purpose

Use this standard to keep Go modules and packages layered, acyclic, and free of leaked test helpers or transport dependencies. Stable rule IDs (`go-boundaries-NNN`) let reviews, build briefs, and architecture checks cite the same import contract as modules grow.

## Scope

This standard applies to all Go modules, internal packages, shared support packages, and Go test helpers in this repository.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `go-boundaries-001` | `must` | Separate binary modules into four layers: `internal/cmd` (flag parsing and request/result translation), `internal/domain` (policies, requests, results, errors, and port interfaces), `internal/adapters` (SDK, git, process, and filesystem implementations), and `cmd/<binary>` / `internal/cmd/<binary>/<binary>` (wiring, IO binding, and `main`). `internal/cmd/<binary>` holds that binary's command tree, and `internal/cmdutil` holds command code that every binary shares. | Layering isolates business policy from transport, SDK, and details of the command-line tool. | `go_arch_lint_test` (per-module `.go-arch-lint.yml`) |
| `go-boundaries-002` | `must` | Allow command leaves to import their own domain package, `internal/cmdutil`, and their binary's factory package (`internal/cmd/<binary>/factory`). Forbid leaf-to-leaf, leaf-to-adapter, domain-to-adapter, domain-to-cmd, and adapter-to-wiring imports. | Deny-by-default edges prevent cross-command coupling and keep domain packages free of transport dependencies. | `go_arch_lint_test` (per-module `.go-arch-lint.yml`) |
| `go-boundaries-003` | `must` | Forbid domain packages from importing `flag`, `os/exec`, `net`, `net/http`, command-line tool frameworks (Cobra, `pflag`), configuration loaders (`koanf`), or UI libraries (Charm), and forbid direct filesystem or process calls in command leaves. | Keeping I/O and framework imports out of domain and leaf packages preserves pure, testable logic. | `golangci_lint_test` (`depguard`, `forbidigo`) and `go_arch_lint_test` |
| `go-boundaries-004` | `must` | Put private packages under the module’s `internal/` directory. | Go limits imports to callers within that tree. | Pull request review |
| `go-boundaries-005` | `must` | Keep shared libraries independent of command packages. | A library can serve more than one command without importing an entry point. | Pull request review |
| `go-boundaries-006` | `must` | Maintain a `.go-arch-lint.yml` (`version: 3`, `depOnAnyVendor: false`, `deepScan: false`) in every Go module, classifying every production package, vendor root, and test helper as its own component with explicit `mayDependOn` and `canUse` lists, and include all Go targets in `go_arch_lint_test`'s `srcs`. | Unclassified packages or implicit vendor access would bypass boundary enforcement. | `go_arch_lint_test` |
| `go-boundaries-007` | `must` | Place package fakes in `<pkg>/<pkg>test` beside the package under test, shared test harnesses in a shared test package (or the domain module's own test package), and binary integration tests in `test/e2e`. Mark test-helper targets `testonly = True` in Bazel and forbid production code from importing test helpers. | Isolating fakes prevents harnesses and fixtures from leaking into production binaries. | Bazel `testonly` analysis, `golangci_lint_test` (`depguard` with `files: ["!$test"]`), and `go_arch_lint_test` |

## How it's checked

Go modules define a `go_arch_lint_test` target backed by their `.go-arch-lint.yml` file.

## Exceptions

This standard has no exceptions.

## Related

- [Standard for writing standards](../../../../../../rules/engineering/standards.yaml)
- [Go standard](index.md)
- [Repository instructions](../../../../../../../../AGENTS.md)
