---
type: Guide
title: How to check Go code
description: Which checks read which Go code, how to lint only your changed packages, and how to count the lines of a package.
x-afakt-id: 01makvv54ge0gbajmwvga5cvjz
x-afakt-guide-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T12:46:40Z"
  x-afakt-contributors:
    - role: generated
      harness: codex:0.171.0
      model: openai:gpt-6.3-astra
      surface: exec
      session: sha-256-64:2b07a329f38533b4
      at: "2026-12-23T23:10:49Z"
---

# How to check Go code

The [rules for Go](../../../../../rules/engineering/go.yaml) name a program for each part that a program can check. This page says what those programs read and how to run them.

## Which code each check reads

The repository has two Go modules of its own: the root module, and the rules module in `rules/go`.

- **Root module:** this is the only one that the targets in the root `BUILD.bazel` read. Two of them are `//:golangci_lint_test` and `//:go_arch_lint_test`.
- **Rules module:** it has its own checks in `rules/go/tests/self`. They turn on fewer linters, and there's no architecture check. Until [`go-006`](../../../../../rules/engineering/go.yaml#go-006) and [`go-boundaries-010`](../../../../../rules/engineering/go/boundaries.yaml#go-boundaries-010) hold there, a reviewer checks the other rules by hand in that module. CI doesn't run its Gazelle, so after a change there, run `bazelisk run //:gazelle -- -mode=diff` in `rules/go`. It prints what's missing.

`//:nogo` isn't a test. Its analyzers run whenever Bazel compiles a package of the root module, and a finding fails the build.

## Lint only your changed packages

On `main` and on a developer's machine, `//:golangci_lint_test` and `//:go_fix_test` check every package. Pull requests and the merge queue check a package only if one of its own files changed, or if it imports a module whose entry in `go.mod` changed. They skip vendored packages.

A change to one of these checks every package again:

- `.bazelrc`
- The configuration or version of the linter
- The Go version
- The lint rules

To check only your changed packages, run this command:

```sh
bazelisk test //:golangci_lint_test //:go_fix_test --repo_env=AFAKT_LINT_PACKAGES="$(bash .github/lint-packages.sh origin/main)"
```

## Count the size of a package

[`go-010`](../../../../../rules/engineering/go.yaml#go-010) limits a package's lines and exported names. Count the lines that contain code, without tests, and the exported names at package level. A package that's already over a limit may not grow, so compare it with `main`: the same count or a lower one is fine.

## Findings in a dependency

The [known vulnerabilities standard](../rules/vulnerabilities.md) says how fast to fix what a vulnerability scan finds.
