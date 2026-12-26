---
type: Guide
title: How to check Go code
description: Which checks read which Go code, how to lint only your changed packages, and how to count the lines of a package.
x-afakt-id: 01makvv54ge0gbajmwvga5cvjz
x-afakt-guide-status: approved
generated:
  by: claude-code/claude-opus-5-6
  at: "2026-12-24T16:52:21Z"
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

- **Root module:** the targets in the root `BUILD.bazel` check it, such as `//:golangci_lint_test` and `//:go_arch_lint_test`. Tests such as `//:crypto_imports_test` read `rules/go` too.
- **Rules module:** it has its own test targets, `@afakt_rules_go//:format_test` and the ones in `rules/go/tests/self`, and a copy of the root's `.golangci.yml`. New packages join these targets by themselves. The [exception in the rules for Go](../../../../../rules/engineering/go.yaml) names the older files that may keep their present form.

`//:nogo` isn't a test. A build from the root workspace runs its analyzers on each package of both modules that Bazel compiles. It leaves out `vendor/` and the fixtures. A finding fails the build.

## Change the rules module

In a new package's `BUILD.bazel`, call `repo_files()` and declare `test_suite(name = "package_tests")`, as its neighbors do. Put a new package's tests into `//:rules_tests`, and its component into `rules/go/.go-arch-lint.yml`. A test fails if either one is missing.

After a change to `.golangci.yml`, copy it to the rules module, or `//:rules_go_golangci_config_test` fails:

```sh
cp .golangci.yml rules/go/.golangci.yml
```

After a change to the imports or files of a package, run Gazelle on the rules module from the root:

```sh
bazelisk run @afakt_rules_go//:gazelle -- -repo_root "$PWD/rules/go" "$PWD/rules/go"
```

## Lint only your changed packages

On `main` and on a developer's machine, `//:golangci_lint_test` and `//:go_fix_test` check every package. Pull requests and the merge queue check a package only if one of its own files changed, or if it imports a module whose entry in `go.mod` changed. They skip vendored packages.

A change to one of these checks every package again:

- `.bazelrc`
- The configuration or version of the linter
- The Go version
- The lint rules

On a pull request or in the merge queue, CI shares the whole lint among four jobs, `lint-0` to `lint-3`, after a change to one of these:

- `.golangci.yml`
- `lint.bzl`
- The lint rule in `rules/go/private`: `golangci_lint.bzl`, `golangci_lint.sh`, `driver/main.go`, or `report/main.go`
- The pin of golangci-lint for Linux x86-64 in `rules/go/private/tools.bzl`

Each job lints a quarter of the packages for both `//:golangci_lint_test` and `//:golangci_lint_macos_test`, and `conclusion` needs all four. `Build and test` then leaves out both tests and still runs `//:go_fix_test`. After any other change that checks every package, such as a new Go version, `Build and test` runs all three. The command on your machine stays the same.

To check only your changed packages, run this command:

```sh
bazelisk test --skip_incompatible_explicit_targets //:golangci_lint_test //:go_fix_test //:golangci_lint_macos_test \
  --repo_env=AFAKT_LINT_PACKAGES="$(bash .github/lint-packages.sh origin/main)"
```

## Files that only macOS builds

`//:golangci_lint_test` leaves these files out on Linux.

- `//:golangci_lint_macos_test` runs every linter, as macOS builds the code without cgo. It can't check a file that needs cgo.
- `//test/systems:systems_test` finds each line with more than 120 characters, also in files that need cgo.

On pull requests, merge groups, and pushes to main, Linux runs `//:golangci_lint_macos_test` through a platform transition. On pull requests and merge groups, it checks the changed packages that hold such a file, or shares all packages with such a file across `lint-0` to `lint-3` when a shared lint input changes. `.github/lint-packages.sh` supplies that list. Bazel skips `//:golangci_lint_macos_test` when the list is empty. On a push to main, `Build and test` checks every package on the list.

If that test stops with `pure explicitly set to off, but no C++ toolchain could be found`, a target in the package has `pure = "off"` on macOS. Add a `config_setting` with both `@platforms//os:macos` and `@rules_go//go/toolchain:cgo_off` as its `constraint_values`. In the target's `select` for `pure`, give that setting the value `"on"`.

## Count the size of a package

[`go-010`](../../../../../rules/engineering/go.yaml#go-010) limits a package's lines and exported names. Count the lines that contain code, without tests, and the exported names at package level. A package that's already over a limit may not grow, so compare it with `main`: the same count or a lower one is fine.

## Handle a lint exception

Fix the code before you switch off a check. Because the repository total can't rise, a new exception replaces an old one and includes the rule identifier alongside a unique 5-to-12-word reason on the same line, while any rule that doesn't fit this repository belongs in a separate pull request that updates its setting.

## Findings in a dependency

The [known vulnerabilities standard](../../../../../rules/engineering/vulnerabilities.yaml) says how fast to fix what a vulnerability scan finds.
