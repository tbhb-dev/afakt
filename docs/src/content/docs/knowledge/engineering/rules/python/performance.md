---
type: Standard
id: python-performance
practice: software-development
title: Python performance standard
description: Load fewer Python imports at start-up, lower test cost, and make each speed change with a measurement.
status: active
owner: tools
updated: "2026-12-24"
---

# Python performance standard

## Purpose

Use this standard to make Python tools start fast and cheap to test, and to stop speed changes that nobody measured. Stable rule IDs (`python-performance-NNN`) let reviews and build briefs cite the same obligation as the wording evolves.

## Scope

This standard covers start-up time, speed changes, and test cost in an afakt Python project. The [Python standard](index.md) sets the language version, typing, and lint rules that these rules build on.

## Rules

| ID | Level | Rule | Reason | `enforced_by` |
| --- | --- | --- | --- | --- |
| `python-performance-001` | `must` | Import a heavy dependency, such as an HTTP client or a parser, inside the function that uses it when only some commands need it. | A command that doesn't need it doesn't pay for it. | Pull request review |
| `python-performance-002` | `must` | Keep a command's start-up path free of file, network, process, and environment work that its first output doesn't need. | Help and version answer at once. | Pull request review |
| `python-performance-003` | `must` | State the measurement, such as a timing or a profile, in the pull request of a change made for speed. | A reader can tell whether the change helped. | Pull request review |
| `python-performance-004` | `must` | Don't add a cache or a process pool without a measured gain and an owner for its invalidation or shutdown. | Each adds a failure mode. | Pull request review |
| `python-performance-005` | `must` | Follow the [efficiency standard](../../../../../../rules/engineering/efficiency.yaml) for loops and repeated reads. | One standard sets the efficiency rules for the Go and Python code. | Pull request review |
| `python-performance-006` | `must` | Keep the count of test files that depend on a module at or below its recorded ceiling. | A small change reruns a small share of the tests. | Pull request review |
| `python-performance-007` | `must` | Don't sleep in a test. Inject the clock and the wait. | A sleeping test is slow and flaky. | Pull request review |
| `python-performance-008` | `should` | Run the tests that a change affects first, and the rest in CI. | Feedback comes in minutes. | Pull request review |

## How it's checked

Reviewers check the rules that cite pull request review. Never raise a ceiling or budget to pass.

## Exceptions

This standard has no exceptions.

## Related

- [Python standard](index.md)
- [Efficiency standard](../../../../../../rules/engineering/efficiency.yaml)
- [Go performance standard](../../../../../../rules/engineering/go/performance.yaml)
