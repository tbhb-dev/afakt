---
description: How to scan Bazel sources and test ast-grep rules.
status: stable
tags: [bazel, lint]
title: Ast-grep lint and rule tests
type: Reference
---

# Ast-grep lint and rule tests

Declare the files to scan in `srcs`. In `rule_dirs`, pass one `filegroup` per rule set with the `sgconfig.yml` and all rules and utilities it references. Bazel runs the pinned ast-grep binary against repository-relative paths. A finding at any severity fails the scan.

```starlark
load("@afakt_rules//lint:defs.bzl", "ast_grep_lint", "ast_grep_test")

ast_grep_lint(
    name = "ast_lint",
    srcs = glob(["tests/**/*.py"]),
    rule_dirs = ["//quality:ast_grep_rules"],
)

ast_grep_test(
    name = "ast_rule_test",
    rule_dir = "//quality:ast_grep_rules",
)
```

`bazel run //:ast_lint` scans all declared sources. `bazel run //:ast_lint -- --changed origin/main` scans declared sources whose tracked paths differ from the merge base of `origin/main` and `HEAD`. The base ref must exist locally. The scan includes staged and unstaged changes to tracked files and passes if it selects no sources.

- `suffixes` lists the ends of file names to read, such as `.go`. With it, `srcs` can include a target with other files, even generated ones. An empty list reads every file.
- `exclude_suffixes` lists the ends of file names to skip, such as `_test.go`. It wins over `suffixes`.
- `refuse_unused` is off by default. It refuses an `ast-grep-ignore` comment that the code doesn't need anymore. The build fails if `rule_dirs` then has more than one entry, because each scan knows only its own rules.

## Rule directories

Put each rule set in its own directory. To share a set with other packages, export a public `filegroup` that consumers can pass in `rule_dirs`. The example rule flags calls to `ast_grep_example_placeholder()`.

Add both valid and invalid cases. Store their YAML files in the directory named in `testConfigs` and include them in the same `filegroup` as the rules. Run `bazel test //:ast_rule_test` to check which cases match. The test skips snapshots.

## No-I/O rules for unit tests

`//lint/ast_grep:no_io_rules` is a public `filegroup` of five rules that flag I/O in files under `tests/unit`: `no-io-subprocess`, `no-io-socket`, `no-io-filesystem`, `no-io-git` and `no-io-sleep`. Each rule matches one kind of I/O, named in its ID. Files outside `tests/unit` never match.

Existing unit tests still use I/O, so scan new and changed files:

```shell
bazel run //factory/cli:ast_grep_no_io -- --changed origin/main
```

Fake the boundary instead of suppressing a finding. `bazel test //lint/ast_grep:no_io_rule_test` checks the cases. `//lint/ast_grep:no_io_planted_test` checks that a planted unit test fails the scan of changed files.

## Rules for fault handling in Go

`//lint/ast_grep:fault_handling_rules` is a public `filegroup` for the Go code of afakt, and `bazel test //:fault_handling_test` scans the production code with it. It has three rules:

- `fault-handling-002` refuses an `if` branch that only logs an error, outside `internal/support/faults`.
- `fault-handling-003` refuses common loops that wait and try again after an error, outside `internal/support/faults`.
- `fault-handling-reason` refuses an `ast-grep-ignore` comment without a reason, or with another number of rule IDs than one.

The examples are in `testdata`. In `logs.go` and `loops.go`, a line that has to fail ends with `// want` and the rule ID. For `exceptions.go`, `planted_test.sh` lists the lines, because a comment there would become part of the exception. `//lint/ast_grep:fault_handling_planted_test` compares all three files with the findings.
