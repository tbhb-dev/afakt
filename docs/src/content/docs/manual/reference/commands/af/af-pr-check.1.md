---
type: CLI Reference
title: af-pr-check(1)
sidebar:
  label: af pr check
description: Check a pull request before pushing.
tags: [af, cli, docs]
status: stable
updated: "2026-12-25"
generated:
  - role: generated
    harness: claude-code:2.1.330
    model: anthropic:claude-opus-5-6
    effort: high
    surface: sdk-cli
    session: sha-256-64:2ce9fc12e50db3e0
    at: "2026-12-25T02:29:00Z"
---

<!-- SPDX-License-Identifier: Apache-2.0 -->
<!-- Copyright Tony Burns -->

# af-pr-check(1)

## Name

af-pr-check - check a pull request before pushing

## Synopsis

```text
af pr check [--base REF] [--hook] [--json | --plain | --format FORMAT]
```

## Description

Runs checks that CI also runs, on the change since the branch diverged from a base. A failed check doesn't stop the ones after it. Install `git`, `bash`, and `bazelisk`, and keep them on `PATH`.

Run it at the root of the repository. From any other folder of the repository, use `bazelisk run //cmd/af -- pr check`.

Only commits count toward the size. Other checks read the files on disk, and they find changed Go files only among the files that Git tracks. Before you rely on the result, add new files to Git and commit your work.

For a stacked pull request, pass the branch below yours with `AFAKT_PR_BASE` or `--base`. Otherwise the lower branches count as part of the change.

The report goes to standard output, and the output of Bazel goes to standard error.

When a check that runs `bazelisk test` fails, its report lists each test that didn't pass. After each test, it says whether the test failed or ran out of time. If one ran out of time, the report also notes that the computer may be busy, so you can run the same command again. The list leaves out a test that didn't build. Find the build error in the output of Bazel.

## Options

`--base REF`
: Compare against the commit where the branch diverged from `REF`. The default is the value of `AFAKT_PR_BASE`, or `origin/main` when that's empty.

`--hook`
: Check a push from the `pre-push` hook. This leaves out `//:golangci_lint_test`, the prose tests, and the check `linter exceptions`, because they're slow. It also skips a push of a tag or of another branch, because the checks see only the files that you've checked out. CI checks that branch. The hook looks at the first branch or tag of a push and leaves out the rest. When a check fails and the working tree has other edits, the report lists them.

`--json`
: Write JSON, the same as `--format json`.

`--plain`
: Write plain text.

`--format FORMAT`
: Write `human`, `plain`, or `json`. Without one of these options, `AFAKT_OUTPUT` sets the format. Without that, the format is `json` for an agent, which `AI_AGENT`, `CLAUDECODE`, or `CODEX_THREAD_ID` marks, and `plain` otherwise.

## Checks

`size`
: The same limits as `af pr size`, from the base to `HEAD`. Some paths have an [exemption](#exemptions-from-the-size-limit).

`tests`
: The Bazel tests that depend on the Bazel packages of the changed Go files, without manual tests. It also runs the domain tests that depend on those packages. It leaves out Go files under `vendor/` and `rules/`.

`coverage`
: The same rule as `af pr coverage`, with the coverage that those tests wrote. It takes the lines of `internal/adapter/outbound/store/postgres` and `internal/bootstrap/server` as covered, because CI also tests these packages with Postgres. CI decides their coverage. On a Mac, it leaves out files that need cgo, because these tests run without it. A CI job on macOS tests those files.

`Go formatting`
: The formatters that `.golangci.yml` turns on, for the changed Go files, also those under `testdata`. They skip generated files.

`linters and formatting`
: `//:fault_handling_test`, `//:go_arch_lint_test`, and `//:format_test`. On Windows, it leaves out `//:fault_handling_test`, which can't run there. Without `--hook`, also `//:golangci_lint_test`, on packages that have a changed file or import a changed package or module. It checks every package when nothing changed, or when Go or a linter did. Also without `--hook`, the prose tests `//:vale_test`, `//:rumdl_test`, `//:markdown_wrap_test`, and `//:cspell_test`.

`linter exceptions`
: `bazelisk run @afakt_rules//lint:lint_baselines`, without `--hook`. It fails when a branch switches off a linter in more places than the base does, or raises one of its limits. It compares commits, and doesn't see other edits.

`knowledge base`
: `//docs:kb_check_test` and `//docs:records_test`, if the branch changes anything under `docs/src/` or `docs/cue/`, such as a page, a rule, or a requirement. It also runs them if the branch changes, deletes, or renames any other file, because a page may name code or a test there. A branch that only adds files outside those two folders has no such check. The first runs [`af kb check`](af-kb-check.1.md) on every page and record. The second reads every `.mdx` page with the parser of the site, and names the file and line of invalid syntax, such as an expression without its closing brace. It also reports the inline exceptions in guides that lack their reason or rule ID, and checks the records and their links.

`BUILD files`
: `bazelisk run //:gazelle_go -- -mode=diff`.

`JS BUILD files`
: `bazelisk run //:gazelle.check`.

A change without Go files in a Bazel package has no `tests` or `coverage` check, and one without Go files has no `Go formatting` check.

## Exemptions from the size limit

Both kinds use the patterns of `.gitattributes`, and Git matches them.

- **Permanent:** a line with `-pr-size` in `.gitattributes`, such as `third_party/** -pr-size`. It counts once it's in the base, so it needs a pull request of its own.
- **Temporary:** the variable `PR_SIZE_EXEMPT` in the settings of the repository on GitHub, under Actions. It works without a pull request, and applies to every pull request until somebody removes it. After you set it, run the failed check again.

If a line in `.gitattributes` says `pr-size` for a path, that path counts, whatever the variable says. When the variable leaves out changed files, the report of the size gives their number, such as `PR_SIZE_EXEMPT leaves out 12 files`.

## Environment

`PR_SIZE_EXEMPT`
: Patterns for paths that don't count toward the size, separated by colons, such as `internal/app/**:api/**`. A pattern can't have a space, a tab, or a line break, or start with a quote or an exclamation mark. If the variable is empty and the change is over the limit, the command asks GitHub once for the Actions variable of that name in `tbhb-dev/afakt`. For that, it needs `gh` on `PATH`, signed in with access to the repository's variables. Without an answer within 30 seconds, the check fails, and its report says why there was none.

`AFAKT_PR_BASE`
: The base without `--base`.

## Not checked locally

CI runs more than this command does, including these checks.

- Tests that depend on a changed file other than a Go file, such as test data or a `BUILD.bazel` file alone.
- The tests with Postgres, on other operating systems, and in virtual machines.
- The checks of commit messages, vendored sources, and images, and the other checks of documentation.

## JSON output

One object with `schema_version` (`v1`), `base`, `passed`, and `checks`. The `base` is the commit where the branch diverged. Each check has a `name`, `passed`, and `output`. The `output` of `size` and `coverage` holds their report, and a failed check's `output` holds its error. The `output` also lists the tests that didn't pass.

## Exit status

`0`
: The checks that ran passed.

`1`
: A check failed, or the checks couldn't run, such as with a base that doesn't exist. Read the report or the diagnostic to see what to fix.

`2`
: Something interrupted the checks, such as Ctrl+C.

## Examples

Check a branch before opening a pull request.

```sh
bazelisk run //cmd/af -- pr check
```

A change that's within every limit reports each check, with the reports of the size and coverage checks.

```text
PASS size
code 120 of 400 lines
raw  160 of 1500 lines
PASS tests
PASS coverage
coverage 40 of 44 lines (90%)
uncovered internal/prsize/prsize.go:40-43
PASS Go formatting
PASS linters and formatting
PASS linter exceptions
PASS BUILD files
PASS JS BUILD files
```

The report lists a test that ran out of time under its check.

```text
FAIL knowledge base
//docs:kb_check_test ran out of time
The computer may be busy, so you can run the same command again.
error: bazelisk: exit status 3
```

Check a branch that's stacked on another one, without the slow linters.

```sh
bazelisk run //cmd/af -- pr check --base agent/lower-branch --hook
```
