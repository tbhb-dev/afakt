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

- **Root module:** this is the only one that the targets in the root `BUILD.bazel` read. Two of them are `//:golangci_lint_test` and `//:go_arch_lint_test`.
- **Rules module:** it has its own checks, `@afakt_rules_go//:format_test` and the ones in `rules/go/tests/self`. They turn on fewer linters and formatters, and there's no architecture check. Where one of them checks a rule, the rule names it too. For the rest, the rule says what to look at.

`//:nogo` isn't a test. Its analyzers run whenever Bazel compiles a package of the root module, and a finding fails the build.

## Check the rules module by hand

CI doesn't run these commands. Run them in `rules/go` after a change there. The first prints what's missing in a `BUILD.bazel` file. The last one runs linters from the root's `.golangci.yml`, so compare its list with the one on `main`:

```sh
bazelisk run //:gazelle -- -mode=diff
bazelisk run @rules_go//go -- mod download
bazelisk run --run_in_cwd //private:golangci_fmt_tool -- fmt --diff --no-config --enable goimports private tools
bazelisk run --run_in_cwd //private:golangci_fmt_tool -- run --config ../../.golangci.yml \
  --max-issues-per-linter 0 --max-same-issues 0 \
  --enable-only bodyclose,cyclop,err113,errorlint,funlen,gocognit,gosec,noctx,wrapcheck ./...
```

`tests/self/BUILD.bazel` lists the targets and files that the module's own checks read. Add each new package and test there, because no check notices a missing one.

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

Each job lints a quarter of the packages, and `conclusion` needs all four. `Build and test` then leaves out `//:golangci_lint_test` and still runs `//:go_fix_test`. After any other change that checks every package, such as a new Go version, `Build and test` runs both. The command on your machine stays the same.

To check only your changed packages, run this command:

```sh
bazelisk test //:golangci_lint_test //:go_fix_test --repo_env=AFAKT_LINT_PACKAGES="$(bash .github/lint-packages.sh origin/main)"
```

## Count the size of a package

[`go-010`](../../../../../rules/engineering/go.yaml#go-010) limits a package's lines and exported names. Count the lines that contain code, without tests, and the exported names at package level. A package that's already over a limit may not grow, so compare it with `main`: the same count or a lower one is fine.

## Handle a lint exception

Fix the code before you switch off a check. Because the repository total can't rise, a new exception replaces an old one and includes the rule identifier alongside a unique 5-to-12-word reason on the same line, while any rule that doesn't fit this repository belongs in a separate pull request that updates its setting.

CI runs the check on each pull request and in the merge queue, with the copy from the merge base. It refuses a pull request that loosens a linter setting and touches other files too. The summary of the `Check files` job lists each settings change that needs a reviewer's judgment.

## Findings in a dependency

The [known vulnerabilities standard](../../../../../rules/engineering/vulnerabilities.yaml) says how fast to fix what a vulnerability scan finds.
