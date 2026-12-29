---
type: Guide
title: How to check Go code
description: Which checks read which Go code, how to lint only the packages your change affects, and how to count the lines of a package.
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

- **Root module:** the targets in the root `BUILD.bazel` check it, such as `//:golangci_lint_test` and `//:go_arch_lint_test`. Tests such as `//test/lint:crypto_imports_test` read `rules/go` too.
- **Rules module:** it has its own test targets, `@afakt_rules_go//:format_test` and the ones in `rules/go/tests/self`, and a copy of the root's `.golangci.yml`. New packages join these targets by themselves. The [exception in the rules for Go](../../../../../rules/engineering/go.yaml) names the older files that may keep their present form.

`//:nogo` isn't a test. A build from the root workspace runs its analyzers on each package of both modules that Bazel compiles. It leaves out `vendor/` and the fixtures. A finding fails the build.

That build is for one system, so it skips the files of the others. `//:nogo_linux_arm64_test` and `//:nogo_windows_amd64_test` check the root module for these two systems, on any computer:

```sh
bazelisk test //:nogo_linux_arm64_test //:nogo_windows_amd64_test
```

With an empty cache, they compile the module for both systems first, which takes minutes.

The linter has the same gap, because CI runs `//:golangci_lint_test` on Linux on amd64. `//:golangci_lint_linux_arm64_test` reports the findings in the files that Linux on Arm compiles and Linux on amd64 with cgo leaves out, such as one named `_arm64.go` or one with `//go:build !cgo`. It runs on `main`, and on any computer:

```sh
bazelisk test //:golangci_lint_linux_arm64_test
```

It doesn't read the files that only Windows or macOS compiles.

## Change the rules module

In a new package's `BUILD.bazel`, call `repo_files()` and declare `test_suite(name = "package_tests")`, as its neighbors do. Put a new package's tests into `//test/rules:rules_tests`, and its component into `rules/go/.go-arch-lint.yml`. A test fails if either one is missing.

After a change to `.golangci.yml`, copy it to the rules module, or `//test/lint:rules_go_golangci_config_test` fails:

```sh
cp .golangci.yml rules/go/.golangci.yml
```

After a change to the imports or files of a package, run Gazelle on the rules module from the root:

```sh
bazelisk run @afakt_rules_go//:gazelle -- -repo_root "$PWD/rules/go" "$PWD/rules/go"
```

## Lint only the packages your change affects

On `main` and on a developer's machine, `//:golangci_lint_test` checks every package. Pull requests and the merge queue check a package only if one of its own files changed, or if it directly imports a package with a changed Go file or a module whose entry in `go.mod` changed. A changed test doesn't count for the importers. They skip vendored packages.

A change to one of these checks every package again:

- `.bazelrc`
- The configuration or version of the linter
- The Go version
- The lint rules

To check only your changed packages and the packages that import them, run this command:

```sh
bazelisk test //:golangci_lint_test --repo_env=AFAKT_LINT_PACKAGES="$(bazelisk run //cmd/lint-packages -- origin/main)"
```

## Count the size of a package

[`go-010`](../../../../../rules/engineering/go.yaml#go-010) limits a package's lines and exported names. Count the lines that contain code, without tests, and the exported names at package level. A package that's already over a limit may not grow, so compare it with `main`: the same count or a lower one is fine.

## Handle a lint exception

Fix the code before you switch off a check. Because the repository total can't rise, a new exception replaces an old one and includes the rule identifier alongside a unique 5-to-12-word reason on the same line, while any rule that doesn't fit this repository belongs in a separate pull request that updates its setting.

CI runs the check on each pull request and in the merge queue, with the copy from the merge base. It refuses a pull request that changes the settings of a linter and other files too. That applies to looser and stricter settings alike. To make a rule stricter, first fix the findings. Then change the setting in a pull request of its own. But a whole exclusion rule in `.golangci.yml` can go beside code. A change of `pyproject.toml` also passes there, unless it touches the settings of a linter. Lists of ignores and excludes can still get shorter there. Some files change beside code for good reasons and stay outside this rule: `.go-arch-lint.yml`, `.vale/alerts.txt`, the word lists (`.cspell-words.txt` and the Vale vocabularies `accept.txt` and `reject.txt`), the lists of excused files, and `outside-bazel.yml`. Reviewers read those changes, and the audit of each day goes through their history.

## Findings in a dependency

The [known vulnerabilities standard](../../../../../rules/engineering/vulnerabilities.yaml) says how fast to fix what a vulnerability scan finds.
