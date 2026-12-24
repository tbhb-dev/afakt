---
type: Standard
id: bazel
practice: software-development
title: Bazel standard
description: Generated build files, separate Go and Python packages, bounded tests, and hard run and CI time limits.
status: active
owner: tools
updated: "2026-12-24"
generated:
  - role: generated
    harness: codex:0.177.4
    model: openai:gpt-6.3-astra
    effort: low
    surface: exec
    session: sha-256-64:1d3ff632d7f571b2
    at: "2026-12-17T16:16:03Z"
---

# Bazel standard

## Purpose

Use this standard to generate Bazel build files, separate Go and Python targets, bound tests, and hold runs and CI jobs to hard time limits. Stable rule IDs (`bazel-NNN`) let reviews, build briefs, and checks cite the same obligation as wording evolves.

## Scope

This standard applies to every `BUILD.bazel` and `.bzl` file, test target, CI workflow job, and agent build run in this repository, whatever the language.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `bazel-001` | `must` | Generate `BUILD.bazel` files with Gazelle, and commit the regenerated output with the source change that needs it. | Generated files match their sources, so a stale file never hides a dependency. | Pull request review |
| `bazel-002` | `must` | Keep Go and Python targets in separate Bazel packages. | A Go-only change then never triggers a Python test, and the reverse. | Pull request review |
| `bazel-003` | `must` | Declare each test target for one package's tests, and don't add a catch-all test target or test suite that gathers unrelated tests. | A narrow target keeps affected-test selection precise. | Pull request review |
| `bazel-004` | `must` | Don't create a package named `core` or `shell`. | These names describe no subject, so unrelated code collects in them. | Pull request review |
| `bazel-005` | `must` | Let each test finish inside the Bazel timeout class it declares, from short (60 seconds) up to eternal (900 seconds). | A hung test fails fast, and each test declares a class that fits its run time. | `.bazelrc` (`--test_timeout=60,180,300,900`) |
| `bazel-006` | `must` | Keep the number of test files that depend on each source module at or below the recorded test-reach budget, and lower the budget when a count falls. | A module that fewer tests depend on triggers fewer reruns when it changes. | Pull request review |
| `bazel-007` | `must` | Keep function complexity at or below 15 in every language, the ceiling that the Go standard and the Python checks set. | Shallow functions are quick to test and to review. | Pull request review |
| `bazel-008` | `must` | Don't raise a ceiling or budget in a `BUILD.bazel` file (test-reach, complexity, size) to make a check pass. Cut the dependent tests or the size instead, or record a design reason in the same pull request. | A ceiling that moves down alone stops quality from eroding. | Pull request review |
| `bazel-009` | `must` | Set a timeout of at most 90 minutes on each CI job. | A stuck job releases the runner. | Pull request review |
| `bazel-010` | `must` | Run CI checks through `bazel test` under a hard timeout shorter than the job limit, and keep every other `run:` step of a workflow, except one `bazel build` or `bazel fetch` command, on the list in `.github/outside-bazel.yml`. | Bazel caches test results and reports failures before the job ends. | `//:outside_bazel_test` for the list, and pull request review for the timeout |

## How it's checked

Bazel's `--test_timeout` setting in `.bazelrc` stops a test that exceeds its class limit. `//:outside_bazel_test` reads every workflow. It fails on a `run:` step outside the minimum that `bazel-010` allows, and on an entry of the list without such a step, so the list can only shrink. Reviewers check the rules that cite pull request review against the changed files.

## Exceptions

This standard has no exceptions.

## Related

- [Standard for writing standards](../../../../../rules/engineering/standards.yaml)
- [Go standard](../../../../../rules/engineering/go.yaml)
- [Go boundaries standard](../../../../../rules/engineering/go/boundaries.yaml)
- [Repository instructions](../../../../../../../AGENTS.md)
